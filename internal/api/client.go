// Package api habla con los endpoints print-agent/* del backend del ERP.
package api

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"runtime"
	"strconv"
	"strings"
	"time"
)

const maxBody = 64 << 20

// Client llama a la API del agente. BaseURL es la dirección del servidor del ERP (con o sin
// subcarpeta); las rutas se arman como BaseURL + "/api/print-agent/...".
type Client struct {
	BaseURL      string
	Token        string
	Version      string
	Platform     string
	HTTP         *http.Client
	DownloadHTTP *http.Client
}

// Platform es la plataforma de este binario, p. ej. "windows-amd64".
func Platform() string { return runtime.GOOS + "-" + runtime.GOARCH }

// New arma un cliente con timeouts de 10 s (API) y 5 min (descarga) que no siguen redirecciones:
// un POST redirigido se convertiría en GET y el error no diría qué dirección configurar.
func New(baseURL, token, version string) *Client {
	noRedirect := func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }

	return &Client{
		BaseURL:      baseURL,
		Token:        token,
		Version:      version,
		Platform:     Platform(),
		HTTP:         &http.Client{Timeout: 10 * time.Second, CheckRedirect: noRedirect},
		DownloadHTTP: &http.Client{Timeout: 5 * time.Minute, CheckRedirect: noRedirect},
	}
}

// Pair vincula el agente con el código de un solo uso. No envía token.
func (c *Client) Pair(ctx context.Context, code, hostname string) (PairResult, error) {
	body := map[string]string{"code": code, "hostname": hostname, "platform": c.Platform, "version": c.Version}

	var out PairResult
	err := c.do(ctx, http.MethodPost, "pair", body, &out)

	return out, err
}

// Jobs reclama los trabajos pendientes del agente.
func (c *Client) Jobs(ctx context.Context) (JobsResult, error) {
	q := url.Values{"platform": {c.Platform}, "version": {c.Version}}

	var out JobsResult
	err := c.do(ctx, http.MethodGet, "jobs?"+q.Encode(), nil, &out)

	return out, err
}

type reportBody struct {
	Status string `json:"status"`
	Error  string `json:"error,omitempty"`
}

// Report envía el resultado de un trabajo: "printed" o "failed" con el error.
func (c *Client) Report(ctx context.Context, jobID int64, printed bool, errMsg string) error {
	body := reportBody{Status: "printed"}
	if !printed {
		body = reportBody{Status: "failed", Error: errMsg}
	}

	return c.do(ctx, http.MethodPost, fmt.Sprintf("jobs/%d/result", jobID), body, nil)
}

// ReportPrinters envía las impresoras de esta PC (una lista vacía va como [], no null).
func (c *Client) ReportPrinters(ctx context.Context, printers []Printer) error {
	if printers == nil {
		printers = []Printer{}
	}

	return c.do(ctx, http.MethodPost, "printers", map[string][]Printer{"printers": printers}, nil)
}

// DownloadBinary descarga el ejecutable de esta plataforma en w. Un cuerpo JSON es un error
// del servidor (llega con HTTP 200) y no se escribe nada.
func (c *Client) DownloadBinary(ctx context.Context, w io.Writer) error {
	resp, err := c.send(ctx, c.DownloadHTTP, http.MethodGet, "download/"+c.Platform, nil)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return classify(resp, readLimited(resp.Body), nil)
	}

	br := bufio.NewReader(resp.Body)
	first, _ := br.Peek(1)
	if strings.Contains(resp.Header.Get("Content-Type"), "json") || bytes.Equal(first, []byte("{")) {
		if err := classify(resp, readLimited(br), nil); err != nil {
			return err
		}
		return &ServerError{Status: resp.StatusCode, Message: "el servidor no devolvió el ejecutable"}
	}

	if _, err := io.Copy(w, br); err != nil {
		return fmt.Errorf("la descarga se interrumpió: %w", err)
	}

	return nil
}

func (c *Client) do(ctx context.Context, method, path string, body, out any) error {
	resp, err := c.send(ctx, c.HTTP, method, path, body)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	return classify(resp, readLimited(resp.Body), out)
}

func (c *Client) send(ctx context.Context, hc *http.Client, method, path string, body any) (*http.Response, error) {
	var reader io.Reader
	if body != nil {
		data, err := json.Marshal(body)
		if err != nil {
			return nil, err
		}
		reader = bytes.NewReader(data)
	}

	req, err := http.NewRequestWithContext(ctx, method, strings.TrimRight(c.BaseURL, "/")+"/api/print-agent/"+path, reader)
	if err != nil {
		return nil, fmt.Errorf("dirección del servidor inválida: %w", err)
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", fmt.Sprintf("print-agent/%s (%s)", c.Version, c.Platform))
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if c.Token != "" {
		req.Header.Set("Authorization", "Bearer "+c.Token)
	}

	resp, err := hc.Do(req)
	if err != nil {
		return nil, fmt.Errorf("no se pudo conectar con el servidor: %w", err)
	}

	return resp, nil
}

type envelopeBody struct {
	Error   json.RawMessage `json:"error"`
	Result  json.RawMessage `json:"result"`
	Success *bool           `json:"success"`
	Message string          `json:"message"`
}

// classify convierte la respuesta en error o decodifica result en out.
func classify(resp *http.Response, data []byte, out any) error {
	status := resp.StatusCode
	if status == http.StatusUnauthorized {
		return ErrUnauthorized
	}
	if status >= 300 && status <= 399 {
		return &ServerError{
			Status:  status,
			Message: fmt.Sprintf("el servidor redirige a %s: configure esa dirección", resp.Header.Get("Location")),
		}
	}

	var env envelopeBody
	jsonErr := json.Unmarshal(data, &env)

	if status < 200 || status > 299 || (jsonErr == nil && env.Success != nil && !*env.Success) {
		return &ServerError{Status: status, Message: message(env, status), RetryAfter: retryAfter(resp)}
	}
	if jsonErr != nil {
		return &ServerError{Status: status, Message: "respuesta inesperada del servidor (no es JSON)"}
	}
	if out != nil && len(env.Result) > 0 && string(env.Result) != "null" {
		if err := json.Unmarshal(env.Result, out); err != nil {
			return fmt.Errorf("respuesta inesperada del servidor: %w", err)
		}
	}

	return nil
}

func message(env envelopeBody, status int) string {
	var s string
	if len(env.Error) > 0 && json.Unmarshal(env.Error, &s) == nil && s != "" {
		return s
	}
	if env.Message != "" {
		return env.Message
	}
	if text := http.StatusText(status); text != "" && status != http.StatusOK {
		return text
	}

	return "el servidor rechazó la petición"
}

func retryAfter(resp *http.Response) time.Duration {
	if secs, err := strconv.Atoi(strings.TrimSpace(resp.Header.Get("Retry-After"))); err == nil && secs > 0 {
		return time.Duration(secs) * time.Second
	}

	return 0
}

func readLimited(r io.Reader) []byte {
	data, _ := io.ReadAll(io.LimitReader(r, maxBody))
	return data
}

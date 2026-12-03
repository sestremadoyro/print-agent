package api

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"
)

func newTestClient(base, token string) *Client {
	c := New(base, token, "1.0.0")
	c.Platform = "windows-amd64"
	return c
}

func envelope(result string) string {
	return `{"error":null,"result":` + result + `,"success":true,"unAuthorizedRequest":false}`
}

func readJSON(t *testing.T, r *http.Request) map[string]any {
	t.Helper()
	var m map[string]any
	if err := json.NewDecoder(r.Body).Decode(&m); err != nil {
		t.Errorf("body no es JSON: %v", err)
	}
	return m
}

func TestPairSendsCodeAndReturnsToken(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/api/print-agent/pair" {
			t.Errorf("petición %s %s", r.Method, r.URL.Path)
		}
		if r.Header.Get("Accept") != "application/json" || r.Header.Get("Content-Type") != "application/json" {
			t.Errorf("cabeceras Accept=%q Content-Type=%q", r.Header.Get("Accept"), r.Header.Get("Content-Type"))
		}
		if r.Header.Get("Authorization") != "" {
			t.Errorf("pair no debe llevar Authorization: %q", r.Header.Get("Authorization"))
		}
		if ua := r.Header.Get("User-Agent"); ua != "print-agent/1.0.0 (windows-amd64)" {
			t.Errorf("User-Agent = %q", ua)
		}
		want := map[string]any{"code": "ABCD2345", "hostname": "CAJA1", "platform": "windows-amd64", "version": "1.0.0"}
		if got := readJSON(t, r); !reflect.DeepEqual(got, want) {
			t.Errorf("body = %v, want %v", got, want)
		}
		io.WriteString(w, envelope(`{"token":"t","agent_id":7,"poll_seconds":2}`))
	}))
	defer srv.Close()

	got, err := newTestClient(srv.URL, "").Pair(context.Background(), "ABCD2345", "CAJA1")
	if err != nil {
		t.Fatalf("Pair: %v", err)
	}
	if want := (PairResult{Token: "t", AgentID: 7, PollSeconds: 2}); got != want {
		t.Fatalf("Pair = %+v, want %+v", got, want)
	}
}

func TestPairInvalidCodeReturnsServerMessage(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, `{"error":"Código de vinculación inválido o vencido","result":null,"success":false,"unAuthorizedRequest":false}`)
	}))
	defer srv.Close()

	_, err := newTestClient(srv.URL, "").Pair(context.Background(), "XXXX", "CAJA1")
	var se *ServerError
	if !errors.As(err, &se) || se.Message != "Código de vinculación inválido o vencido" {
		t.Fatalf("err = %#v, want ServerError con el mensaje del servidor", err)
	}
}

func TestJobsSendsBearerVersionAndPlatform(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/api/print-agent/jobs" {
			t.Errorf("petición %s %s", r.Method, r.URL.Path)
		}
		if r.URL.RawQuery != "platform=windows-amd64&version=1.0.0" {
			t.Errorf("query = %q", r.URL.RawQuery)
		}
		if r.Header.Get("Authorization") != "Bearer tok" {
			t.Errorf("Authorization = %q", r.Header.Get("Authorization"))
		}
		io.WriteString(w, envelope(`{"jobs":[{"id":15,"connection":"tcp","target":"10.0.0.5:9100","format":"escpos","payload":"SE9MQQ==","copies":2}],
			"poll_seconds":3,"update":{"version":"1.0.1","url":"http://x/api/print-agent/download/windows-amd64","sha256":"ab","sig":"c2ln"}}`))
	}))
	defer srv.Close()

	got, err := newTestClient(srv.URL, "tok").Jobs(context.Background())
	if err != nil {
		t.Fatalf("Jobs: %v", err)
	}
	want := JobsResult{
		Jobs:        []Job{{ID: 15, Connection: "tcp", Target: "10.0.0.5:9100", Format: "escpos", Payload: "SE9MQQ==", Copies: 2}},
		PollSeconds: 3,
		Update:      &UpdateInfo{Version: "1.0.1", URL: "http://x/api/print-agent/download/windows-amd64", SHA256: "ab", Sig: "c2ln"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("Jobs = %+v, want %+v", got, want)
	}
}

func TestJobsUnauthorized(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		io.WriteString(w, `{"error":"Token inválido","result":null,"success":false,"unAuthorizedRequest":true}`)
	}))
	defer srv.Close()

	_, err := newTestClient(srv.URL, "malo").Jobs(context.Background())
	if !errors.Is(err, ErrUnauthorized) {
		t.Fatalf("err = %v, want ErrUnauthorized", err)
	}
}

func TestBaseURLWithSubpathAndTrailingSlash(t *testing.T) {
	var path string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path = r.URL.Path
		io.WriteString(w, envelope(`{"jobs":[],"poll_seconds":2,"update":null}`))
	}))
	defer srv.Close()

	if _, err := newTestClient(srv.URL+"/backend/public/", "tok").Jobs(context.Background()); err != nil {
		t.Fatalf("Jobs: %v", err)
	}
	if path != "/backend/public/api/print-agent/jobs" {
		t.Fatalf("path = %q", path)
	}
}

func TestRedirectIsNotFollowed(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Location", "https://erp.x")
		w.WriteHeader(http.StatusMovedPermanently)
	}))
	defer srv.Close()

	_, err := newTestClient(srv.URL, "").Pair(context.Background(), "ABCD2345", "CAJA1")
	var se *ServerError
	if !errors.As(err, &se) || !strings.Contains(se.Message, "https://erp.x") {
		t.Fatalf("err = %#v, want ServerError que nombre https://erp.x", err)
	}
}

func TestTooManyRequestsCarriesRetryAfter(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Retry-After", "7")
		w.WriteHeader(http.StatusTooManyRequests)
		io.WriteString(w, `{"message":"Too Many Attempts."}`)
	}))
	defer srv.Close()

	_, err := newTestClient(srv.URL, "tok").Jobs(context.Background())
	var se *ServerError
	if !errors.As(err, &se) || se.Status != 429 || se.RetryAfter != 7*time.Second {
		t.Fatalf("err = %#v, want ServerError 429 con RetryAfter 7s", err)
	}
}

func TestValidationErrorUsesLaravelMessage(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnprocessableEntity)
		io.WriteString(w, `{"message":"The status field is required.","errors":{}}`)
	}))
	defer srv.Close()

	err := newTestClient(srv.URL, "tok").Report(context.Background(), 15, true, "")
	var se *ServerError
	if !errors.As(err, &se) || se.Status != 422 || se.Message != "The status field is required." {
		t.Fatalf("err = %#v, want ServerError 422 con el mensaje de Laravel", err)
	}
}

func TestReportSendsStatusAndError(t *testing.T) {
	var bodies []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/api/print-agent/jobs/15/result" {
			t.Errorf("petición %s %s", r.Method, r.URL.Path)
		}
		b, _ := io.ReadAll(r.Body)
		bodies = append(bodies, string(b))
		io.WriteString(w, envelope(`{"id":15,"state_id":40}`))
	}))
	defer srv.Close()

	c := newTestClient(srv.URL, "tok")
	if err := c.Report(context.Background(), 15, false, "sin papel"); err != nil {
		t.Fatalf("Report failed: %v", err)
	}
	if err := c.Report(context.Background(), 15, true, ""); err != nil {
		t.Fatalf("Report printed: %v", err)
	}
	want := []string{`{"status":"failed","error":"sin papel"}`, `{"status":"printed"}`}
	if !reflect.DeepEqual(bodies, want) {
		t.Fatalf("bodies = %q, want %q", bodies, want)
	}
}

func TestReportPrintersSendsEmptyListAsArray(t *testing.T) {
	var body string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/print-agent/printers" {
			t.Errorf("path = %q", r.URL.Path)
		}
		b, _ := io.ReadAll(r.Body)
		body = string(b)
		io.WriteString(w, envelope(`{"count":0}`))
	}))
	defer srv.Close()

	if err := newTestClient(srv.URL, "tok").ReportPrinters(context.Background(), nil); err != nil {
		t.Fatalf("ReportPrinters: %v", err)
	}
	if body != `{"printers":[]}` {
		t.Fatalf("body = %q", body)
	}
}

func TestDownloadBinaryWritesBody(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/api/print-agent/download/windows-amd64" {
			t.Errorf("petición %s %s", r.Method, r.URL.Path)
		}
		w.Header().Set("Content-Type", "application/octet-stream")
		io.WriteString(w, "MZbin")
	}))
	defer srv.Close()

	var buf bytes.Buffer
	if err := newTestClient(srv.URL, "tok").DownloadBinary(context.Background(), &buf); err != nil {
		t.Fatalf("DownloadBinary: %v", err)
	}
	if buf.String() != "MZbin" {
		t.Fatalf("descargado %q", buf.String())
	}
}

func TestDownloadBinaryJSONErrorIsServerError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		io.WriteString(w, `{"error":"No hay una versión publicada del agente","result":null,"success":false,"unAuthorizedRequest":false}`)
	}))
	defer srv.Close()

	var buf bytes.Buffer
	err := newTestClient(srv.URL, "tok").DownloadBinary(context.Background(), &buf)
	var se *ServerError
	if !errors.As(err, &se) || se.Message != "No hay una versión publicada del agente" {
		t.Fatalf("err = %#v, want ServerError con el mensaje del servidor", err)
	}
	if buf.Len() != 0 {
		t.Fatalf("se escribieron %d bytes", buf.Len())
	}
}

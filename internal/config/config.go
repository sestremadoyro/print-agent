// Package config guarda la dirección del servidor del ERP y el token del agente.
package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"strings"
)

// Config es lo que el agente necesita para hablar con el backend.
type Config struct {
	ServerURL string `json:"server_url"`
	Token     string `json:"token"`
	AgentID   int64  `json:"agent_id"`
}

// ErrNotConfigured indica que el agente todavía no se vinculó con el ERP.
var ErrNotConfigured = errors.New("el agente no está vinculado: ejecute el instalador")

// Path es la ruta por defecto del archivo de configuración.
func Path() string { return filepath.Join(Dir(), "config.json") }

// LogDir es la carpeta por defecto de los logs.
func LogDir() string { return filepath.Join(Dir(), "logs") }

// Load lee y valida la configuración.
func Load(path string) (Config, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return Config{}, ErrNotConfigured
	}
	if err != nil {
		return Config{}, fmt.Errorf("no se pudo leer la configuración %s: %w", path, err)
	}

	var c Config
	if err := json.Unmarshal(data, &c); err != nil {
		return Config{}, fmt.Errorf("configuración inválida en %s: %w", path, err)
	}
	if strings.TrimSpace(c.ServerURL) == "" || strings.TrimSpace(c.Token) == "" {
		return Config{}, fmt.Errorf("%w (%s no tiene servidor o token)", ErrNotConfigured, path)
	}

	return c, nil
}

// Save escribe la configuración de forma atómica (archivo temporal y renombrado).
func Save(path string, c Config) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return fmt.Errorf("no se pudo crear la carpeta de configuración: %w", err)
	}

	data, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return err
	}

	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return fmt.Errorf("no se pudo guardar la configuración: %w", err)
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return fmt.Errorf("no se pudo guardar la configuración: %w", err)
	}

	return nil
}

// NormalizeServerURL valida la dirección del servidor (http o https, con host, sin query ni
// fragmento) y la devuelve sin la "/" final, respetando una subcarpeta.
func NormalizeServerURL(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	invalid := fmt.Errorf("dirección del servidor inválida %q: use por ejemplo http://192.168.1.10:8000", raw)

	u, err := url.Parse(raw)
	if err != nil {
		return "", invalid
	}
	if (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.Opaque != "" {
		return "", invalid
	}
	if u.RawQuery != "" || u.ForceQuery || u.Fragment != "" || strings.Contains(raw, "#") {
		return "", invalid
	}

	u.Path = strings.TrimRight(u.Path, "/")
	u.RawPath = ""

	return u.String(), nil
}

package config

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestSaveLoadRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "sub", "config.json")
	want := Config{ServerURL: "http://1.2.3.4:8000", Token: "tok", AgentID: 7}

	if err := Save(path, want); err != nil {
		t.Fatalf("Save: %v", err)
	}
	got, err := Load(path)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if got != want {
		t.Fatalf("Load = %+v, want %+v", got, want)
	}
	if _, err := os.Stat(path + ".tmp"); !os.IsNotExist(err) {
		t.Fatalf("quedó el archivo temporal: %v", err)
	}
}

func TestLoadMissingFileReturnsErrNotConfigured(t *testing.T) {
	_, err := Load(filepath.Join(t.TempDir(), "no-existe.json"))
	if !errors.Is(err, ErrNotConfigured) {
		t.Fatalf("err = %v, want ErrNotConfigured", err)
	}
}

func TestLoadRejectsEmptyToken(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	if err := os.WriteFile(path, []byte(`{"server_url":"http://x","token":""}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(path); err == nil {
		t.Fatal("Load aceptó un token vacío")
	}
}

func TestNormalizeServerURL(t *testing.T) {
	ok := map[string]string{
		"http://1.2.3.4:8000/":                     "http://1.2.3.4:8000",
		" https://erp.cliente.pe/backend/public/ ": "https://erp.cliente.pe/backend/public",
		"HTTP://erp.cliente.pe":                    "http://erp.cliente.pe",
	}
	for in, want := range ok {
		got, err := NormalizeServerURL(in)
		if err != nil || got != want {
			t.Errorf("NormalizeServerURL(%q) = %q, %v; want %q", in, got, err, want)
		}
	}

	bad := []string{"erp.cliente.pe", "ftp://x", "http://", "http://x/?a=1", "http://x/#f", ""}
	for _, in := range bad {
		if got, err := NormalizeServerURL(in); err == nil {
			t.Errorf("NormalizeServerURL(%q) = %q, want error", in, got)
		}
	}
}

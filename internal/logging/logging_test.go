package logging

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestNewWritesToFileInDir(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "logs")

	l, closer, err := New(dir, false)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	l.Print("hola")
	if err := closer.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}

	data, err := os.ReadFile(filepath.Join(dir, "print-agent.log"))
	if err != nil {
		t.Fatalf("leer log: %v", err)
	}
	if !strings.Contains(string(data), "hola") {
		t.Fatalf("log = %q", data)
	}
}

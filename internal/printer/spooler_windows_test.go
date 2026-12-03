//go:build windows

package printer

import (
	"os"
	"strings"
	"testing"
	"time"
)

func TestSpoolerUnknownPrinterKeepsName(t *testing.T) {
	name := "Térmica (Caja) 1.2 inexistente"

	err := Print("spooler", name, []byte("HOLA"), 1)
	if err == nil || !strings.Contains(err.Error(), name) {
		t.Fatalf("err = %v, want error con el nombre exacto %q", err, name)
	}
}

func TestListReturnsInstalledPrinters(t *testing.T) {
	list, err := List()
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	for _, p := range list {
		if p.Name == "" {
			t.Errorf("impresora sin nombre: %+v", p)
		}
	}
	t.Logf("%d impresoras: %+v", len(list), list)
}

func TestSpoolerRealPrinter(t *testing.T) {
	name := os.Getenv("PRINT_AGENT_TEST_PRINTER")
	if name == "" {
		t.Skip("PRINT_AGENT_TEST_PRINTER vacío: sin impresora real para probar")
	}
	host, _ := os.Hostname()

	if err := Print("spooler", name, TestTicket(host, time.Now()), 1); err != nil {
		t.Fatalf("Print: %v", err)
	}
}

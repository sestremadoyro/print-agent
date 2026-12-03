package printer

import (
	"bytes"
	"io"
	"net"
	"strings"
	"testing"
	"time"
)

func TestTCPAddress(t *testing.T) {
	ok := map[string]string{
		"10.0.0.5":      "10.0.0.5:9100",
		"10.0.0.5:9101": "10.0.0.5:9101",
		"cocina-1":      "cocina-1:9100",
		"[fe80::1]":     "[fe80::1]:9100",
		" 10.0.0.6 ":    "10.0.0.6:9100",
	}
	for in, want := range ok {
		if got, err := TCPAddress(in); err != nil || got != want {
			t.Errorf("TCPAddress(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
	if got, err := TCPAddress(" "); err == nil {
		t.Errorf("TCPAddress(\" \") = %q, want error", got)
	}
}

func TestPrintTCPSendsDataCopies(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()

	received := make(chan []byte, 1)
	go func() {
		conn, err := ln.Accept()
		if err != nil {
			received <- nil
			return
		}
		defer conn.Close()
		data, _ := io.ReadAll(conn)
		received <- data
	}()

	if err := Print("tcp", ln.Addr().String(), []byte("HOLA"), 2); err != nil {
		t.Fatalf("Print: %v", err)
	}
	select {
	case got := <-received:
		if !bytes.Equal(got, []byte("HOLAHOLA")) {
			t.Fatalf("recibido %q", got)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("no llegaron los datos")
	}
}

func TestPrintTCPRefusedNamesTarget(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := ln.Addr().String()
	ln.Close()

	start := time.Now()
	err = Print("tcp", addr, []byte("HOLA"), 1)
	if err == nil || !strings.Contains(err.Error(), addr) {
		t.Fatalf("err = %v, want error que nombre %s", err, addr)
	}
	if elapsed := time.Since(start); elapsed > DialTimeout+time.Second {
		t.Fatalf("tardó %s", elapsed)
	}
}

func TestPrintUnknownConnection(t *testing.T) {
	err := Print("usb", "x", []byte("HOLA"), 1)
	if err == nil || !strings.Contains(err.Error(), `"usb"`) {
		t.Fatalf("err = %v", err)
	}
}

func TestTestTicketStartsWithInitAndEndsWithCut(t *testing.T) {
	ticket := TestTicket("CAJA-1", time.Date(2026, 12, 3, 9, 5, 0, 0, time.UTC))

	if !bytes.HasPrefix(ticket, []byte("\x1b@")) || !bytes.HasSuffix(ticket, []byte("\x1dVA\x03")) {
		t.Fatalf("ticket = %q", ticket)
	}
	for _, want := range []string{"PRUEBA DEL AGENTE DE IMPRESION\n", "CAJA-1", "03/12/2026 09:05"} {
		if !bytes.Contains(ticket, []byte(want)) {
			t.Errorf("el ticket no contiene %q", want)
		}
	}
}

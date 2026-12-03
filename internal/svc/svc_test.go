package svc

import (
	"context"
	"io"
	"log"
	"reflect"
	"testing"
	"time"
)

func TestConfigRunsTheRunSubcommand(t *testing.T) {
	c := Config(`C:\x.exe`)

	if c.Name != "PrintAgent" || c.DisplayName != "Agente de impresión" {
		t.Fatalf("Name=%q DisplayName=%q", c.Name, c.DisplayName)
	}
	if c.Executable != `C:\x.exe` || !reflect.DeepEqual(c.Arguments, []string{"run"}) {
		t.Fatalf("Executable=%q Arguments=%q", c.Executable, c.Arguments)
	}
	if c.Option["StartType"] != "automatic" {
		t.Fatalf("StartType = %v", c.Option["StartType"])
	}
}

func TestProgramStopCancelsContext(t *testing.T) {
	cancelled := make(chan struct{})
	p := newProgram(func(ctx context.Context) error {
		<-ctx.Done()
		close(cancelled)
		return nil
	}, log.New(io.Discard, "", 0))

	if err := p.Start(nil); err != nil {
		t.Fatalf("Start: %v", err)
	}
	if err := p.Stop(nil); err != nil {
		t.Fatalf("Stop: %v", err)
	}

	select {
	case <-cancelled:
	case <-time.After(time.Second):
		t.Fatal("la función no vio la cancelación")
	}
}

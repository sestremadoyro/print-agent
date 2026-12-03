package installer

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"

	"print-agent/internal/api"
	"print-agent/internal/config"
	"print-agent/internal/printer"
)

type fakeSteps struct {
	calls     []string
	pairCode  string
	pairErr   error
	saved     config.Config
	listErr   error
	removeErr error
}

func (f *fakeSteps) add(s string) { f.calls = append(f.calls, s) }

func (f *fakeSteps) Pair(_ context.Context, server, code string) (api.PairResult, error) {
	f.add("Pair")
	f.pairCode = code
	if f.pairErr != nil {
		return api.PairResult{}, f.pairErr
	}
	return api.PairResult{Token: "t", AgentID: 7, PollSeconds: 2}, nil
}

func (f *fakeSteps) StopService() error   { f.add("StopService"); return nil }
func (f *fakeSteps) InstallBinary() error { f.add("InstallBinary"); return nil }
func (f *fakeSteps) SaveConfig(c config.Config) error {
	f.add("SaveConfig")
	f.saved = c
	return nil
}
func (f *fakeSteps) EnsureService() error { f.add("EnsureService"); return nil }
func (f *fakeSteps) StartService() error  { f.add("StartService"); return nil }
func (f *fakeSteps) ListPrinters() ([]printer.Info, error) {
	f.add("ListPrinters")
	if f.listErr != nil {
		return nil, f.listErr
	}
	return []printer.Info{{Name: "EPSON TM-T20", Default: true}}, nil
}
func (f *fakeSteps) RemoveService() error { f.add("RemoveService"); return nil }
func (f *fakeSteps) RemoveConfig() error  { f.add("RemoveConfig"); return nil }
func (f *fakeSteps) RemoveBinary() error  { f.add("RemoveBinary"); return f.removeErr }

func TestInstallPairsBeforeTouchingTheService(t *testing.T) {
	s := &fakeSteps{}

	res, err := Install(context.Background(), s, "http://1.2.3.4:8000/", " abcd2345 ")
	if err != nil {
		t.Fatalf("Install: %v", err)
	}

	want := []string{"Pair", "StopService", "InstallBinary", "SaveConfig", "EnsureService", "StartService", "ListPrinters"}
	if !reflect.DeepEqual(s.calls, want) {
		t.Fatalf("calls = %q, want %q", s.calls, want)
	}
	if s.pairCode != "ABCD2345" {
		t.Fatalf("Pair recibió %q", s.pairCode)
	}
	if want := (config.Config{ServerURL: "http://1.2.3.4:8000", Token: "t", AgentID: 7}); s.saved != want {
		t.Fatalf("SaveConfig recibió %+v, want %+v", s.saved, want)
	}
	if res.AgentID != 7 || len(res.Printers) != 1 || len(res.Warnings) != 0 {
		t.Fatalf("Result = %+v", res)
	}
}

func TestInstallPairFailureChangesNothing(t *testing.T) {
	s := &fakeSteps{pairErr: &api.ServerError{Status: 200, Message: "Código de vinculación inválido o vencido"}}

	_, err := Install(context.Background(), s, "http://1.2.3.4:8000", "ABCD2345")

	var se *api.ServerError
	if !errors.As(err, &se) || se.Message != "Código de vinculación inválido o vencido" {
		t.Fatalf("err = %v", err)
	}
	if !reflect.DeepEqual(s.calls, []string{"Pair"}) {
		t.Fatalf("calls = %q, want solo Pair", s.calls)
	}
}

func TestInstallRejectsInvalidServerOrEmptyCode(t *testing.T) {
	for _, c := range [][2]string{{"erp.cliente.pe", "ABCD2345"}, {"http://1.2.3.4:8000", "  "}} {
		s := &fakeSteps{}
		if _, err := Install(context.Background(), s, c[0], c[1]); err == nil {
			t.Errorf("Install(%q, %q) no devolvió error", c[0], c[1])
		}
		if len(s.calls) != 0 {
			t.Errorf("Install(%q, %q) llamó %q", c[0], c[1], s.calls)
		}
	}
}

func TestInstallPrinterListFailureIsAWarning(t *testing.T) {
	s := &fakeSteps{listErr: errors.New("spooler detenido")}

	res, err := Install(context.Background(), s, "http://1.2.3.4:8000", "ABCD2345")
	if err != nil {
		t.Fatalf("Install: %v", err)
	}
	if len(res.Warnings) != 1 || !strings.Contains(res.Warnings[0], "spooler detenido") {
		t.Fatalf("Warnings = %q", res.Warnings)
	}
}

func TestUninstallRemovesServiceConfigAndBinary(t *testing.T) {
	t.Setenv("ProgramFiles", `C:\Program Files`)

	s := &fakeSteps{}
	warnings, err := Uninstall(s)
	if err != nil || len(warnings) != 0 {
		t.Fatalf("Uninstall = %q, %v", warnings, err)
	}
	if want := []string{"StopService", "RemoveService", "RemoveConfig", "RemoveBinary"}; !reflect.DeepEqual(s.calls, want) {
		t.Fatalf("calls = %q, want %q", s.calls, want)
	}

	s = &fakeSteps{removeErr: errors.New("acceso denegado")}
	warnings, err = Uninstall(s)
	if err != nil || len(warnings) != 1 || !strings.Contains(warnings[0], `Puede borrar C:\Program Files\PrintAgent`) {
		t.Fatalf("Uninstall = %q, %v", warnings, err)
	}
}

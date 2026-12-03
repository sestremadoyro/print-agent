package installer

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"print-agent/internal/api"
	"print-agent/internal/config"
	"print-agent/internal/printer"
	"print-agent/internal/svc"
)

type systemSteps struct {
	exe     string
	size    int64
	version string
}

// NewSteps arma los pasos reales: exe es el instalador que se está ejecutando y size su tamaño
// sin trailer.
func NewSteps(exe string, size int64, version string) Steps {
	return &systemSteps{exe: exe, size: size, version: version}
}

func (s *systemSteps) Pair(ctx context.Context, server, code string) (api.PairResult, error) {
	host, _ := os.Hostname()

	return api.New(server, "", s.version).Pair(ctx, code, host)
}

func (s *systemSteps) StopService() error { return svc.Stop() }

func (s *systemSteps) InstallBinary() error {
	dst := ProgramExe()
	if samePath(s.exe, dst) {
		return nil
	}

	return CopyExecutable(s.exe, s.size, dst)
}

// SaveConfig guarda el token y deja la carpeta solo para SYSTEM y Administradores (SIDs, para
// que funcione con Windows en cualquier idioma).
func (s *systemSteps) SaveConfig(c config.Config) error {
	if err := config.Save(config.Path(), c); err != nil {
		return err
	}

	out, err := exec.Command("icacls", config.Dir(), "/inheritance:r",
		"/grant:r", "*S-1-5-18:(OI)(CI)F", "*S-1-5-32-544:(OI)(CI)F").CombinedOutput()
	if err != nil {
		return fmt.Errorf("icacls: %v: %s", err, strings.TrimSpace(string(out)))
	}

	return nil
}

func (s *systemSteps) EnsureService() error {
	if !svc.Installed() {
		if err := svc.Install(ProgramExe()); err != nil {
			return err
		}
	}

	return svc.SetRecovery()
}

func (s *systemSteps) StartService() error { return svc.Start() }

func (s *systemSteps) ListPrinters() ([]printer.Info, error) { return printer.List() }

func (s *systemSteps) RemoveService() error { return svc.Uninstall() }

func (s *systemSteps) RemoveConfig() error { return os.RemoveAll(config.Dir()) }

func (s *systemSteps) RemoveBinary() error { return os.RemoveAll(ProgramDir()) }

func samePath(a, b string) bool {
	ca, errA := filepath.Abs(a)
	cb, errB := filepath.Abs(b)

	return errA == nil && errB == nil && strings.EqualFold(filepath.Clean(ca), filepath.Clean(cb))
}

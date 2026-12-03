package installer

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"print-agent/internal/api"
	"print-agent/internal/config"
	"print-agent/internal/printer"
)

// Steps son las acciones de la instalación; en Windows las hace NewSteps, en las pruebas un doble.
type Steps interface {
	Pair(ctx context.Context, server, code string) (api.PairResult, error)
	StopService() error
	InstallBinary() error
	SaveConfig(c config.Config) error
	EnsureService() error
	StartService() error
	ListPrinters() ([]printer.Info, error)
	RemoveService() error
	RemoveConfig() error
	RemoveBinary() error
}

// Result es lo que se le muestra al administrador al terminar.
type Result struct {
	AgentID  int64
	Printers []printer.Info
	Warnings []string
}

// ProgramDir es %ProgramFiles%\PrintAgent.
func ProgramDir() string {
	base := os.Getenv("ProgramFiles")
	if base == "" {
		base = `C:\Program Files`
	}

	return filepath.Join(base, "PrintAgent")
}

// ProgramExe es la ruta del ejecutable instalado.
func ProgramExe() string { return filepath.Join(ProgramDir(), "print-agent.exe") }

// Install vincula primero (si el código no sirve, no se toca nada) y después reemplaza el
// programa, guarda la configuración e instala y arranca el servicio.
func Install(ctx context.Context, s Steps, server, code string) (Result, error) {
	server, err := config.NormalizeServerURL(server)
	if err != nil {
		return Result{}, err
	}
	code = strings.ToUpper(strings.TrimSpace(code))
	if code == "" {
		return Result{}, errors.New("falta el código de vinculación")
	}

	paired, err := s.Pair(ctx, server, code)
	if err != nil {
		return Result{}, err
	}

	steps := []struct {
		what string
		run  func() error
	}{
		{"detener el servicio anterior", s.StopService},
		{"copiar el programa", s.InstallBinary},
		{"guardar la configuración", func() error {
			return s.SaveConfig(config.Config{ServerURL: server, Token: paired.Token, AgentID: paired.AgentID})
		}},
		{"instalar el servicio", s.EnsureService},
		{"iniciar el servicio", s.StartService},
	}
	for _, step := range steps {
		if err := step.run(); err != nil {
			return Result{}, fmt.Errorf("no se pudo %s: %w", step.what, err)
		}
	}

	res := Result{AgentID: paired.AgentID}
	if list, err := s.ListPrinters(); err != nil {
		res.Warnings = append(res.Warnings, fmt.Sprintf("No se pudo listar las impresoras: %v", err))
	} else {
		res.Printers = list
	}

	return res, nil
}

// Uninstall detiene y quita el servicio, y borra la configuración y el programa.
func Uninstall(s Steps) ([]string, error) {
	if err := s.StopService(); err != nil {
		return nil, fmt.Errorf("no se pudo detener el servicio: %w", err)
	}
	if err := s.RemoveService(); err != nil {
		return nil, fmt.Errorf("no se pudo quitar el servicio: %w", err)
	}

	var warnings []string
	if err := s.RemoveConfig(); err != nil {
		warnings = append(warnings, fmt.Sprintf("No se pudo borrar la configuración (%v). Puede borrar %s", err, config.Dir()))
	}
	if err := s.RemoveBinary(); err != nil {
		warnings = append(warnings, fmt.Sprintf("No se pudo borrar el programa (%v). Puede borrar %s", err, ProgramDir()))
	}

	return warnings, nil
}

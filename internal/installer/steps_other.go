//go:build !windows

package installer

import (
	"context"
	"errors"
	"os"

	"print-agent/internal/api"
	"print-agent/internal/config"
	"print-agent/internal/printer"
)

var errUnsupported = errors.New("la instalación automática solo está disponible en Windows; use: print-agent run -config <ruta>")

type unsupportedSteps struct{}

// NewSteps fuera de Windows: todos los pasos devuelven errUnsupported.
func NewSteps(string, int64, string) Steps { return unsupportedSteps{} }

func (unsupportedSteps) Pair(context.Context, string, string) (api.PairResult, error) {
	return api.PairResult{}, errUnsupported
}
func (unsupportedSteps) StopService() error                    { return errUnsupported }
func (unsupportedSteps) InstallBinary() error                  { return errUnsupported }
func (unsupportedSteps) SaveConfig(config.Config) error        { return errUnsupported }
func (unsupportedSteps) EnsureService() error                  { return errUnsupported }
func (unsupportedSteps) StartService() error                   { return errUnsupported }
func (unsupportedSteps) ListPrinters() ([]printer.Info, error) { return nil, errUnsupported }
func (unsupportedSteps) RemoveService() error                  { return errUnsupported }
func (unsupportedSteps) RemoveConfig() error                   { return errUnsupported }
func (unsupportedSteps) RemoveBinary() error                   { return errUnsupported }

// IsElevated: root fuera de Windows.
func IsElevated() bool { return os.Geteuid() == 0 }

// RelaunchElevated no existe fuera de Windows.
func RelaunchElevated([]string) error { return errUnsupported }

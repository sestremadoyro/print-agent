// Package svc instala y corre el agente como servicio de Windows.
package svc

import (
	"context"
	"errors"
	"log"
	"os"
	"time"

	"github.com/kardianos/service"
)

const (
	Name        = "PrintAgent"
	DisplayName = "Agente de impresión"
	description = "Recibe los trabajos de impresión del ERP y los envía a las impresoras de esta PC."
	stopTimeout = 10 * time.Second
)

// Config es la definición del servicio: LocalSystem, inicio automático, argumento "run".
func Config(exePath string) *service.Config {
	return &service.Config{
		Name:        Name,
		DisplayName: DisplayName,
		Description: description,
		Executable:  exePath,
		Arguments:   []string{"run"},
		Option:      service.KeyValue{"StartType": "automatic"},
	}
}

type program struct {
	fn     func(ctx context.Context) error
	log    *log.Logger
	cancel context.CancelFunc
	done   chan struct{}
}

func newProgram(fn func(ctx context.Context) error, l *log.Logger) *program {
	return &program{fn: fn, log: l}
}

func (p *program) Start(service.Service) error {
	ctx, cancel := context.WithCancel(context.Background())
	p.cancel = cancel
	p.done = make(chan struct{})

	go func() {
		defer close(p.done)
		if err := p.fn(ctx); err != nil {
			p.log.Printf("El agente se detuvo con error: %v", err)
		}
	}()

	return nil
}

func (p *program) Stop(service.Service) error {
	if p.cancel == nil {
		return nil
	}
	p.cancel()

	select {
	case <-p.done:
	case <-time.After(stopTimeout):
		p.log.Print("El agente no terminó en 10 s; se detiene igual")
	}

	return nil
}

// Run corre fn como servicio (o en primer plano desde una consola, hasta Ctrl+C).
func Run(fn func(ctx context.Context) error, l *log.Logger) error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}

	s, err := service.New(newProgram(fn, l), Config(exe))
	if err != nil {
		return err
	}

	return s.Run()
}

// Interactive dice si el proceso corre desde una consola (no lo lanzó el administrador de servicios).
func Interactive() bool { return service.Interactive() }

func handle(exePath string) (service.Service, error) {
	if exePath == "" {
		exe, err := os.Executable()
		if err != nil {
			return nil, err
		}
		exePath = exe
	}

	return service.New(newProgram(nil, nil), Config(exePath))
}

// Install registra el servicio apuntando a exePath.
func Install(exePath string) error {
	s, err := handle(exePath)
	if err != nil {
		return err
	}

	return s.Install()
}

// Installed dice si el servicio existe.
func Installed() bool {
	s, err := handle("")
	if err != nil {
		return false
	}
	_, err = s.Status()

	return !errors.Is(err, service.ErrNotInstalled)
}

// Uninstall borra el servicio (sin error si no existe).
func Uninstall() error {
	if !Installed() {
		return nil
	}
	s, err := handle("")
	if err != nil {
		return err
	}

	return s.Uninstall()
}

// Start arranca el servicio.
func Start() error {
	s, err := handle("")
	if err != nil {
		return err
	}

	return s.Start()
}

// Stop detiene el servicio (sin error si no existe o ya está detenido).
func Stop() error {
	s, err := handle("")
	if err != nil {
		return err
	}
	status, err := s.Status()
	if errors.Is(err, service.ErrNotInstalled) || status != service.StatusRunning {
		return nil
	}

	return s.Stop()
}

// Status devuelve "en ejecución", "detenido", "no instalado" o "desconocido".
func Status() string {
	s, err := handle("")
	if err != nil {
		return "desconocido"
	}

	status, err := s.Status()
	switch {
	case errors.Is(err, service.ErrNotInstalled):
		return "no instalado"
	case err != nil:
		return "desconocido"
	case status == service.StatusRunning:
		return "en ejecución"
	case status == service.StatusStopped:
		return "detenido"
	default:
		return "desconocido"
	}
}

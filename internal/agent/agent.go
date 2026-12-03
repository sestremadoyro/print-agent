// Package agent es el bucle del agente: pide trabajos al backend, los imprime, reporta el
// resultado y aplica las actualizaciones.
package agent

import (
	"context"
	"encoding/base64"
	"errors"
	"io"
	"log"
	"os"
	"time"

	"print-agent/internal/api"
	"print-agent/internal/printer"
)

// API es lo que el bucle usa del backend.
type API interface {
	Jobs(ctx context.Context) (api.JobsResult, error)
	Report(ctx context.Context, jobID int64, printed bool, errMsg string) error
	ReportPrinters(ctx context.Context, printers []api.Printer) error
}

// Printer imprime en crudo y lista las impresoras de la PC.
type Printer interface {
	Print(connection, target string, data []byte, copies int) error
	List() ([]printer.Info, error)
}

// Updater reemplaza el ejecutable por la versión nueva.
type Updater interface {
	Apply(ctx context.Context, info api.UpdateInfo) error
}

const (
	defaultPoll        = 2 * time.Second
	minPoll            = 1 * time.Second
	maxPoll            = 60 * time.Second
	maxBackoff         = 30 * time.Second
	unauthorizedWait   = 60 * time.Second
	printersEvery      = 10 * time.Minute
	updateRetryAfter   = time.Hour
	recentJobs         = 200
	restartAfterUpdate = 3
	invalidPayload     = "datos del trabajo inválidos"
	connectedMessage   = "Conectado con el servidor"
)

type result struct {
	id      int64
	printed bool
	err     string
}

// Agent guarda el estado del bucle entre vueltas. Updater puede ser nil (sin actualizaciones).
type Agent struct {
	API     API
	Printer Printer
	Updater Updater
	Version string
	Log     *log.Logger
	Now     func() time.Time
	Exit    func(int)

	pending      []result
	recent       map[int64]result
	recentOrder  []int64
	poll         time.Duration
	backoff      time.Duration
	state        string
	printersAt   time.Time
	printersSent bool
	failedUpdate string
	failedAt     time.Time
}

// Run repite Step y espera lo que devuelve, hasta que se cancele ctx.
func (a *Agent) Run(ctx context.Context) error {
	for {
		if ctx.Err() != nil {
			return nil
		}

		wait := a.Step(ctx)
		if wait <= 0 {
			continue
		}

		timer := time.NewTimer(wait)
		select {
		case <-ctx.Done():
			timer.Stop()
			return nil
		case <-timer.C:
		}
	}
}

// Step hace una vuelta y devuelve cuánto esperar antes de la siguiente.
func (a *Agent) Step(ctx context.Context) time.Duration {
	a.defaults()

	if wait, stop := a.reportPrinters(ctx); stop {
		return wait
	}
	if err := a.flush(ctx); err != nil {
		return a.fail(err)
	}

	res, err := a.API.Jobs(ctx)
	if err != nil {
		return a.fail(err)
	}
	a.backoff = 0
	a.poll = clampPoll(res.PollSeconds)
	a.setState(connectedMessage)

	a.printBatch(res.Jobs)
	if err := a.flush(ctx); err != nil {
		return a.fail(err)
	}

	a.maybeUpdate(ctx, res.Update)

	if len(res.Jobs) > 0 {
		return 0
	}

	return a.poll
}

func (a *Agent) defaults() {
	if a.Now == nil {
		a.Now = time.Now
	}
	if a.Log == nil {
		a.Log = log.New(io.Discard, "", 0)
	}
	if a.Exit == nil {
		a.Exit = os.Exit
	}
	if a.recent == nil {
		a.recent = map[int64]result{}
	}
	if a.poll == 0 {
		a.poll = defaultPoll
	}
}

// reportPrinters envía las impresoras al arrancar y cada 10 minutos. Si el servidor no responde,
// la vuelta termina ahí (stop) con la espera de error.
func (a *Agent) reportPrinters(ctx context.Context) (time.Duration, bool) {
	now := a.Now()
	if a.printersSent && now.Sub(a.printersAt) < printersEvery {
		return 0, false
	}

	list, err := a.Printer.List()
	if err != nil {
		a.Log.Printf("No se pudo listar las impresoras de esta PC: %v", err)
		a.printersSent, a.printersAt = true, now
		return 0, false
	}

	printers := make([]api.Printer, 0, len(list))
	for _, p := range list {
		printers = append(printers, api.Printer{Name: p.Name, Driver: p.Driver, Port: p.Port, Default: p.Default})
	}

	if err := a.API.ReportPrinters(ctx, printers); err != nil {
		if transient(err) || errors.Is(err, api.ErrUnauthorized) {
			return a.fail(err), true
		}
		a.Log.Printf("El servidor rechazó la lista de impresoras: %v", err)
	}
	a.printersSent, a.printersAt = true, now

	return 0, false
}

// flush reenvía los resultados pendientes, en orden. Devuelve el error que debe cortar la
// vuelta (red, 5xx, 429 o 401); un 4xx descarta ese resultado y sigue.
func (a *Agent) flush(ctx context.Context) error {
	for len(a.pending) > 0 {
		r := a.pending[0]
		err := a.API.Report(ctx, r.id, r.printed, r.err)
		switch {
		case err == nil:
			a.pending = a.pending[1:]
		case errors.Is(err, api.ErrUnauthorized):
			a.pending = nil
			return err
		case transient(err):
			return err
		default:
			a.Log.Printf("Se descarta el resultado del trabajo %d: %v", r.id, err)
			a.pending = a.pending[1:]
		}
	}

	return nil
}

// printBatch imprime los trabajos uno por uno. Un trabajo ya visto no se reimprime (se vuelve a
// encolar su resultado) y un destino que falla no se reintenta dentro del mismo lote.
func (a *Agent) printBatch(jobs []api.Job) {
	failed := map[string]string{}

	for _, job := range jobs {
		if prev, seen := a.recent[job.ID]; seen {
			a.pending = append(a.pending, prev)
			continue
		}

		r := result{id: job.ID, printed: true}
		dest := job.Connection + "|" + job.Target
		data, err := base64.StdEncoding.DecodeString(job.Payload)

		switch {
		case err != nil:
			r = result{id: job.ID, err: invalidPayload}
		case failed[dest] != "":
			r = result{id: job.ID, err: failed[dest]}
		default:
			if err := a.Printer.Print(job.Connection, job.Target, data, job.Copies); err != nil {
				failed[dest] = err.Error()
				r = result{id: job.ID, err: err.Error()}
			}
		}

		if r.printed {
			a.Log.Printf("Trabajo %d impreso en %s %s", job.ID, job.Connection, job.Target)
		} else {
			a.Log.Printf("Trabajo %d falló: %s", job.ID, r.err)
		}
		a.remember(r)
		a.pending = append(a.pending, r)
	}
}

func (a *Agent) remember(r result) {
	if _, ok := a.recent[r.id]; !ok {
		a.recentOrder = append(a.recentOrder, r.id)
	}
	a.recent[r.id] = r

	for len(a.recentOrder) > recentJobs {
		delete(a.recent, a.recentOrder[0])
		a.recentOrder = a.recentOrder[1:]
	}
}

func (a *Agent) maybeUpdate(ctx context.Context, info *api.UpdateInfo) {
	if info == nil || a.Updater == nil || a.Version == "dev" || info.Version == "" || info.Version == a.Version {
		return
	}
	if info.Version == a.failedUpdate && a.Now().Sub(a.failedAt) < updateRetryAfter {
		return
	}

	a.Log.Printf("Actualizando de la versión %s a la %s", a.Version, info.Version)
	if err := a.Updater.Apply(ctx, *info); err != nil {
		a.Log.Printf("No se pudo actualizar a la versión %s: %v (se reintentará en 1 hora)", info.Version, err)
		a.failedUpdate, a.failedAt = info.Version, a.Now()
		return
	}

	a.Log.Printf("Versión %s instalada; el servicio se reinicia", info.Version)
	a.Exit(restartAfterUpdate)
}

// fail registra el error (solo si cambió) y devuelve la espera que corresponde.
func (a *Agent) fail(err error) time.Duration {
	a.setState(err.Error())

	if errors.Is(err, api.ErrUnauthorized) {
		return unauthorizedWait
	}

	if a.backoff == 0 {
		a.backoff = 2 * a.poll
	} else {
		a.backoff *= 2
	}
	if a.backoff > maxBackoff {
		a.backoff = maxBackoff
	}

	var se *api.ServerError
	if errors.As(err, &se) && se.Status == 429 && se.RetryAfter > a.backoff {
		return se.RetryAfter
	}

	return a.backoff
}

func (a *Agent) setState(msg string) {
	if msg == a.state {
		return
	}
	a.state = msg
	a.Log.Print(msg)
}

// transient: el error puede resolverse solo (red, 5xx, 429, redirección); un 4xx no.
func transient(err error) bool {
	var se *api.ServerError
	if !errors.As(err, &se) {
		return true
	}

	return se.Status == 429 || se.Status >= 500 || (se.Status >= 300 && se.Status <= 399) || se.Status == 0
}

func clampPoll(seconds int) time.Duration {
	if seconds <= 0 {
		return defaultPoll
	}

	d := time.Duration(seconds) * time.Second
	if d < minPoll {
		return minPoll
	}
	if d > maxPoll {
		return maxPoll
	}

	return d
}

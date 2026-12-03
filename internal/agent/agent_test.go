package agent

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"log"
	"reflect"
	"strings"
	"testing"
	"time"

	"print-agent/internal/api"
	"print-agent/internal/printer"
)

type recorder struct{ calls []string }

func (r *recorder) add(s string) { r.calls = append(r.calls, s) }

type jobsResp struct {
	res api.JobsResult
	err error
}

type fakeAPI struct {
	rec         *recorder
	jobs        []jobsResp
	reportErrs  []error
	printersErr error
	reported    [][]api.Printer
}

func (f *fakeAPI) Jobs(context.Context) (api.JobsResult, error) {
	f.rec.add("jobs")
	if len(f.jobs) == 0 {
		return api.JobsResult{PollSeconds: 2}, nil
	}
	r := f.jobs[0]
	f.jobs = f.jobs[1:]
	return r.res, r.err
}

func (f *fakeAPI) Report(_ context.Context, id int64, printed bool, msg string) error {
	f.rec.add(fmt.Sprintf("report %d %v %s", id, printed, msg))
	if len(f.reportErrs) == 0 {
		return nil
	}
	err := f.reportErrs[0]
	f.reportErrs = f.reportErrs[1:]
	return err
}

func (f *fakeAPI) ReportPrinters(_ context.Context, p []api.Printer) error {
	f.rec.add("printers")
	f.reported = append(f.reported, p)
	return f.printersErr
}

type fakePrinter struct {
	rec  *recorder
	errs map[string]error
	list []printer.Info
}

func (f *fakePrinter) Print(connection, target string, data []byte, copies int) error {
	f.rec.add(fmt.Sprintf("print %s %s %q %d", connection, target, data, copies))
	return f.errs[target]
}

func (f *fakePrinter) List() ([]printer.Info, error) { return f.list, nil }

type fakeUpdater struct {
	rec *recorder
	err error
}

func (f *fakeUpdater) Apply(_ context.Context, info api.UpdateInfo) error {
	f.rec.add("apply " + info.Version)
	return f.err
}

type harness struct {
	a    *Agent
	rec  *recorder
	api  *fakeAPI
	pr   *fakePrinter
	up   *fakeUpdater
	now  time.Time
	logs *bytes.Buffer
	exit []int
}

func newHarness() *harness {
	h := &harness{rec: &recorder{}, now: time.Date(2026, 12, 3, 9, 0, 0, 0, time.UTC), logs: &bytes.Buffer{}}
	h.api = &fakeAPI{rec: h.rec}
	h.pr = &fakePrinter{rec: h.rec, errs: map[string]error{}}
	h.up = &fakeUpdater{rec: h.rec}
	h.a = &Agent{
		API:     h.api,
		Printer: h.pr,
		Updater: h.up,
		Version: "1.0.0",
		Log:     log.New(h.logs, "", 0),
		Now:     func() time.Time { return h.now },
		Exit:    func(code int) { h.exit = append(h.exit, code) },
	}
	return h
}

func (h *harness) step() time.Duration { return h.a.Step(context.Background()) }

// calls devuelve las llamadas registradas, sin el reporte de impresoras.
func (h *harness) calls() []string {
	var out []string
	for _, c := range h.rec.calls {
		if c != "printers" {
			out = append(out, c)
		}
	}
	return out
}

func (h *harness) count(prefix string) int {
	n := 0
	for _, c := range h.rec.calls {
		if strings.HasPrefix(c, prefix) {
			n++
		}
	}
	return n
}

func job(id int64, target, data string) api.Job {
	return api.Job{ID: id, Connection: "tcp", Target: target, Format: "escpos", Payload: base64.StdEncoding.EncodeToString([]byte(data)), Copies: 1}
}

func withJobs(jobs ...api.Job) jobsResp {
	return jobsResp{res: api.JobsResult{Jobs: jobs, PollSeconds: 2}}
}

var errNet = errors.New("no se pudo conectar con el servidor: connection refused")

func TestJobIsPrintedAndReportedPrinted(t *testing.T) {
	h := newHarness()
	h.api.jobs = []jobsResp{withJobs(job(1, "10.0.0.5:9100", "HOLA"))}

	h.step()

	want := []string{"jobs", `print tcp 10.0.0.5:9100 "HOLA" 1`, "report 1 true "}
	if got := h.calls(); !reflect.DeepEqual(got, want) {
		t.Fatalf("calls = %q, want %q", got, want)
	}
}

func TestPrintErrorIsReportedFailedWithMessage(t *testing.T) {
	h := newHarness()
	h.pr.errs["10.0.0.5:9100"] = errors.New("sin papel")
	h.api.jobs = []jobsResp{withJobs(job(1, "10.0.0.5:9100", "HOLA"))}

	h.step()

	if h.count("report 1 false sin papel") != 1 {
		t.Fatalf("calls = %q", h.calls())
	}
}

func TestInvalidPayloadIsReportedFailed(t *testing.T) {
	h := newHarness()
	bad := job(1, "10.0.0.5:9100", "")
	bad.Payload = "%%%"
	h.api.jobs = []jobsResp{withJobs(bad)}

	h.step()

	want := []string{"jobs", "report 1 false datos del trabajo inválidos"}
	if got := h.calls(); !reflect.DeepEqual(got, want) {
		t.Fatalf("calls = %q, want %q", got, want)
	}
}

func TestFailedTargetIsNotRetriedInSameBatch(t *testing.T) {
	h := newHarness()
	h.pr.errs["A:9100"] = errors.New("apagada")
	h.api.jobs = []jobsResp{withJobs(job(1, "A:9100", "uno"), job(2, "A:9100", "dos"), job(3, "B:9100", "tres"))}

	h.step()

	want := []string{
		"jobs",
		`print tcp A:9100 "uno" 1`,
		`print tcp B:9100 "tres" 1`,
		"report 1 false apagada",
		"report 2 false apagada",
		"report 3 true ",
	}
	if got := h.calls(); !reflect.DeepEqual(got, want) {
		t.Fatalf("calls = %q, want %q", got, want)
	}
}

func TestUnreportedResultIsResentBeforeNextPoll(t *testing.T) {
	h := newHarness()
	h.api.jobs = []jobsResp{withJobs(job(1, "10.0.0.5:9100", "HOLA"))}
	h.api.reportErrs = []error{errNet}

	h.step()
	before := len(h.calls())
	h.step()

	got := h.calls()[before:]
	if len(got) < 2 || got[0] != "report 1 true " || got[1] != "jobs" {
		t.Fatalf("segunda vuelta = %q, want reporte del 1 antes del poll", got)
	}
}

func TestRedeliveredJobIsNotReprinted(t *testing.T) {
	h := newHarness()
	h.api.jobs = []jobsResp{withJobs(job(5, "10.0.0.5:9100", "HOLA")), withJobs(job(5, "10.0.0.5:9100", "HOLA"))}
	h.api.reportErrs = []error{errNet}

	h.step()
	h.step()

	if n := h.count("print "); n != 1 {
		t.Fatalf("impreso %d veces: %q", n, h.calls())
	}
	calls := h.calls()
	if calls[len(calls)-1] != "report 5 true " {
		t.Fatalf("calls = %q, want que termine reportando el 5 de nuevo", calls)
	}
}

func TestUnauthorizedWaitsSixtySecondsAndLogsOnce(t *testing.T) {
	h := newHarness()
	h.api.jobs = []jobsResp{{err: api.ErrUnauthorized}, {err: api.ErrUnauthorized}}

	for i := 0; i < 2; i++ {
		if wait := h.step(); wait != 60*time.Second {
			t.Fatalf("vuelta %d: espera %s, want 60s", i+1, wait)
		}
	}
	if n := strings.Count(h.logs.String(), api.ErrUnauthorized.Error()); n != 1 {
		t.Fatalf("el mensaje aparece %d veces en el log:\n%s", n, h.logs.String())
	}
}

func TestNetworkErrorBacksOffUpTo30s(t *testing.T) {
	h := newHarness()
	for i := 0; i < 5; i++ {
		h.api.jobs = append(h.api.jobs, jobsResp{err: errNet})
	}
	h.api.jobs = append(h.api.jobs, jobsResp{res: api.JobsResult{PollSeconds: 2}})

	var got []time.Duration
	for i := 0; i < 6; i++ {
		got = append(got, h.step())
	}

	want := []time.Duration{4 * time.Second, 8 * time.Second, 16 * time.Second, 30 * time.Second, 30 * time.Second, 2 * time.Second}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("esperas = %v, want %v", got, want)
	}
	if n := strings.Count(h.logs.String(), errNet.Error()); n != 1 {
		t.Fatalf("el error de red aparece %d veces en el log:\n%s", n, h.logs.String())
	}
}

func TestTooManyRequestsHonoursRetryAfter(t *testing.T) {
	h := newHarness()
	h.api.jobs = []jobsResp{{err: &api.ServerError{Status: 429, Message: "Too Many Attempts.", RetryAfter: 20 * time.Second}}}

	if wait := h.step(); wait != 20*time.Second {
		t.Fatalf("espera %s, want 20s", wait)
	}
}

func TestPrintersReportedAtStartAndEveryTenMinutes(t *testing.T) {
	h := newHarness()
	h.pr.list = []printer.Info{{Name: "EPSON TM-T20 (Caja)", Driver: "EPSON", Port: "USB001", Default: true}}

	h.step()
	h.now = h.now.Add(5 * time.Minute)
	h.step()
	if n := h.count("printers"); n != 1 {
		t.Fatalf("a los 5 min: %d reportes, want 1", n)
	}
	h.now = h.now.Add(5 * time.Minute)
	h.step()
	if n := h.count("printers"); n != 2 {
		t.Fatalf("a los 10 min: %d reportes, want 2", n)
	}

	want := []api.Printer{{Name: "EPSON TM-T20 (Caja)", Driver: "EPSON", Port: "USB001", Default: true}}
	if !reflect.DeepEqual(h.api.reported[0], want) {
		t.Fatalf("reportado %+v, want %+v", h.api.reported[0], want)
	}
}

func TestPollSecondsFromServerIsClamped(t *testing.T) {
	cases := map[int]time.Duration{0: 2 * time.Second, 5: 5 * time.Second, 120: 60 * time.Second}
	for poll, want := range cases {
		h := newHarness()
		h.api.jobs = []jobsResp{{res: api.JobsResult{PollSeconds: poll}}}
		if got := h.step(); got != want {
			t.Errorf("poll_seconds %d: espera %s, want %s", poll, got, want)
		}
	}
}

func TestJobsReceivedPollsAgainImmediately(t *testing.T) {
	h := newHarness()
	h.api.jobs = []jobsResp{withJobs(job(1, "10.0.0.5:9100", "HOLA"))}

	if wait := h.step(); wait != 0 {
		t.Fatalf("espera %s, want 0", wait)
	}
}

func TestUpdateAppliedAfterBatchExitsWith3(t *testing.T) {
	h := newHarness()
	res := withJobs(job(1, "10.0.0.5:9100", "HOLA"))
	res.res.Update = &api.UpdateInfo{Version: "1.0.1", SHA256: "ab", Sig: "c2ln"}
	h.api.jobs = []jobsResp{res}

	h.step()

	want := []string{"jobs", `print tcp 10.0.0.5:9100 "HOLA" 1`, "report 1 true ", "apply 1.0.1"}
	if got := h.calls(); !reflect.DeepEqual(got, want) {
		t.Fatalf("calls = %q, want %q", got, want)
	}
	if !reflect.DeepEqual(h.exit, []int{3}) {
		t.Fatalf("exit = %v, want [3]", h.exit)
	}
}

func TestFailedUpdateIsNotRetriedForAnHour(t *testing.T) {
	h := newHarness()
	h.up.err = errors.New("firma inválida")
	for i := 0; i < 3; i++ {
		h.api.jobs = append(h.api.jobs, jobsResp{res: api.JobsResult{PollSeconds: 2, Update: &api.UpdateInfo{Version: "1.0.1"}}})
	}

	h.step()
	h.now = h.now.Add(10 * time.Minute)
	h.step()
	if n := h.count("apply"); n != 1 {
		t.Fatalf("a los 10 min: %d intentos, want 1", n)
	}
	h.now = h.now.Add(51 * time.Minute)
	h.step()
	if n := h.count("apply"); n != 2 {
		t.Fatalf("a los 61 min: %d intentos, want 2", n)
	}
	if len(h.exit) != 0 {
		t.Fatalf("exit = %v, want ninguno", h.exit)
	}
}

func TestDevBuildAndNilUpdaterIgnoreUpdates(t *testing.T) {
	update := jobsResp{res: api.JobsResult{PollSeconds: 2, Update: &api.UpdateInfo{Version: "1.0.1"}}}

	h := newHarness()
	h.a.Version = "dev"
	h.api.jobs = []jobsResp{update}
	h.step()
	if h.count("apply") != 0 || len(h.exit) != 0 {
		t.Fatalf("una versión dev se actualizó: %q exit=%v", h.calls(), h.exit)
	}

	h = newHarness()
	h.a.Updater = nil
	h.api.jobs = []jobsResp{update}
	h.step()
	if len(h.exit) != 0 {
		t.Fatalf("exit = %v sin actualizador", h.exit)
	}
}

func TestRunStopsWhenContextIsCancelled(t *testing.T) {
	h := newHarness()
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)

	go func() { done <- h.a.Run(ctx) }()
	cancel()

	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("Run = %v, want nil", err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("Run no terminó al cancelar el contexto")
	}
}

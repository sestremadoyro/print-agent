package update

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"print-agent/internal/api"
)

type fakeDownloader struct {
	data  []byte
	err   error
	calls int
}

func (f *fakeDownloader) DownloadBinary(_ context.Context, w io.Writer) error {
	f.calls++
	if f.err != nil {
		return f.err
	}
	_, err := w.Write(f.data)
	return err
}

func keys(t *testing.T) (ed25519.PublicKey, ed25519.PrivateKey) {
	t.Helper()
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	return pub, priv
}

func signed(data []byte, priv ed25519.PrivateKey) api.UpdateInfo {
	sum := sha256.Sum256(data)
	return api.UpdateInfo{
		Version: "1.0.1",
		SHA256:  strings.ToUpper(hex.EncodeToString(sum[:])),
		Sig:     base64.StdEncoding.EncodeToString(ed25519.Sign(priv, sum[:])),
	}
}

func setup(t *testing.T, d *fakeDownloader, pub ed25519.PublicKey) (*Updater, string) {
	t.Helper()
	exe := filepath.Join(t.TempDir(), "print-agent.exe")
	if err := os.WriteFile(exe, []byte("OLD"), 0o755); err != nil {
		t.Fatal(err)
	}
	return &Updater{Downloader: d, ExePath: exe, PublicKey: pub}, exe
}

func content(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("leer %s: %v", path, err)
	}
	return string(data)
}

func assertMissing(t *testing.T, paths ...string) {
	t.Helper()
	for _, p := range paths {
		if _, err := os.Stat(p); !os.IsNotExist(err) {
			t.Errorf("%s existe y no debería", filepath.Base(p))
		}
	}
}

func assertUntouched(t *testing.T, exe string) {
	t.Helper()
	if got := content(t, exe); got != "OLD" {
		t.Fatalf("exe = %q, want OLD", got)
	}
	assertMissing(t, exe+".old", exe+".new")
}

func TestApplyReplacesExeAndKeepsOld(t *testing.T) {
	pub, priv := keys(t)
	d := &fakeDownloader{data: []byte("MZNEW")}
	u, exe := setup(t, d, pub)

	if err := u.Apply(context.Background(), signed(d.data, priv)); err != nil {
		t.Fatalf("Apply: %v", err)
	}
	if content(t, exe) != "MZNEW" || content(t, exe+".old") != "OLD" {
		t.Fatalf("exe = %q, old = %q", content(t, exe), content(t, exe+".old"))
	}
	assertMissing(t, exe+".new")
}

func TestApplyRejectsShaMismatch(t *testing.T) {
	pub, priv := keys(t)
	d := &fakeDownloader{data: []byte("MZNEW")}
	u, exe := setup(t, d, pub)
	info := signed([]byte("MZOTRO"), priv)

	err := u.Apply(context.Background(), info)
	if err == nil || !strings.Contains(err.Error(), "sha256") {
		t.Fatalf("err = %v, want error de sha256", err)
	}
	assertUntouched(t, exe)
}

func TestApplyRejectsBadSignature(t *testing.T) {
	pub, _ := keys(t)
	_, other := keys(t)
	d := &fakeDownloader{data: []byte("MZNEW")}
	u, exe := setup(t, d, pub)

	err := u.Apply(context.Background(), signed(d.data, other))
	if err == nil || !strings.Contains(err.Error(), "firma") {
		t.Fatalf("err = %v, want error de firma", err)
	}
	assertUntouched(t, exe)
}

func TestApplyRejectsMissingSignature(t *testing.T) {
	pub, priv := keys(t)
	d := &fakeDownloader{data: []byte("MZNEW")}
	u, exe := setup(t, d, pub)
	info := signed(d.data, priv)
	info.Sig = ""

	if err := u.Apply(context.Background(), info); err == nil {
		t.Fatal("Apply aceptó una actualización sin firma")
	}
	if d.calls != 0 {
		t.Fatalf("se descargó %d veces", d.calls)
	}
	assertUntouched(t, exe)
}

func TestApplyRejectsNonExecutable(t *testing.T) {
	pub, priv := keys(t)
	d := &fakeDownloader{data: []byte(`{"x":1}`)}
	u, exe := setup(t, d, pub)

	if err := u.Apply(context.Background(), signed(d.data, priv)); err == nil {
		t.Fatal("Apply aceptó un archivo que no es ejecutable")
	}
	assertUntouched(t, exe)
}

func TestApplyDownloadErrorKeepsExe(t *testing.T) {
	pub, priv := keys(t)
	d := &fakeDownloader{err: &api.ServerError{Status: 200, Message: "No hay una versión publicada del agente"}}
	u, exe := setup(t, d, pub)

	err := u.Apply(context.Background(), signed([]byte("MZNEW"), priv))
	if err == nil || !strings.Contains(err.Error(), "No hay una versión publicada del agente") {
		t.Fatalf("err = %v", err)
	}
	assertUntouched(t, exe)
}

func TestCleanupRemovesLeftovers(t *testing.T) {
	exe := filepath.Join(t.TempDir(), "print-agent.exe")
	for _, p := range []string{exe, exe + ".old", exe + ".new"} {
		if err := os.WriteFile(p, []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	Cleanup(exe)

	assertMissing(t, exe+".old", exe+".new")
	if content(t, exe) != "x" {
		t.Fatal("Cleanup borró el exe")
	}
}

func TestNewWithoutPublicKeyFails(t *testing.T) {
	for _, key := range []string{"", "no-es-una-clave"} {
		_, err := NewWithKey(&fakeDownloader{}, "x.exe", key)
		if err == nil || !strings.Contains(err.Error(), "sin clave pública") {
			t.Errorf("clave %q: err = %v", key, err)
		}
	}
}

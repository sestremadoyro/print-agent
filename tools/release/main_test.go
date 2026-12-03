package main

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"print-agent/internal/update"
)

// Reglas que aplica PrintAgentRelease en el backend.
var (
	backendVersion = regexp.MustCompile(`^\d+\.\d+\.\d+$`)
	backendFile    = regexp.MustCompile(`^[A-Za-z0-9._-]+\.exe$`)
	backendSha     = regexp.MustCompile(`^[0-9a-fA-F]{64}$`)
	backendSig     = regexp.MustCompile(`^[A-Za-z0-9+/]{86}==$`)
)

func distWith(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	for name, content := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func newKey(t *testing.T) (ed25519.PublicKey, ed25519.PrivateKey) {
	t.Helper()
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	return pub, priv
}

func TestBuildManifestMatchesBackendRules(t *testing.T) {
	pub, priv := newKey(t)
	contents := map[string]string{"print-agent-windows-amd64.exe": "MZa", "print-agent-windows-386.exe": "MZb"}
	dir := distWith(t, contents)

	data, err := buildManifest("1.2.3", dir, priv)
	if err != nil {
		t.Fatalf("buildManifest: %v", err)
	}

	var m struct {
		Version string `json:"version"`
		Assets  map[string]struct {
			File   string `json:"file"`
			SHA256 string `json:"sha256"`
			Sig    string `json:"sig"`
		} `json:"assets"`
	}
	if err := json.Unmarshal(data, &m); err != nil {
		t.Fatalf("latest.json no es JSON: %v", err)
	}
	if !backendVersion.MatchString(m.Version) || len(m.Assets) != 2 {
		t.Fatalf("manifiesto = %s", data)
	}
	for _, platform := range []string{"windows-amd64", "windows-386"} {
		a, ok := m.Assets[platform]
		if !ok {
			t.Fatalf("falta %s en %s", platform, data)
		}
		if a.File != "print-agent-"+platform+".exe" || !backendFile.MatchString(a.File) || !backendSha.MatchString(a.SHA256) || !backendSig.MatchString(a.Sig) {
			t.Errorf("%s: %+v no cumple las reglas del backend", platform, a)
		}
		if err := update.Verify([]byte(contents[a.File]), a.SHA256, a.Sig, pub); err != nil {
			t.Errorf("%s: Verify = %v", platform, err)
		}
	}
}

func TestBuildManifestRejectsBadVersion(t *testing.T) {
	_, priv := newKey(t)
	dir := distWith(t, map[string]string{"print-agent-windows-amd64.exe": "MZa", "print-agent-windows-386.exe": "MZb"})

	if _, err := buildManifest("v1.0", dir, priv); err == nil {
		t.Fatal("aceptó la versión v1.0")
	}
}

func TestBuildManifestFailsIfAssetMissing(t *testing.T) {
	_, priv := newKey(t)
	dir := distWith(t, map[string]string{"print-agent-windows-amd64.exe": "MZa"})

	_, err := buildManifest("1.2.3", dir, priv)
	if err == nil || !strings.Contains(err.Error(), "print-agent-windows-386.exe") {
		t.Fatalf("err = %v, want error que nombre el de 386", err)
	}
}

func TestCheckKeyMatchesCompiledPublicKey(t *testing.T) {
	pub, priv := newKey(t)
	_, other := newKey(t)
	pubB64 := base64.StdEncoding.EncodeToString(pub)

	if err := checkKeyMatches(priv, pubB64); err != nil {
		t.Fatalf("la clave correcta fue rechazada: %v", err)
	}
	if err := checkKeyMatches(other, pubB64); err == nil || !strings.Contains(err.Error(), "pubkey.go") {
		t.Fatalf("err = %v, want rechazo que nombre pubkey.go", err)
	}
}

func TestGenerateKeyRefusesToOverwrite(t *testing.T) {
	out := filepath.Join(t.TempDir(), "keys", "signing.key")

	pubB64, err := generateKey(out)
	if err != nil {
		t.Fatalf("generateKey: %v", err)
	}
	first, _ := os.ReadFile(out)

	if _, err := generateKey(out); err == nil {
		t.Fatal("sobrescribió la clave")
	}
	if second, _ := os.ReadFile(out); string(second) != string(first) {
		t.Fatal("el archivo cambió")
	}

	priv, err := parseKey(string(first))
	if err != nil {
		t.Fatalf("parseKey: %v", err)
	}
	if got := base64.StdEncoding.EncodeToString(priv.Public().(ed25519.PublicKey)); got != pubB64 {
		t.Fatalf("la clave pública impresa %q no corresponde a la privada (%q)", pubB64, got)
	}
}

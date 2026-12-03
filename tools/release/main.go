// Command release genera la clave de firma y el latest.json de una versión del agente.
//
//	go run ./tools/release keygen -out <ruta>          clave privada a <ruta>; imprime solo la pública
//	go run ./tools/release manifest -version X.Y.Z -dir dist   usa PRINT_AGENT_SIGNING_KEY
package main

import (
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"print-agent/internal/update"
)

var (
	versionRule = regexp.MustCompile(`^\d+\.\d+\.\d+$`)
	platforms   = []string{"windows-amd64", "windows-386"}
)

type asset struct {
	File   string `json:"file"`
	SHA256 string `json:"sha256"`
	Sig    string `json:"sig"`
}

type manifest struct {
	Version string           `json:"version"`
	Assets  map[string]asset `json:"assets"`
}

func main() {
	if len(os.Args) < 2 {
		fail(errors.New("uso: release keygen -out RUTA | release manifest -version X.Y.Z -dir DIR"))
	}

	fs := flag.NewFlagSet(os.Args[1], flag.ExitOnError)
	switch os.Args[1] {
	case "keygen":
		out := fs.String("out", "", "archivo de la clave privada (fuera del repo)")
		fs.Parse(os.Args[2:])
		if *out == "" {
			fail(errors.New("falta -out"))
		}
		pub, err := generateKey(*out)
		if err != nil {
			fail(err)
		}
		fmt.Println(pub)

	case "manifest":
		version := fs.String("version", "", "versión X.Y.Z")
		dir := fs.String("dir", "dist", "carpeta con los .exe")
		fs.Parse(os.Args[2:])
		priv, err := parseKey(os.Getenv("PRINT_AGENT_SIGNING_KEY"))
		if err != nil {
			fail(fmt.Errorf("PRINT_AGENT_SIGNING_KEY: %w", err))
		}
		if err := checkKeyMatches(priv, update.PublicKeyBase64); err != nil {
			fail(err)
		}
		data, err := buildManifest(*version, *dir, priv)
		if err != nil {
			fail(err)
		}
		if err := os.WriteFile(filepath.Join(*dir, "latest.json"), data, 0o644); err != nil {
			fail(err)
		}
		fmt.Printf("%s escrito\n", filepath.Join(*dir, "latest.json"))

	default:
		fail(fmt.Errorf("comando desconocido %q", os.Args[1]))
	}
}

func fail(err error) {
	fmt.Fprintln(os.Stderr, err)
	os.Exit(1)
}

// generateKey crea una clave ed25519, escribe la semilla privada en base64 en out (0600, sin
// sobrescribir) y devuelve la clave pública en base64.
func generateKey(out string) (string, error) {
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(filepath.Dir(out), 0o700); err != nil {
		return "", err
	}

	f, err := os.OpenFile(out, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return "", fmt.Errorf("no se escribe la clave (¿ya existe %s?): %w", out, err)
	}
	if _, err := f.WriteString(base64.StdEncoding.EncodeToString(priv.Seed()) + "\n"); err != nil {
		f.Close()
		return "", err
	}
	if err := f.Close(); err != nil {
		return "", err
	}

	return base64.StdEncoding.EncodeToString(pub), nil
}

// checkKeyMatches evita publicar una versión que los agentes rechazarían: la clave privada debe
// corresponder a la pública compilada en el agente.
func checkKeyMatches(priv ed25519.PrivateKey, publicKeyBase64 string) error {
	if base64.StdEncoding.EncodeToString(priv.Public().(ed25519.PublicKey)) != strings.TrimSpace(publicKeyBase64) {
		return errors.New("la clave de PRINT_AGENT_SIGNING_KEY no corresponde a la de internal/update/pubkey.go")
	}

	return nil
}

// parseKey acepta la semilla (32 bytes) o la clave privada completa (64 bytes) en base64.
func parseKey(b64 string) (ed25519.PrivateKey, error) {
	raw, err := base64.StdEncoding.DecodeString(strings.TrimSpace(b64))
	if err != nil {
		return nil, errors.New("no es base64")
	}

	switch len(raw) {
	case ed25519.SeedSize:
		return ed25519.NewKeyFromSeed(raw), nil
	case ed25519.PrivateKeySize:
		return ed25519.PrivateKey(raw), nil
	default:
		return nil, fmt.Errorf("largo inválido (%d bytes)", len(raw))
	}
}

// buildManifest firma los .exe de dir y arma latest.json con las mismas reglas que valida el
// backend (PrintAgentRelease).
func buildManifest(version, dir string, priv ed25519.PrivateKey) ([]byte, error) {
	if !versionRule.MatchString(version) {
		return nil, fmt.Errorf("versión inválida %q: use X.Y.Z", version)
	}

	m := manifest{Version: version, Assets: map[string]asset{}}
	for _, platform := range platforms {
		file := "print-agent-" + platform + ".exe"
		data, err := os.ReadFile(filepath.Join(dir, file))
		if err != nil {
			return nil, fmt.Errorf("falta %s: %w", file, err)
		}

		sum := sha256.Sum256(data)
		m.Assets[platform] = asset{
			File:   file,
			SHA256: hex.EncodeToString(sum[:]),
			Sig:    base64.StdEncoding.EncodeToString(ed25519.Sign(priv, sum[:])),
		}
	}

	return json.MarshalIndent(m, "", "  ")
}

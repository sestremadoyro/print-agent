// Package update reemplaza el ejecutable del agente por una versión nueva descargada del
// backend, solo si su sha256 coincide y está firmada con la clave del proyecto (ed25519).
package update

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"print-agent/internal/api"
)

// Downloader descarga el binario de esta plataforma (api.Client.DownloadBinary).
type Downloader interface {
	DownloadBinary(ctx context.Context, w io.Writer) error
}

// Updater aplica actualizaciones sobre ExePath.
type Updater struct {
	Downloader Downloader
	ExePath    string
	PublicKey  ed25519.PublicKey
}

var errNoKey = errors.New("actualizaciones desactivadas: sin clave pública")

// New usa la clave pública compilada en el binario (PublicKeyBase64).
func New(d Downloader, exePath string) (*Updater, error) {
	return NewWithKey(d, exePath, PublicKeyBase64)
}

// NewWithKey arma el actualizador con una clave pública en base64.
func NewWithKey(d Downloader, exePath, publicKeyBase64 string) (*Updater, error) {
	key, err := base64.StdEncoding.DecodeString(strings.TrimSpace(publicKeyBase64))
	if err != nil || len(key) != ed25519.PublicKeySize {
		return nil, errNoKey
	}

	return &Updater{Downloader: d, ExePath: exePath, PublicKey: ed25519.PublicKey(key)}, nil
}

// Apply descarga la versión nueva a <exe>.new, la verifica y la pone en lugar del exe actual,
// que queda como <exe>.old. La URL de descarga sale del servidor configurado; info.URL se ignora.
func (u *Updater) Apply(ctx context.Context, info api.UpdateInfo) error {
	if strings.TrimSpace(info.Sig) == "" {
		return fmt.Errorf("la versión %s no está firmada: no se instala", info.Version)
	}

	newPath, oldPath := u.ExePath+".new", u.ExePath+".old"
	if err := u.download(ctx, newPath); err != nil {
		_ = os.Remove(newPath)
		return fmt.Errorf("no se pudo descargar la versión %s: %w", info.Version, err)
	}

	data, err := os.ReadFile(newPath)
	if err == nil {
		err = Verify(data, info.SHA256, info.Sig, u.PublicKey)
	}
	if err != nil {
		_ = os.Remove(newPath)
		return fmt.Errorf("la versión %s no se instala: %w", info.Version, err)
	}

	_ = os.Remove(oldPath)
	if err := os.Rename(u.ExePath, oldPath); err != nil {
		_ = os.Remove(newPath)
		return fmt.Errorf("no se pudo apartar el ejecutable actual: %w", err)
	}
	if err := os.Rename(newPath, u.ExePath); err != nil {
		_ = os.Rename(oldPath, u.ExePath)
		_ = os.Remove(newPath)
		return fmt.Errorf("no se pudo instalar el ejecutable nuevo: %w", err)
	}

	return nil
}

func (u *Updater) download(ctx context.Context, path string) error {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o755)
	if err != nil {
		return err
	}
	if err := u.Downloader.DownloadBinary(ctx, f); err != nil {
		f.Close()
		return err
	}

	return f.Close()
}

// Verify comprueba el sha256 (sin distinguir mayúsculas), la firma ed25519 sobre los 32 bytes
// del digest y que el archivo sea un ejecutable de Windows (empieza con "MZ").
func Verify(data []byte, sha256hex, sigBase64 string, pub ed25519.PublicKey) error {
	sum := sha256.Sum256(data)
	if !strings.EqualFold(hex.EncodeToString(sum[:]), strings.TrimSpace(sha256hex)) {
		return errors.New("el sha256 del archivo descargado no coincide")
	}

	sig, err := base64.StdEncoding.DecodeString(strings.TrimSpace(sigBase64))
	if err != nil || len(pub) != ed25519.PublicKeySize || !ed25519.Verify(pub, sum[:], sig) {
		return errors.New("la firma de la actualización no es válida")
	}

	if !bytes.HasPrefix(data, []byte("MZ")) {
		return errors.New("el archivo descargado no es un ejecutable de Windows")
	}

	return nil
}

// Cleanup borra los restos de una actualización (<exe>.old y <exe>.new); ignora errores.
func Cleanup(exePath string) {
	_ = os.Remove(exePath + ".old")
	_ = os.Remove(exePath + ".new")
}

// Package installer instala el agente como servicio a partir del instalador descargado del ERP.
package installer

import (
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"
)

const (
	trailerMagic = "PAGTRL01"
	maxTrailer   = 4096
)

// Trailer son los datos que el backend agrega al final del .exe que descarga el administrador.
type Trailer struct {
	ServerURL   string `json:"server_url"`
	PairingCode string `json:"pairing_code"`
}

var errBadTrailer = errors.New("trailer inválido: vuelva a descargar el instalador desde el ERP")

// ReadTrailer lee el trailer del exe (nil si no tiene) y devuelve el tamaño del exe sin trailer.
// Formato: <exe> + json + uint32 little-endian con el largo del json + "PAGTRL01".
func ReadTrailer(exePath string) (*Trailer, int64, error) {
	f, err := os.Open(exePath)
	if err != nil {
		return nil, 0, err
	}
	defer f.Close()

	info, err := f.Stat()
	if err != nil {
		return nil, 0, err
	}
	size := info.Size()
	footer := int64(4 + len(trailerMagic))
	if size < footer {
		return nil, size, nil
	}

	tail := make([]byte, footer)
	if _, err := f.ReadAt(tail, size-footer); err != nil {
		return nil, 0, err
	}
	if string(tail[4:]) != trailerMagic {
		return nil, size, nil
	}

	length := int64(binary.LittleEndian.Uint32(tail[:4]))
	if length == 0 || length > maxTrailer || length > size-footer {
		return nil, 0, errBadTrailer
	}

	data := make([]byte, length)
	if _, err := f.ReadAt(data, size-footer-length); err != nil {
		return nil, 0, err
	}

	var t Trailer
	if err := json.Unmarshal(data, &t); err != nil {
		return nil, 0, errBadTrailer
	}

	return &t, size - footer - length, nil
}

// CopyExecutable copia los primeros size bytes de src (el exe sin trailer) a dst, vía dst+".tmp".
func CopyExecutable(src string, size int64, dst string) error {
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}

	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()

	tmp := dst + ".tmp"
	out, err := os.OpenFile(tmp, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o755)
	if err != nil {
		return err
	}
	if _, err := io.CopyN(out, in, size); err != nil {
		out.Close()
		os.Remove(tmp)
		return fmt.Errorf("no se pudo copiar el programa: %w", err)
	}
	if err := out.Close(); err != nil {
		os.Remove(tmp)
		return err
	}
	if err := renameRetrying(tmp, dst); err != nil {
		os.Remove(tmp)
		return fmt.Errorf("no se pudo copiar el programa a %s: %w", dst, err)
	}

	return nil
}

// Reintentos del reemplazo: un servicio recién detenido puede tardar un momento en soltar su exe.
var (
	renameAttempts = 20
	renameDelay    = 250 * time.Millisecond
)

func renameRetrying(from, to string) error {
	var err error
	for i := 0; i < renameAttempts; i++ {
		if err = os.Rename(from, to); err == nil {
			return nil
		}
		time.Sleep(renameDelay)
	}

	return err
}

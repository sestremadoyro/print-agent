// Package logging escribe el log del agente en un archivo rotativo.
package logging

import (
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"

	"gopkg.in/natefinch/lumberjack.v2"
)

// New abre <dir>/print-agent.log (5 MB por archivo, 5 respaldos, 30 días). Con console también
// escribe en la consola.
func New(dir string, console bool) (*log.Logger, io.Closer, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, nil, fmt.Errorf("no se pudo crear la carpeta de logs %s: %w", dir, err)
	}

	file := &lumberjack.Logger{
		Filename:   filepath.Join(dir, "print-agent.log"),
		MaxSize:    5,
		MaxBackups: 5,
		MaxAge:     30,
	}

	var w io.Writer = file
	if console {
		w = io.MultiWriter(file, os.Stdout)
	}

	return log.New(w, "", log.LstdFlags), file, nil
}

package printer

import (
	"errors"
	"fmt"
	"net"
	"strings"
	"time"
)

// Tiempos de la impresión por red (variables para las pruebas).
var (
	DialTimeout  = 5 * time.Second
	WriteTimeout = 15 * time.Second
)

const defaultPort = "9100"

// TCPAddress agrega el puerto 9100 cuando el destino no trae uno.
func TCPAddress(target string) (string, error) {
	target = strings.TrimSpace(target)
	if target == "" {
		return "", errors.New("la impresora de red no tiene dirección")
	}

	if host, port, err := net.SplitHostPort(target); err == nil && host != "" && port != "" {
		return net.JoinHostPort(host, port), nil
	}

	host := strings.TrimSuffix(strings.TrimPrefix(target, "["), "]")

	return net.JoinHostPort(host, defaultPort), nil
}

func printTCP(target string, data []byte, copies int) error {
	addr, err := TCPAddress(target)
	if err != nil {
		return err
	}

	conn, err := net.DialTimeout("tcp", addr, DialTimeout)
	if err != nil {
		return fmt.Errorf("no se pudo imprimir en %s: %w", addr, err)
	}
	defer conn.Close()

	if err := conn.SetWriteDeadline(time.Now().Add(WriteTimeout)); err != nil {
		return fmt.Errorf("no se pudo imprimir en %s: %w", addr, err)
	}
	for i := 0; i < copies; i++ {
		if _, err := conn.Write(data); err != nil {
			return fmt.Errorf("no se pudo imprimir en %s: %w", addr, err)
		}
	}

	if err := conn.Close(); err != nil {
		return fmt.Errorf("no se pudo imprimir en %s: %w", addr, err)
	}

	return nil
}

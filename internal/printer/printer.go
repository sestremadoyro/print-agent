// Package printer envía bytes en crudo a una impresora: por la cola de Windows (spooler) o por
// red (TCP, puerto 9100).
package printer

import (
	"fmt"
	"time"
)

// Info es una impresora instalada en esta PC.
type Info struct {
	Name    string
	Driver  string
	Port    string
	Default bool
}

// Print envía data copies veces (≤ 0 cuenta como 1). connection es "tcp" (target = host[:puerto])
// o "spooler" (target = nombre exacto de la impresora en Windows).
func Print(connection, target string, data []byte, copies int) error {
	if copies < 1 {
		copies = 1
	}

	switch connection {
	case "tcp":
		return printTCP(target, data, copies)
	case "spooler":
		return printSpooler(target, data, copies)
	default:
		return fmt.Errorf("conexión no soportada: %q", connection)
	}
}

// List devuelve las impresoras instaladas (locales y conexiones).
func List() ([]Info, error) { return listPrinters() }

// System implementa la impresión real; es lo que main le pasa al agente.
type System struct{}

func (System) Print(connection, target string, data []byte, copies int) error {
	return Print(connection, target, data, copies)
}

func (System) List() ([]Info, error) { return List() }

// TestTicket es el ticket ESC/POS de prueba del subcomando test.
func TestTicket(hostname string, now time.Time) []byte {
	ticket := "\x1b@" +
		"PRUEBA DEL AGENTE DE IMPRESION\n" +
		hostname + "\n" +
		now.Format("02/01/2006 15:04") + "\n" +
		"\n\n\n\n" +
		"\x1dVA\x03"

	return []byte(ticket)
}

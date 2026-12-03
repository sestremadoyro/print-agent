//go:build !windows

package printer

import (
	"bytes"
	"fmt"
	"os/exec"
	"strconv"
	"strings"
)

// printSpooler usa CUPS (lp -o raw). Solo compila en v1: no se prueba ni se ofrece.
func printSpooler(name string, data []byte, copies int) error {
	cmd := exec.Command("lp", "-d", name, "-o", "raw", "-n", strconv.Itoa(copies))
	cmd.Stdin = bytes.NewReader(data)
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("no se pudo imprimir en %q: %v: %s", name, err, strings.TrimSpace(string(out)))
	}

	return nil
}

func listPrinters() ([]Info, error) {
	out, err := exec.Command("lpstat", "-e").Output()
	if err != nil {
		return nil, fmt.Errorf("no se pudo listar las impresoras: %w", err)
	}

	list := []Info{}
	for _, line := range strings.Split(string(out), "\n") {
		if name := strings.TrimSpace(line); name != "" {
			list = append(list, Info{Name: name})
		}
	}

	return list, nil
}

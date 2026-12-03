package main

import (
	"bufio"
	"context"
	"fmt"
	"os"
	"strings"
	"time"

	"print-agent/internal/api"
	"print-agent/internal/config"
	"print-agent/internal/installer"
	"print-agent/internal/printer"
	"print-agent/internal/svc"
)

var stdin = bufio.NewReader(os.Stdin)

const localSystemNote = "Nota: el servicio no ve las impresoras agregadas solo para un usuario ni las compartidas " +
	"desde otra PC. Instale el agente en la PC que tiene la impresora, o instálela como local para todos."

// adminCommand corre setup, install, uninstall y status como administrador: si hace falta, se
// vuelve a lanzar con UAC y este proceso termina.
func adminCommand(name string, opts options) int {
	if !installer.IsElevated() {
		if err := installer.RelaunchElevated(os.Args[1:]); err != nil {
			fmt.Println("Se necesitan permisos de administrador:", err)
			waitEnter()
			return 1
		}
		return 0
	}

	var code int
	switch name {
	case "setup", "install":
		code = setupCmd(opts)
	case "uninstall":
		code = uninstallCmd()
	case "status":
		code = statusCmd()
	}
	waitEnter()

	return code
}

func setupCmd(opts options) int {
	exe, err := os.Executable()
	if err != nil {
		fmt.Println("Error:", err)
		return 1
	}
	tr, size, err := installer.ReadTrailer(exe)
	if err != nil {
		fmt.Println("Error:", err)
		return 1
	}

	server, code := opts.Server, opts.Code
	if tr != nil {
		if server == "" {
			server = tr.ServerURL
		}
		if code == "" {
			code = tr.PairingCode
		}
	}
	if server == "" {
		server = prompt("Dirección del servidor del ERP (ej. http://192.168.1.10:8000): ")
	}
	if code == "" {
		code = prompt("Código de vinculación: ")
	}

	fmt.Printf("Instalando el agente de impresión %s...\n", version)
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()

	res, err := installer.Install(ctx, installer.NewSteps(exe, size, version), server, code)
	if err != nil {
		fmt.Println("Error:", err)
		return 1
	}

	normalized, _ := config.NormalizeServerURL(server)
	fmt.Printf("Listo. Agente #%d vinculado a %s.\n", res.AgentID, normalized)
	printPrinters(res.Printers)
	fmt.Println(localSystemNote)
	for _, w := range res.Warnings {
		fmt.Println("Aviso:", w)
	}

	return 0
}

func uninstallCmd() int {
	exe, _ := os.Executable()

	warnings, err := installer.Uninstall(installer.NewSteps(exe, 0, version))
	if err != nil {
		fmt.Println("Error:", err)
		return 1
	}
	fmt.Println("Agente desinstalado.")
	for _, w := range warnings {
		fmt.Println("Aviso:", w)
	}

	return 0
}

func statusCmd() int {
	fmt.Println("Versión:      ", version)
	fmt.Println("Servicio:     ", svc.Status())
	fmt.Println("Configuración:", config.Path())
	fmt.Println("Logs:         ", config.LogDir())

	cfg, cfgErr := config.Load(config.Path())
	if cfgErr != nil {
		fmt.Println("Vinculación:  ", cfgErr)
	} else {
		fmt.Println("Servidor:     ", cfg.ServerURL)
		fmt.Printf("Agente:        #%d\n", cfg.AgentID)
	}

	list, err := printer.List()
	if err != nil {
		fmt.Println("Impresoras:   ", err)
	} else {
		printPrinters(list)
	}

	if cfgErr == nil {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		if err := api.New(cfg.ServerURL, cfg.Token, version).ReportPrinters(ctx, toAPI(list)); err != nil {
			fmt.Println("Conexión:     ", err)
			return 1
		}
		fmt.Println("Conexión:      OK")
	}

	return 0
}

func printPrinters(list []printer.Info) {
	fmt.Printf("Impresoras de esta PC (%d):\n", len(list))
	for _, p := range list {
		mark := ""
		if p.Default {
			mark = " (predeterminada)"
		}
		fmt.Printf("  - %s%s\n", p.Name, mark)
	}
}

func toAPI(list []printer.Info) []api.Printer {
	out := make([]api.Printer, 0, len(list))
	for _, p := range list {
		out = append(out, api.Printer{Name: p.Name, Driver: p.Driver, Port: p.Port, Default: p.Default})
	}

	return out
}

func prompt(label string) string {
	fmt.Print(label)
	line, _ := stdin.ReadString('\n')

	return strings.TrimSpace(line)
}

func waitEnter() {
	fmt.Print("Presione Enter para cerrar")
	_, _ = stdin.ReadString('\n')
}

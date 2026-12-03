// Command print-agent recibe trabajos de impresión del ERP y los envía a las impresoras de esta PC.
package main

import (
	"bufio"
	"flag"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"print-agent/internal/agent"
	"print-agent/internal/api"
	"print-agent/internal/config"
	"print-agent/internal/logging"
	"print-agent/internal/printer"
	"print-agent/internal/svc"
	"print-agent/internal/update"
)

// version se fija al compilar: -ldflags "-X main.version=X.Y.Z".
var version = "dev"

const usage = `uso: print-agent [comando]

  (sin comando)                   instala el agente con los datos del instalador descargado del ERP
  install -server URL -code COD   instala y vincula con esa dirección y ese código
  uninstall                       quita el servicio, la configuración y el programa
  status                          muestra el estado del agente y las impresoras
  test [impresora | IP:puerto]    imprime un ticket de prueba
  run [-config RUTA]              corre el agente (lo usa el servicio; en una consola, hasta Ctrl+C)
  version                         muestra la versión`

type options struct {
	Config string
	Server string
	Code   string
	Dest   string
}

func main() {
	name, opts, err := parseCommand(os.Args[1:])
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		fmt.Fprintln(os.Stderr, usage)
		os.Exit(2)
	}

	os.Exit(dispatch(name, opts))
}

func dispatch(name string, opts options) int {
	switch name {
	case "version":
		fmt.Println(version)
		return 0
	case "run":
		return runAgent(opts)
	case "test":
		return testPrint(opts, stdin, os.Stdout)
	default:
		return adminCommand(name, opts)
	}
}

// parseCommand interpreta los argumentos; sin argumentos es "setup" (doble clic al instalador).
func parseCommand(args []string) (string, options, error) {
	var opts options
	if len(args) == 0 {
		return "setup", opts, nil
	}

	name, rest := args[0], args[1:]
	if name == "test" {
		opts.Dest = strings.TrimSpace(strings.Join(rest, " "))
		return name, opts, nil
	}

	fs := flag.NewFlagSet(name, flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	switch name {
	case "setup", "uninstall", "status", "version":
	case "install":
		fs.StringVar(&opts.Server, "server", "", "")
		fs.StringVar(&opts.Code, "code", "", "")
	case "run":
		fs.StringVar(&opts.Config, "config", "", "")
	default:
		return "", opts, fmt.Errorf("comando desconocido %q", name)
	}

	if err := fs.Parse(rest); err != nil {
		return "", opts, fmt.Errorf("%s: %v", name, err)
	}
	if fs.NArg() > 0 {
		return "", opts, fmt.Errorf("%s: argumentos de más: %s", name, strings.Join(fs.Args(), " "))
	}

	return name, opts, nil
}

// testConnection: una IP o algo con ":" es una impresora de red; si no, el nombre en Windows.
func testConnection(dest string) string {
	if strings.Contains(dest, ":") {
		return "tcp"
	}
	if ip := net.ParseIP(dest); ip != nil && ip.To4() != nil {
		return "tcp"
	}

	return "spooler"
}

func runAgent(opts options) int {
	cfgPath, logDir := config.Path(), config.LogDir()
	if opts.Config != "" {
		cfgPath = opts.Config
		logDir = filepath.Join(filepath.Dir(opts.Config), "logs")
	}

	logger, closer, err := logging.New(logDir, svc.Interactive())
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	defer closer.Close()

	cfg, err := config.Load(cfgPath)
	if err != nil {
		logger.Printf("No se puede iniciar: %v", err)
		return 1
	}

	client := api.New(cfg.ServerURL, cfg.Token, version)
	a := &agent.Agent{
		API:     client,
		Printer: printer.System{},
		Version: version,
		Log:     logger,
		Exit: func(code int) {
			closer.Close()
			os.Exit(code)
		},
	}

	if exe, err := os.Executable(); err != nil {
		logger.Printf("Sin actualizaciones automáticas: %v", err)
	} else {
		update.Cleanup(exe)
		if u, err := update.New(client, exe); err != nil {
			logger.Print(err)
		} else {
			a.Updater = u
		}
	}

	logger.Printf("Agente de impresión %s iniciado: servidor %s, agente #%d", version, cfg.ServerURL, cfg.AgentID)
	if err := svc.Run(a.Run, logger); err != nil {
		logger.Printf("Error del servicio: %v", err)
		return 1
	}
	logger.Print("Agente detenido")

	return 0
}

func testPrint(opts options, in io.Reader, out io.Writer) int {
	dest := opts.Dest
	if dest == "" {
		list, err := printer.List()
		if err != nil {
			fmt.Fprintln(out, err)
		}
		for i, p := range list {
			mark := ""
			if p.Default {
				mark = " (predeterminada)"
			}
			fmt.Fprintf(out, "%d) %s%s\n", i+1, p.Name, mark)
		}
		fmt.Fprint(out, "Número de impresora o IP:puerto: ")

		line, _ := bufio.NewReader(in).ReadString('\n')
		line = strings.TrimSpace(line)
		if n, err := strconv.Atoi(line); err == nil && n >= 1 && n <= len(list) {
			dest = list[n-1].Name
		} else {
			dest = line
		}
	}
	if dest == "" {
		fmt.Fprintln(out, "No se indicó ninguna impresora")
		return 2
	}

	host, _ := os.Hostname()
	if err := printer.Print(testConnection(dest), dest, printer.TestTicket(host, time.Now()), 1); err != nil {
		fmt.Fprintln(out, "Error:", err)
		return 1
	}
	fmt.Fprintln(out, "Impreso")

	return 0
}

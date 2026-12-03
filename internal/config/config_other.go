//go:build !windows

package config

// Dir es la carpeta de configuración fuera de Windows (solo compila; no se ofrece en v1).
func Dir() string { return "/etc/print-agent" }

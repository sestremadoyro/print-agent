package config

import (
	"os"
	"path/filepath"
)

// Dir es %ProgramData%\PrintAgent (respaldo C:\ProgramData\PrintAgent).
func Dir() string {
	base := os.Getenv("ProgramData")
	if base == "" {
		base = `C:\ProgramData`
	}

	return filepath.Join(base, "PrintAgent")
}

package svc

import (
	"fmt"
	"os/exec"
	"strings"
)

// SetRecovery hace que Windows reinicie el servicio si se cae o sale con error (también tras
// una actualización, que sale con código 3).
func SetRecovery() error {
	commands := [][]string{
		{"failure", Name, "reset=", "86400", "actions=", "restart/5000/restart/5000/restart/5000"},
		{"failureflag", Name, "1"},
	}
	for _, args := range commands {
		if out, err := exec.Command("sc.exe", args...).CombinedOutput(); err != nil {
			return fmt.Errorf("sc %s: %v: %s", args[0], err, strings.TrimSpace(string(out)))
		}
	}

	return nil
}

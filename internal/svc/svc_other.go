//go:build !windows

package svc

// SetRecovery no hace nada fuera de Windows (allí lo resuelve el gestor de servicios).
func SetRecovery() error { return nil }

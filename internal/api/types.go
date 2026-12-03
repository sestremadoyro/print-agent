package api

import (
	"errors"
	"fmt"
	"time"
)

// ErrUnauthorized: el backend respondió 401 (token revocado o de otro servidor).
var ErrUnauthorized = errors.New("el servidor rechazó el token del agente (401): vuelva a vincularlo desde el ERP")

// ServerError es una respuesta del backend que no se pudo usar: código HTTP de error,
// success:false o una redirección.
type ServerError struct {
	Status     int
	Message    string
	RetryAfter time.Duration
}

func (e *ServerError) Error() string {
	if e.Status == 0 || e.Status == 200 {
		return e.Message
	}

	return fmt.Sprintf("%s (HTTP %d)", e.Message, e.Status)
}

// PairResult es la respuesta de POST pair.
type PairResult struct {
	Token       string `json:"token"`
	AgentID     int64  `json:"agent_id"`
	PollSeconds int    `json:"poll_seconds"`
}

// Job es un trabajo de impresión: bytes en base64 listos para la impresora.
type Job struct {
	ID         int64  `json:"id"`
	Connection string `json:"connection"`
	Target     string `json:"target"`
	Format     string `json:"format"`
	Payload    string `json:"payload"`
	Copies     int    `json:"copies"`
}

// UpdateInfo describe una versión nueva del agente.
type UpdateInfo struct {
	Version string `json:"version"`
	URL     string `json:"url"`
	SHA256  string `json:"sha256"`
	Sig     string `json:"sig"`
}

// JobsResult es la respuesta de GET jobs.
type JobsResult struct {
	Jobs        []Job       `json:"jobs"`
	PollSeconds int         `json:"poll_seconds"`
	Update      *UpdateInfo `json:"update"`
}

// Printer es una impresora instalada en esta PC, como se reporta al backend.
type Printer struct {
	Name    string `json:"name"`
	Driver  string `json:"driver"`
	Port    string `json:"port"`
	Default bool   `json:"default"`
}

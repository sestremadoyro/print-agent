package installer

import (
	"encoding/binary"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const trailerJSON = `{"server_url":"http://1.2.3.4:8000","pairing_code":"ABCD2345"}`

// withTrailer arma el archivo igual que PrintAgentRelease::installer del backend.
func withTrailer(binaryPart, json string, length uint32) []byte {
	out := []byte(binaryPart + json)
	out = binary.LittleEndian.AppendUint32(out, length)
	return append(out, "PAGTRL01"...)
}

func writeFile(t *testing.T, data []byte) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "print-agent.exe")
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestReadTrailerMatchesBackendFormat(t *testing.T) {
	path := writeFile(t, withTrailer("MZbinary", trailerJSON, uint32(len(trailerJSON))))

	tr, size, err := ReadTrailer(path)
	if err != nil {
		t.Fatalf("ReadTrailer: %v", err)
	}
	if tr == nil || *tr != (Trailer{ServerURL: "http://1.2.3.4:8000", PairingCode: "ABCD2345"}) {
		t.Fatalf("trailer = %+v", tr)
	}
	if size != 8 {
		t.Fatalf("size = %d, want 8", size)
	}
}

func TestReadTrailerWithoutMagicReturnsNil(t *testing.T) {
	path := writeFile(t, []byte("MZbinary sin trailer"))

	tr, size, err := ReadTrailer(path)
	if err != nil || tr != nil || size != int64(len("MZbinary sin trailer")) {
		t.Fatalf("ReadTrailer = %+v, %d, %v", tr, size, err)
	}
}

func TestReadTrailerRejectsOversizedLength(t *testing.T) {
	path := writeFile(t, withTrailer("MZbinary", trailerJSON, 1<<30))

	if _, _, err := ReadTrailer(path); err == nil || !strings.Contains(err.Error(), "trailer inválido") {
		t.Fatalf("err = %v, want trailer inválido", err)
	}
}

func TestCopyExecutableStripsTrailer(t *testing.T) {
	src := writeFile(t, withTrailer("MZbinary", trailerJSON, uint32(len(trailerJSON))))
	dst := filepath.Join(t.TempDir(), "Program Files", "PrintAgent", "print-agent.exe")

	if err := CopyExecutable(src, 8, dst); err != nil {
		t.Fatalf("CopyExecutable: %v", err)
	}
	data, err := os.ReadFile(dst)
	if err != nil || string(data) != "MZbinary" {
		t.Fatalf("dst = %q, %v", data, err)
	}
	if _, err := os.Stat(dst + ".tmp"); !os.IsNotExist(err) {
		t.Fatal("quedó el archivo temporal")
	}
}

func TestCopyExecutableWaitsForALockedDestination(t *testing.T) {
	src := writeFile(t, withTrailer("MZbinary", trailerJSON, uint32(len(trailerJSON))))
	dst := filepath.Join(t.TempDir(), "print-agent.exe")
	if err := os.WriteFile(dst, []byte("MZviejo"), 0o755); err != nil {
		t.Fatal(err)
	}

	// el servicio recién detenido todavía tiene abierto su exe: en Windows no se puede reemplazar
	locked, err := os.Open(dst)
	if err != nil {
		t.Fatal(err)
	}
	go func() {
		time.Sleep(700 * time.Millisecond)
		locked.Close()
	}()

	if err := CopyExecutable(src, 8, dst); err != nil {
		t.Fatalf("CopyExecutable: %v", err)
	}
	if data, _ := os.ReadFile(dst); string(data) != "MZbinary" {
		t.Fatalf("dst = %q", data)
	}
}

func TestReadTrailerFromEnvFile(t *testing.T) {
	path := os.Getenv("PRINT_AGENT_TRAILER_FILE")
	if path == "" {
		t.Skip("PRINT_AGENT_TRAILER_FILE vacío")
	}

	tr, size, err := ReadTrailer(path)
	if err != nil || tr == nil {
		t.Fatalf("ReadTrailer(%s) = %+v, %v", path, tr, err)
	}
	t.Logf("servidor=%s código=%s tamaño del exe=%d", tr.ServerURL, tr.PairingCode, size)
}

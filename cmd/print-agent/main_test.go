package main

import "testing"

func TestParseCommand(t *testing.T) {
	name, _, err := parseCommand(nil)
	if err != nil || name != "setup" {
		t.Fatalf("sin argumentos: %q, %v; want setup", name, err)
	}

	name, opts, err := parseCommand([]string{"run", "-config", "c.json"})
	if err != nil || name != "run" || opts.Config != "c.json" {
		t.Fatalf("run: %q %+v %v", name, opts, err)
	}

	name, opts, err = parseCommand([]string{"install", "-server", "http://x", "-code", "AB"})
	if err != nil || name != "install" || opts.Server != "http://x" || opts.Code != "AB" {
		t.Fatalf("install: %q %+v %v", name, opts, err)
	}

	name, opts, err = parseCommand([]string{"test", "EPSON", "TM-T20", "(Caja)"})
	if err != nil || name != "test" || opts.Dest != "EPSON TM-T20 (Caja)" {
		t.Fatalf("test: %q %+v %v", name, opts, err)
	}

	for _, args := range [][]string{{"version"}, {"status"}, {"uninstall"}, {"setup"}} {
		if name, _, err := parseCommand(args); err != nil || name != args[0] {
			t.Errorf("%v: %q, %v", args, name, err)
		}
	}

	if _, _, err := parseCommand([]string{"xyz"}); err == nil {
		t.Fatal("xyz: want error")
	}
}

func TestTestConnection(t *testing.T) {
	cases := map[string]string{
		"192.168.1.50":        "tcp",
		"192.168.1.50:9100":   "tcp",
		"cocina:9100":         "tcp",
		"EPSON TM-T20 (Caja)": "spooler",
	}
	for dest, want := range cases {
		if got := testConnection(dest); got != want {
			t.Errorf("testConnection(%q) = %q, want %q", dest, got, want)
		}
	}
}

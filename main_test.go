package main

import (
	"strings"
	"testing"
)

func TestSystemdUnit(t *testing.T) {
	u := systemdUnit("/opt/net watch/netwatch", []string{"-addr", ":8080", "-data", "/var/lib/netwatch"})
	want := `ExecStart="/opt/net watch/netwatch" "-addr" ":8080" "-data" "/var/lib/netwatch"`
	if !strings.Contains(u, want+"\n") || !strings.Contains(u, "WantedBy=multi-user.target") {
		t.Fatalf("unexpected unit:\n%s", u)
	}
}

func TestBrowseAddr(t *testing.T) {
	for in, want := range map[string]string{":8080": "localhost:8080", "127.0.0.1:8080": "127.0.0.1:8080"} {
		if got := browseAddr(in); got != want {
			t.Errorf("browseAddr(%q) = %q, want %q", in, got, want)
		}
	}
}

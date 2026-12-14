package web

import (
	"os"
	"testing"
)

func TestKnownHost(t *testing.T) {
	name, _ := os.Hostname()
	for host, want := range map[string]bool{
		"127.0.0.1:8080": true, "localhost:8080": true, "[::1]:8080": true, "50.50.229.132": true,
		name + ":8080": true, name + ".corp.local": true,
		"evil.example.com": false, "evil.example.com:8080": false, "": false,
	} {
		if got := knownHost(host); got != want {
			t.Errorf("knownHost(%q) = %v, want %v", host, got, want)
		}
	}
}

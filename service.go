package main

import (
	"fmt"
	"strconv"
	"strings"
)

const serviceName = "netwatch"

// systemdUnit is the unit file `netwatch -install` writes on Linux.
func systemdUnit(exe string, args []string) string {
	cmd := []string{strconv.Quote(exe)}
	for _, a := range args {
		cmd = append(cmd, strconv.Quote(a))
	}
	return fmt.Sprintf(`[Unit]
Description=NetWatch network and printer monitoring
After=network-online.target
Wants=network-online.target

[Service]
ExecStart=%s
Restart=always
RestartSec=5

[Install]
WantedBy=multi-user.target
`, strings.Join(cmd, " "))
}

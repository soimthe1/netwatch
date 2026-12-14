package engine

import (
	"fmt"
	"net"
	"strings"
	"time"

	"github.com/soimthe1/netwatch/internal/snmp"
)

// DiagStep is one line of a connection test.
type DiagStep struct {
	Step   string `json:"step"`
	OK     bool   `json:"ok"`
	Result string `json:"result"`
	Hint   string `json:"hint,omitempty"`
}

// Diagnose tests one IP step by step so users can see why a device is or
// isn't collected: ping, then every SNMP credential, then what was detected.
func (e *Engine) Diagnose(ip string) ([]DiagStep, error) {
	if net.ParseIP(ip).To4() == nil {
		return nil, fmt.Errorf("invalid IPv4 address %q", ip)
	}
	var steps []DiagStep

	ok, ms := Ping(ip, 2*time.Second)
	if ok {
		steps = append(steps, DiagStep{Step: "Ping", OK: true, Result: fmt.Sprintf("reply in %.1f ms", ms)})
	} else {
		steps = append(steps, DiagStep{Step: "Ping", Result: "no reply",
			Hint: "Host is off, the IP is wrong, or a firewall blocks ICMP. SNMP may still work, see below."})
	}

	creds := e.Credentials()
	if len(creds) == 0 {
		steps = append(steps, DiagStep{Step: "SNMP", Result: "no credentials configured",
			Hint: "Add one under Settings → SNMP credentials. Most printers answer v2c with community \"public\"."})
		return steps, nil
	}

	for _, c := range creds {
		label := fmt.Sprintf("SNMP v%s: %s", c.Version, c.Name)
		g, err := snmp.Dial(ip, c, 2*time.Second, 1)
		if err != nil {
			steps = append(steps, DiagStep{Step: label, Result: err.Error()})
			continue
		}
		sys, err := snmp.GetSystem(g)
		if err != nil {
			g.Conn.Close()
			steps = append(steps, DiagStep{Step: label, Result: shortErr(err), Hint: snmpHint(c, err)})
			continue
		}
		steps = append(steps, DiagStep{Step: label, OK: true, Result: fmt.Sprintf("answered: %s", firstLine(sys.Descr, 120))})

		typ := snmp.Classify(sys.Descr, sys.ObjectID, sys.Services, sys.PrinterDev != "")
		vendor := snmp.Vendor(sys.ObjectID)
		if vendor == "" {
			vendor = "unknown vendor"
		}
		steps = append(steps, DiagStep{Step: "Identified", OK: true, Result: fmt.Sprintf("%s · %s · name %q", typ, vendor, sys.Name)})

		if sys.PrinterDev != "" {
			p := snmp.GetPrinter(g, sys.PrinterDev)
			var parts []string
			for _, s := range p.Supplies {
				v := s.State
				if s.Pct >= 0 {
					v = fmt.Sprintf("%.0f%%", s.Pct)
				}
				parts = append(parts, s.Name+" "+v)
			}
			steps = append(steps, DiagStep{Step: "Printer data", OK: len(p.Supplies) > 0,
				Result: fmt.Sprintf("status %s, %d pages, supplies: %s", p.Status, p.Pages, strings.Join(parts, ", "))})
		} else if ifs, err := snmp.Interfaces(g); err == nil {
			steps = append(steps, DiagStep{Step: "Interfaces", OK: true, Result: fmt.Sprintf("%d interfaces readable", len(ifs))})
		}
		g.Conn.Close()
		return steps, nil
	}
	steps = append(steps, DiagStep{Step: "Result", Result: "no credential worked, so only ping data can be collected"})
	return steps, nil
}

func shortErr(err error) string {
	s := err.Error()
	if len(s) > 160 {
		s = s[:160] + "…"
	}
	return s
}

func snmpHint(c snmp.Credential, err error) string {
	msg := strings.ToLower(err.Error())
	switch {
	case strings.Contains(msg, "timeout") || strings.Contains(msg, "timed out"):
		if c.Version == "3" {
			return "No answer. Check the username, auth/privacy protocols and passwords, that SNMP is enabled, and that the device's SNMP access list allows this computer's IP (UDP 161)."
		}
		return "No answer. A wrong community gets no reply at all. Also check that SNMP is enabled on the device and that its access list allows this computer's IP (UDP 161)."
	case strings.Contains(msg, "authentication") || strings.Contains(msg, "unknown user") || strings.Contains(msg, "decrypt"):
		return "The device rejected the SNMPv3 user or passwords. Check the auth/privacy protocols match the device config."
	}
	return ""
}

package engine

import (
	"fmt"
	"net"
	"strconv"
	"strings"

	"github.com/soimthe1/netwatch/internal/snmp"
)

// Config is everything an admin can change from the Settings page.
type Config struct {
	Ranges           []string `json:"ranges"`
	ScanIntervalMin  int      `json:"scanIntervalMin"` // 0 = manual only
	PollIntervalSec  int      `json:"pollIntervalSec"`
	ProbeTimeoutMs   int      `json:"probeTimeoutMs"`
	Workers          int      `json:"workers"`
	IncludePingOnly  bool     `json:"includePingOnly"`
	SupplyWarnPct    int      `json:"supplyWarnPct"`
	ForecastWarnDays int      `json:"forecastWarnDays"`
	CPUWarnPct       int      `json:"cpuWarnPct"`
	DownAfter        int      `json:"downAfter"` // failed polls before a device counts as down
	RetentionDays    int      `json:"retentionDays"`
	NotifySeverity   string   `json:"notifySeverity"` // warning or critical
	Webhook          string   `json:"webhook"`
	SMTPHost         string   `json:"smtpHost"`
	SMTPPort         int      `json:"smtpPort"`
	SMTPUser         string   `json:"smtpUser"`
	SMTPPass         string   `json:"smtpPass"`
	SMTPFrom         string   `json:"smtpFrom"`
	SMTPTo           string   `json:"smtpTo"`
}

func DefaultConfig() Config {
	return Config{
		ScanIntervalMin:  720,
		PollIntervalSec:  300,
		ProbeTimeoutMs:   1000,
		Workers:          64,
		IncludePingOnly:  true,
		SupplyWarnPct:    15,
		ForecastWarnDays: 7,
		CPUWarnPct:       90,
		DownAfter:        2,
		RetentionDays:    90,
		NotifySeverity:   "warning",
		SMTPPort:         587,
	}
}

func clamp(v, lo, hi, def int) int {
	if v == 0 {
		return def
	}
	return min(max(v, lo), hi)
}

// Normalize fills defaults and bounds values; it validates ranges.
func (c *Config) Normalize() error {
	d := DefaultConfig()
	c.PollIntervalSec = clamp(c.PollIntervalSec, 30, 86400, d.PollIntervalSec)
	c.ProbeTimeoutMs = clamp(c.ProbeTimeoutMs, 200, 10000, d.ProbeTimeoutMs)
	c.Workers = clamp(c.Workers, 1, 512, d.Workers)
	c.SupplyWarnPct = clamp(c.SupplyWarnPct, 1, 99, d.SupplyWarnPct)
	c.ForecastWarnDays = clamp(c.ForecastWarnDays, 1, 90, d.ForecastWarnDays)
	c.CPUWarnPct = clamp(c.CPUWarnPct, 1, 100, d.CPUWarnPct)
	c.DownAfter = clamp(c.DownAfter, 1, 20, d.DownAfter)
	c.RetentionDays = clamp(c.RetentionDays, 1, 3650, d.RetentionDays)
	c.SMTPPort = clamp(c.SMTPPort, 1, 65535, d.SMTPPort)
	c.ScanIntervalMin = max(c.ScanIntervalMin, 0)
	if c.NotifySeverity != "critical" {
		c.NotifySeverity = "warning"
	}
	var clean []string
	for _, r := range c.Ranges {
		r = strings.TrimSpace(r)
		if r == "" {
			continue
		}
		if _, err := ExpandRange(r); err != nil {
			return err
		}
		clean = append(clean, r)
	}
	c.Ranges = clean
	if c.Webhook != "" && !strings.HasPrefix(c.Webhook, "http://") && !strings.HasPrefix(c.Webhook, "https://") {
		return fmt.Errorf("webhook must be an http(s) URL")
	}
	return nil
}

// MaxScanHosts bounds one scan so a typo like /8 cannot run for days.
const MaxScanHosts = 65536

func ipToU32(ip net.IP) uint32 {
	ip = ip.To4()
	return uint32(ip[0])<<24 | uint32(ip[1])<<16 | uint32(ip[2])<<8 | uint32(ip[3])
}

func u32ToIP(n uint32) string {
	return net.IPv4(byte(n>>24), byte(n>>16), byte(n>>8), byte(n)).String()
}

// ExpandRange accepts "10.0.0.0/24", "10.0.0.7", "10.0.0.10-10.0.0.50" or
// "10.0.0.10-50". CIDRs skip network and broadcast addresses (except /31, /32).
func ExpandRange(r string) ([]string, error) {
	var lo, hi uint32
	switch {
	case strings.Contains(r, "/"):
		_, n, err := net.ParseCIDR(r)
		if err != nil || n.IP.To4() == nil {
			return nil, fmt.Errorf("invalid IPv4 CIDR %q", r)
		}
		ones, bits := n.Mask.Size()
		lo = ipToU32(n.IP)
		hi = lo + uint32(1<<(bits-ones)) - 1
		if hi-lo >= 2 {
			lo, hi = lo+1, hi-1
		}
	case strings.Contains(r, "-"):
		a, b, _ := strings.Cut(r, "-")
		start := net.ParseIP(strings.TrimSpace(a)).To4()
		if start == nil {
			return nil, fmt.Errorf("invalid range start in %q", r)
		}
		b = strings.TrimSpace(b)
		end := net.ParseIP(b).To4()
		if end == nil {
			last, err := strconv.Atoi(b)
			if err != nil || last < 0 || last > 255 {
				return nil, fmt.Errorf("invalid range end in %q", r)
			}
			end = net.IPv4(start[0], start[1], start[2], byte(last)).To4()
		}
		lo, hi = ipToU32(start), ipToU32(end)
		if hi < lo {
			return nil, fmt.Errorf("range %q ends before it starts", r)
		}
	default:
		ip := net.ParseIP(strings.TrimSpace(r)).To4()
		if ip == nil {
			return nil, fmt.Errorf("invalid IPv4 address %q", r)
		}
		lo = ipToU32(ip)
		hi = lo
	}
	if uint64(hi)-uint64(lo)+1 > MaxScanHosts {
		return nil, fmt.Errorf("range %q is larger than %d hosts", r, MaxScanHosts)
	}
	out := make([]string, 0, hi-lo+1)
	for i := uint64(lo); i <= uint64(hi); i++ {
		out = append(out, u32ToIP(uint32(i)))
	}
	return out, nil
}

// credentials helpers

const maskedSecret = "••••••••"

// MaskCredential hides secrets for the browser.
func MaskCredential(c snmp.Credential) snmp.Credential {
	for _, s := range []*string{&c.Community, &c.AuthPass, &c.PrivPass} {
		if *s != "" {
			*s = maskedSecret
		}
	}
	return c
}

// MergeSecrets keeps old secrets where the form sent the mask back.
func MergeSecrets(next, old snmp.Credential) snmp.Credential {
	if next.Community == maskedSecret {
		next.Community = old.Community
	}
	if next.AuthPass == maskedSecret {
		next.AuthPass = old.AuthPass
	}
	if next.PrivPass == maskedSecret {
		next.PrivPass = old.PrivPass
	}
	return next
}

// MaskConfig hides the SMTP password.
func MaskConfig(c Config) Config {
	if c.SMTPPass != "" {
		c.SMTPPass = maskedSecret
	}
	return c
}

// MergeConfigSecrets keeps the stored SMTP password when the mask comes back.
func MergeConfigSecrets(next, old Config) Config {
	if next.SMTPPass == maskedSecret {
		next.SMTPPass = old.SMTPPass
	}
	return next
}

package engine

import (
	"context"
	"net"
	"os/exec"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"time"
)

var (
	reTTL     = regexp.MustCompile(`(?i)ttl[=:]?\s*\d+`)
	reLatency = regexp.MustCompile(`[=<]\s*([\d]+(?:[.,]\d+)?)\s*ms`)
	reIPv4    = regexp.MustCompile(`\b(\d{1,3}(?:\.\d{1,3}){3})\b`)
	reMAC     = regexp.MustCompile(`(?i)\b([0-9a-f]{1,2}(?:[:-][0-9a-f]{1,2}){5})\b`)
)

// Ping sends one ICMP echo using the system ping command, which needs no
// privileges on any OS. It returns the round trip in ms.
// ponytail: one process per probe; switch to raw ICMP sockets if sweeps of /16 get too slow.
func Ping(ip string, timeout time.Duration) (bool, float64) {
	if net.ParseIP(ip).To4() == nil { // never pass anything but an IP to exec
		return false, -1
	}
	ctx, cancel := context.WithTimeout(context.Background(), timeout+2*time.Second)
	defer cancel()
	ms := strconv.Itoa(int(timeout.Milliseconds()))
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "windows":
		cmd = exec.CommandContext(ctx, "ping", "-n", "1", "-w", ms, ip)
	case "darwin":
		cmd = exec.CommandContext(ctx, "ping", "-c", "1", "-W", ms, ip)
	default:
		sec := strconv.Itoa(max(1, int(timeout.Seconds()+0.5)))
		cmd = exec.CommandContext(ctx, "ping", "-c", "1", "-W", sec, ip)
	}
	hideWindow(cmd)
	out, err := cmd.Output()
	return parsePing(string(out), err == nil)
}

// parsePing reads system ping output. Windows exits 0 for "Destination host
// unreachable", so a TTL in the reply is required as proof.
func parsePing(out string, exitOK bool) (bool, float64) {
	if !exitOK || !reTTL.MatchString(out) {
		return false, -1
	}
	m := reLatency.FindStringSubmatch(out)
	if m == nil {
		return true, 0
	}
	v, _ := strconv.ParseFloat(strings.ReplaceAll(m[1], ",", "."), 64)
	if strings.Contains(m[0], "<") {
		v /= 2
	}
	return true, v
}

// ArpTable reads the OS neighbour cache: ip -> MAC.
func ArpTable() map[string]string {
	cmd := exec.Command("arp", "-a")
	if runtime.GOOS != "windows" {
		cmd = exec.Command("arp", "-an")
	}
	hideWindow(cmd)
	out, err := cmd.Output()
	if err != nil {
		return nil
	}
	return parseArp(string(out))
}

func parseArp(out string) map[string]string {
	res := map[string]string{}
	for _, line := range strings.Split(out, "\n") {
		ip, mac := reIPv4.FindString(line), reMAC.FindString(line)
		if ip == "" || mac == "" {
			continue
		}
		parts := strings.FieldsFunc(strings.ToLower(mac), func(r rune) bool { return r == ':' || r == '-' })
		for i, p := range parts {
			if len(p) == 1 {
				parts[i] = "0" + p
			}
		}
		mac = strings.Join(parts, ":")
		if mac != "ff:ff:ff:ff:ff:ff" && mac != "00:00:00:00:00:00" && !strings.HasPrefix(mac, "01:00:5e") {
			res[ip] = mac
		}
	}
	return res
}

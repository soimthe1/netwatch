package engine

import (
	"errors"
	"net"
	"slices"
	"strings"

	"github.com/soimthe1/netwatch/internal/snmp"
)

// Subnet is a network this machine is attached to, offered as a scan range.
type Subnet struct {
	CIDR      string `json:"cidr"`
	Interface string `json:"interface"`
	IP        string `json:"ip"`
	Hosts     int    `json:"hosts"`
}

// Adapters that are virtual or VPN links, not the office LAN.
var virtualIface = []string{"vethernet", "wsl", "hyper-v", "docker", "virtualbox", "vmware", "vmnet", "vbox",
	"loopback", "bluetooth", "tailscale", "zerotier", "wireguard", "npcap", "br-", "veth", "virbr", "utun", "tun", "tap"}

// suggestSubnet turns an interface address into a scan range. Networks
// larger than /24 are narrowed to this machine's /24 so the first scan
// finishes in seconds; users can widen it afterwards.
func suggestSubnet(iface string, ipn *net.IPNet) (Subnet, bool) {
	ip := ipn.IP.To4()
	if ip == nil || ip.IsLoopback() || ip.IsLinkLocalUnicast() {
		return Subnet{}, false
	}
	name := strings.ToLower(iface)
	for _, v := range virtualIface {
		if strings.Contains(name, v) {
			return Subnet{}, false
		}
	}
	ones, _ := ipn.Mask.Size()
	if ones >= 31 {
		return Subnet{}, false
	}
	if ones < 24 {
		ones = 24
	}
	n := net.IPNet{IP: ip.Mask(net.CIDRMask(ones, 32)), Mask: net.CIDRMask(ones, 32)}
	return Subnet{CIDR: n.String(), Interface: iface, IP: ip.String(), Hosts: 1<<(32-ones) - 2}, true
}

// LocalSubnets lists the LAN subnets of this machine's active adapters.
func LocalSubnets() []Subnet {
	out := []Subnet{}
	ifs, _ := net.Interfaces()
	for _, it := range ifs {
		if it.Flags&net.FlagUp == 0 || it.Flags&net.FlagLoopback != 0 {
			continue
		}
		addrs, _ := it.Addrs()
		for _, a := range addrs {
			ipn, ok := a.(*net.IPNet)
			if !ok {
				continue
			}
			if s, ok := suggestSubnet(it.Name, ipn); ok && !slices.ContainsFunc(out, func(x Subnet) bool { return x.CIDR == s.CIDR }) {
				out = append(out, s)
			}
		}
	}
	return out
}

// QuickStart adds the given ranges (and optionally the common v2c community
// "public") and starts a scan: the one-click first run.
func (e *Engine) QuickStart(ranges []string, tryPublic bool) error {
	if len(ranges) == 0 {
		return errors.New("choose at least one network")
	}
	cfg := e.Config()
	for _, r := range ranges {
		if !slices.Contains(cfg.Ranges, r) {
			cfg.Ranges = append(cfg.Ranges, r)
		}
	}
	if err := cfg.Normalize(); err != nil {
		return err
	}
	if tryPublic {
		creds := e.Credentials()
		if !slices.ContainsFunc(creds, func(c snmp.Credential) bool { return c.Version != "3" && c.Community == "public" }) {
			var id int64
			for _, c := range creds {
				id = max(id, c.ID)
			}
			creds = append(creds, snmp.Credential{ID: id + 1, Name: "Default community (public)", Version: "2c", Community: "public"})
			if err := e.SaveCredentials(creds); err != nil {
				return err
			}
		}
	}
	// Save without SaveConfig's wake-up: we start the scan ourselves.
	if err := e.st.Set(keyConfig, cfg); err != nil {
		return err
	}
	return e.StartScan()
}

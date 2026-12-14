package engine

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net"
	"strings"
	"sync"
	"time"

	"github.com/soimthe1/netwatch/internal/snmp"
	"github.com/soimthe1/netwatch/internal/store"
)

// ScanState reports discovery progress.
type ScanState struct {
	Running    bool   `json:"running"`
	Done       int    `json:"done"`
	Total      int    `json:"total"`
	Found      int    `json:"found"`
	New        int    `json:"new"`
	StartedAt  int64  `json:"startedAt"`
	FinishedAt int64  `json:"finishedAt"`
	Error      string `json:"error,omitempty"`
}

type probeResult struct {
	alive   bool
	latency float64
	cred    *snmp.Credential
	sys     snmp.System
}

// probe pings ip and tries each credential until one answers.
func probe(ip string, creds []snmp.Credential, timeout time.Duration) probeResult {
	var r probeResult
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		r.alive, r.latency = Ping(ip, timeout)
	}()
	for i := range creds {
		g, err := snmp.Dial(ip, creds[i], timeout, 0)
		if err != nil {
			continue
		}
		sys, err := snmp.GetSystem(g)
		g.Conn.Close()
		if err == nil && (sys.Descr != "" || sys.ObjectID != "") {
			r.cred, r.sys = &creds[i], sys
			break
		}
	}
	wg.Wait()
	if r.cred != nil {
		r.alive = true
	}
	return r
}

// StartScan begins discovery over the configured ranges in the background.
func (e *Engine) StartScan() error {
	cfg := e.Config()
	if len(cfg.Ranges) == 0 {
		return errors.New("no IP ranges configured")
	}
	seen := map[string]bool{}
	var hosts []string
	for _, r := range cfg.Ranges {
		ips, err := ExpandRange(r)
		if err != nil {
			return err
		}
		for _, ip := range ips {
			if !seen[ip] {
				seen[ip] = true
				hosts = append(hosts, ip)
			}
		}
	}
	if len(hosts) > MaxScanHosts {
		return fmt.Errorf("ranges cover %d hosts, limit is %d", len(hosts), MaxScanHosts)
	}
	e.mu.Lock()
	if e.scan.Running {
		e.mu.Unlock()
		return errors.New("a scan is already running")
	}
	e.scan = ScanState{Running: true, Total: len(hosts), StartedAt: time.Now().Unix()}
	e.mu.Unlock()
	_ = e.st.Set(keyLastScan, time.Now().Unix())
	go e.runScan(hosts, cfg)
	return nil
}

func (e *Engine) runScan(hosts []string, cfg Config) {
	creds := e.Credentials()
	timeout := time.Duration(cfg.ProbeTimeoutMs) * time.Millisecond
	log.Printf("scan: %d hosts, %d credentials", len(hosts), len(creds))

	workers(hosts, cfg.Workers, func(ip string) {
		r := probe(ip, creds, timeout)
		isNew := false
		if r.alive {
			var err error
			isNew, err = e.upsertDiscovered(ip, r, cfg)
			if err != nil {
				log.Printf("scan %s: %v", ip, err)
			}
		}
		e.mu.Lock()
		e.scan.Done++
		if r.alive && (r.cred != nil || cfg.IncludePingOnly) {
			e.scan.Found++
		}
		if isNew {
			e.scan.New++
		}
		e.mu.Unlock()
	})

	// Fill MAC addresses from the neighbour cache the sweep just populated.
	if arp := ArpTable(); len(arp) > 0 {
		if devs, err := e.st.Devices(); err == nil {
			for _, d := range devs {
				if mac := arp[d.IP]; mac != "" && d.MAC == "" {
					d.MAC = mac
					_ = e.st.SaveDevice(d)
				}
			}
		}
	}

	e.mu.Lock()
	e.scan.Running = false
	e.scan.FinishedAt = time.Now().Unix()
	st := e.scan
	e.mu.Unlock()
	_ = e.st.AddEvent(0, "scan", fmt.Sprintf("Discovery finished: %d hosts scanned, %d responding, %d new", st.Total, st.Found, st.New))
	go e.PollAll()
}

func reverseDNS(ip string) string {
	ctx, cancel := context.WithTimeout(context.Background(), 500*time.Millisecond)
	defer cancel()
	names, err := net.DefaultResolver.LookupAddr(ctx, ip)
	if err != nil || len(names) == 0 {
		return ""
	}
	return strings.TrimSuffix(names[0], ".")
}

// upsertDiscovered records a responding host. It reports whether it is new.
func (e *Engine) upsertDiscovered(ip string, r probeResult, cfg Config) (bool, error) {
	d, err := e.st.DeviceByIP(ip)
	if err != nil {
		return false, err
	}
	now := time.Now().Unix()
	isNew := d == nil
	if isNew {
		if r.cred == nil && !cfg.IncludePingOnly {
			return false, nil
		}
		d = &store.Device{IP: ip, Status: "up", FirstSeen: now, CPU: -1, Mem: -1, LatencyMs: r.latency}
	}
	d.LastSeen = now
	if r.cred != nil {
		d.CredID = r.cred.ID
		applySystem(d, r.sys)
	} else if isNew {
		d.Type = snmp.TypeHost
	}
	if d.Name == "" {
		d.Name = reverseDNS(ip)
	}
	if d.Name == "" {
		d.Name = ip
	}
	if err := e.st.SaveDevice(d); err != nil {
		return false, err
	}
	if isNew {
		_ = e.st.AddEvent(d.ID, "discovered", fmt.Sprintf("New %s discovered: %s (%s)", d.Type, d.Name, d.IP))
	}
	return isNew, nil
}

// applySystem copies system MIB facts onto d and classifies it.
func applySystem(d *store.Device, s snmp.System) {
	d.SysName, d.SysDescr, d.SysObjectID = s.Name, s.Descr, s.ObjectID
	d.Location, d.Contact, d.UptimeSec = s.Location, s.Contact, s.UptimeSec
	if v := snmp.Vendor(s.ObjectID); v != "" {
		d.Vendor = v
	}
	if !d.TypeLocked {
		d.Type = snmp.Classify(s.Descr, s.ObjectID, s.Services, s.PrinterDev != "")
	}
	if (d.Name == "" || d.Name == d.IP) && s.Name != "" {
		d.Name = s.Name
	}
	if d.Model == "" {
		d.Model = firstLine(s.Descr, 60)
	}
}

func firstLine(s string, n int) string {
	s, _, _ = strings.Cut(s, "\n")
	s = strings.TrimSpace(s)
	if len(s) > n {
		s = s[:n] + "…"
	}
	return s
}

// AddDevice adds one host by hand and polls it right away.
func (e *Engine) AddDevice(ip, name string) (*store.Device, error) {
	if net.ParseIP(ip).To4() == nil {
		return nil, fmt.Errorf("invalid IPv4 address %q", ip)
	}
	if d, _ := e.st.DeviceByIP(ip); d != nil {
		return nil, fmt.Errorf("%s is already monitored as %q", ip, d.Name)
	}
	now := time.Now().Unix()
	d := &store.Device{IP: ip, Name: strings.TrimSpace(name), Type: snmp.TypeHost, Status: "unknown", FirstSeen: now, CPU: -1, Mem: -1, LatencyMs: -1}
	if err := e.st.SaveDevice(d); err != nil {
		return nil, err
	}
	_ = e.st.AddEvent(d.ID, "added", fmt.Sprintf("Device %s added manually", ip))
	if err := e.PollDevice(d.ID); err != nil {
		return nil, err
	}
	return e.st.Device(d.ID)
}

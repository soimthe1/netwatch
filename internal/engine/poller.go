package engine

import (
	"errors"
	"fmt"
	"log"
	"slices"
	"time"

	"github.com/gosnmp/gosnmp"
	"github.com/soimthe1/netwatch/internal/snmp"
	"github.com/soimthe1/netwatch/internal/store"
)

// PollAll polls every device once. Concurrent calls are skipped.
func (e *Engine) PollAll() {
	e.mu.Lock()
	if e.polling {
		e.mu.Unlock()
		return
	}
	e.polling = true
	e.mu.Unlock()
	defer func() {
		e.mu.Lock()
		e.polling, e.lastPoll = false, time.Now().Unix()
		e.mu.Unlock()
	}()

	devs, err := e.st.Devices()
	if err != nil {
		log.Printf("poll: %v", err)
		return
	}
	cfg, creds := e.Config(), e.Credentials()
	workers(devs, min(cfg.Workers, 32), func(d *store.Device) {
		if err := e.poll(d, cfg, creds); err != nil {
			log.Printf("poll %s: %v", d.IP, err)
		}
	})
}

// PollDevice polls one device now.
func (e *Engine) PollDevice(id int64) error {
	d, err := e.st.Device(id)
	if err != nil {
		return err
	}
	if d == nil {
		return errors.New("device not found")
	}
	return e.poll(d, e.Config(), e.Credentials())
}

func (e *Engine) poll(d *store.Device, cfg Config, creds []snmp.Credential) error {
	now := time.Now()
	alive, latency := Ping(d.IP, 1500*time.Millisecond)

	// Try the device's last working credential first, then the rest, so a
	// device that changes from v2c to v3 (or rotates a password) is re-learned.
	var g *gosnmp.GoSNMP
	var sys snmp.System
	try := creds
	if c, ok := credByID(creds, d.CredID); ok {
		try = append([]snmp.Credential{c}, slices.DeleteFunc(slices.Clone(creds), func(x snmp.Credential) bool { return x.ID == c.ID })...)
	}
	for _, c := range try {
		conn, err := snmp.Dial(d.IP, c, 2*time.Second, 1)
		if err != nil {
			continue
		}
		s, err := snmp.GetSystem(conn)
		if err != nil {
			conn.Conn.Close()
			continue
		}
		g, sys, d.CredID = conn, s, c.ID
		break
	}

	d.SNMPOK = g != nil
	if g != nil {
		defer g.Conn.Close()
		applySystem(d, sys)
		e.collect(d, g, sys, now)
	}

	prev := d.Status
	if alive || d.SNMPOK {
		d.Status, d.DownCount, d.LastSeen = "up", 0, now.Unix()
	} else {
		d.DownCount++
		if d.DownCount >= cfg.DownAfter {
			d.Status = "down"
		}
	}
	d.LatencyMs = latency
	d.LastPolled = now.Unix()

	if p := d.Details.Printer; p != nil {
		e.forecast(d.ID, p, now)
		for i := range p.Supplies {
			s := &p.Supplies[i]
			if s.State == "ok" && s.Pct >= 0 && s.Pct <= float64(cfg.SupplyWarnPct) {
				s.State = "low"
			}
		}
	}

	if err := e.st.SaveDevice(d); err != nil {
		return err
	}
	sample := store.Sample{TS: now.Unix(), Up: d.Status != "down", Latency: latency, CPU: d.CPU, Mem: d.Mem}
	if p := d.Details.Printer; p != nil {
		sample.Pages = p.Pages
		_ = e.st.AddSupplySamples(d.ID, now.Unix(), p.Supplies)
	}
	if err := e.st.AddSample(d.ID, sample); err != nil {
		return err
	}
	if prev != d.Status && prev != "" && prev != "unknown" {
		_ = e.st.AddEvent(d.ID, "status", fmt.Sprintf("%s (%s) is %s", d.Name, d.IP, d.Status))
	}
	return e.syncAlerts(d, cfg)
}

// collect reads type-specific data over an open SNMP session.
func (e *Engine) collect(d *store.Device, g *gosnmp.GoSNMP, sys snmp.System, now time.Time) {
	det := store.Details{}
	if sys.PrinterDev != "" {
		p := snmp.GetPrinter(g, sys.PrinterDev)
		det.Printer = &p
		if p.Model != "" {
			d.Model = p.Model
		}
		if p.Serial != "" {
			d.Serial = p.Serial
		}
	}

	ifaces, err := snmp.Interfaces(g)
	if err == nil {
		e.rates(d.ID, ifaces, now)
		det.Interfaces = ifaces
		if d.MAC == "" {
			for _, f := range ifaces {
				if f.Physical && f.MAC != "" {
					d.MAC = f.MAC
					break
				}
			}
		}
	}

	if sys.PrinterDev == "" {
		d.CPU, d.Mem = snmp.CPU(g), snmp.Memory(g)
	}

	switch d.Type {
	case snmp.TypeSwitch, snmp.TypeRouter, snmp.TypeFirewall, snmp.TypeAP, snmp.TypeNetwork, snmp.TypeServer:
		names := map[int]string{}
		for _, f := range ifaces {
			names[f.Index] = f.Name
		}
		det.Neighbors = snmp.Neighbors(g, names)
	}
	if d.Vendor == "Cisco" {
		det.Sensors = snmp.CiscoSensors(g)
	}
	d.Details = det
}

// rates turns octet counters into bits per second using the previous poll.
func (e *Engine) rates(id int64, ifaces []snmp.Iface, now time.Time) {
	e.mu.Lock()
	defer e.mu.Unlock()
	prev := e.counters[id]
	next := make(map[int]counter, len(ifaces))
	for i := range ifaces {
		f := &ifaces[i]
		if p, ok := prev[f.Index]; ok {
			dt := now.Sub(p.ts).Seconds()
			if dt > 0 && f.InOctets >= p.in && f.OutOctets >= p.out { // skip counter wraps/resets
				f.InBps = float64(f.InOctets-p.in) * 8 / dt
				f.OutBps = float64(f.OutOctets-p.out) * 8 / dt
			}
		}
		next[f.Index] = counter{f.InOctets, f.OutOctets, now}
	}
	e.counters[id] = next
}

// forecast estimates days until each supply runs out from 60 days of history.
func (e *Engine) forecast(id int64, p *snmp.Printer, now time.Time) {
	hist, err := e.st.SupplySamples(id, now.AddDate(0, 0, -60).Unix())
	if err != nil {
		return
	}
	byName := map[string][]Point{}
	for _, h := range hist {
		byName[h.Name] = append(byName[h.Name], Point{h.TS, h.Pct})
	}
	for i := range p.Supplies {
		s := &p.Supplies[i]
		pts := byName[s.Name]
		if s.Pct >= 0 {
			pts = append(pts, Point{now.Unix(), s.Pct})
		}
		s.DaysLeft = DaysLeft(pts)
	}
}

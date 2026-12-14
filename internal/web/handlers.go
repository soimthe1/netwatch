package web

import (
	"encoding/csv"
	"fmt"
	"net/http"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/soimthe1/netwatch/internal/engine"
	"github.com/soimthe1/netwatch/internal/snmp"
	"github.com/soimthe1/netwatch/internal/store"
)

// deviceRow is the light list view of a device.
type deviceRow struct {
	*store.Device
	Availability float64 `json:"availability"` // % of polls up over 24h, -1 unknown
	OpenAlerts   int     `json:"openAlerts"`
	Ports        string  `json:"ports,omitempty"` // "12/48 up"
}

func (s *Server) rows() ([]deviceRow, error) {
	devs, err := s.st.Devices()
	if err != nil {
		return nil, err
	}
	avail, _ := s.st.Availability(time.Now().Add(-24 * time.Hour).Unix())
	open, _ := s.st.OpenAlerts(0)
	count := map[int64]int{}
	for _, a := range open {
		count[a.DeviceID]++
	}
	out := make([]deviceRow, 0, len(devs))
	for _, d := range devs {
		r := deviceRow{Device: d, Availability: -1, OpenAlerts: count[d.ID]}
		if v, ok := avail[d.ID]; ok {
			r.Availability = v
		}
		up, phys := 0, 0
		for _, f := range d.Details.Interfaces {
			if f.Physical {
				phys++
				if f.Oper == "up" {
					up++
				}
			}
		}
		if phys > 0 {
			r.Ports = fmt.Sprintf("%d/%d up", up, phys)
		}
		out = append(out, r)
	}
	return out, nil
}

func (s *Server) listDevices(w http.ResponseWriter, r *http.Request) {
	rows, err := s.rows()
	if fail(w, err) {
		return
	}
	for i := range rows { // keep the list payload small
		d := *rows[i].Device
		d.Details = store.Details{Printer: d.Details.Printer}
		rows[i].Device = &d
	}
	writeJSON(w, rows)
}

func (s *Server) summary(w http.ResponseWriter, r *http.Request) {
	cfg := s.eng.Config()
	rows, err := s.rows()
	if fail(w, err) {
		return
	}
	open, _ := s.st.OpenAlerts(0)
	events, _ := s.st.Events(0, 12)
	type supplyRow struct {
		DeviceID int64       `json:"deviceId"`
		Device   string      `json:"device"`
		Supply   snmp.Supply `json:"supply"`
	}
	byStatus, byType := map[string]int{}, map[string]int{}
	bySev := map[string]int{}
	supplies := []supplyRow{}
	var availSum float64
	var availN int
	names := map[int64]*store.Device{}
	for _, d := range rows {
		names[d.ID] = d.Device
		byStatus[d.Status]++
		byType[d.Type]++
		if d.Availability >= 0 {
			availSum += d.Availability
			availN++
		}
		if p := d.Details.Printer; p != nil {
			for _, sp := range p.Supplies {
				if sp.State == "low" || sp.State == "empty" || (sp.DaysLeft >= 0 && sp.DaysLeft <= 30) {
					supplies = append(supplies, supplyRow{d.ID, d.Name, sp})
				}
			}
		}
	}
	for i := range open {
		bySev[open[i].Severity]++
		if d := names[open[i].DeviceID]; d != nil {
			open[i].DeviceName, open[i].DeviceIP = d.Name, d.IP
		}
	}
	sort.Slice(supplies, func(i, j int) bool { return supplies[i].Supply.Pct < supplies[j].Supply.Pct })
	avail := -1.0
	if availN > 0 {
		avail = availSum / float64(availN)
	}
	writeJSON(w, map[string]any{
		"total": len(rows), "byStatus": byStatus, "byType": byType, "bySeverity": bySev,
		"alerts": open, "supplies": supplies, "events": events, "availability": avail,
		"engine": s.eng.Status(), "supplyWarnPct": cfg.SupplyWarnPct, "ranges": len(cfg.Ranges),
		"credentials": len(s.eng.Credentials()),
	})
}

func (s *Server) addDevice(w http.ResponseWriter, r *http.Request) {
	var b struct{ IP, Name string }
	if !readJSON(w, r, &b) {
		return
	}
	d, err := s.eng.AddDevice(strings.TrimSpace(b.IP), b.Name)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, d)
}

func (s *Server) loadDevice(w http.ResponseWriter, r *http.Request) *store.Device {
	id, ok := pathID(w, r)
	if !ok {
		return nil
	}
	d, err := s.st.Device(id)
	if fail(w, err) {
		return nil
	}
	if d == nil {
		writeErr(w, http.StatusNotFound, "device not found")
	}
	return d
}

func (s *Server) getDevice(w http.ResponseWriter, r *http.Request) {
	d := s.loadDevice(w, r)
	if d == nil {
		return
	}
	alerts, _ := s.st.RecentAlerts(d.ID, 50)
	events, _ := s.st.Events(d.ID, 30)
	cred := ""
	if c, ok := credName(s.eng.Credentials(), d.CredID); ok {
		cred = c
	}
	writeJSON(w, map[string]any{"device": d, "alerts": alerts, "events": events, "credential": cred,
		"uptime": snmp.Duration(d.UptimeSec)})
}

func credName(list []snmp.Credential, id int64) (string, bool) {
	for _, c := range list {
		if c.ID == id {
			return c.Name, true
		}
	}
	return "", false
}

func (s *Server) updateDevice(w http.ResponseWriter, r *http.Request) {
	d := s.loadDevice(w, r)
	if d == nil {
		return
	}
	b := struct { // prefilled so a partial body only changes what it names
		Name       string `json:"name"`
		Type       string `json:"type"`
		TypeLocked bool   `json:"typeLocked"`
		Location   string `json:"location"`
		Notes      string `json:"notes"`
		Muted      bool   `json:"muted"`
		CredID     int64  `json:"credId"`
	}{d.Name, d.Type, d.TypeLocked, d.Location, d.Notes, d.Muted, d.CredID}
	if !readJSON(w, r, &b) {
		return
	}
	if b.Type != "" && !slices.Contains(snmp.Types, b.Type) {
		writeErr(w, http.StatusBadRequest, "unknown type")
		return
	}
	if strings.TrimSpace(b.Name) != "" {
		d.Name = strings.TrimSpace(b.Name)
	}
	if b.Type != "" {
		d.Type = b.Type
	}
	d.TypeLocked, d.Location, d.Notes, d.Muted, d.CredID = b.TypeLocked, b.Location, b.Notes, b.Muted, b.CredID
	if fail(w, s.st.SaveDevice(d)) {
		return
	}
	writeJSON(w, d)
}

func (s *Server) deleteDevice(w http.ResponseWriter, r *http.Request) {
	d := s.loadDevice(w, r)
	if d == nil {
		return
	}
	if fail(w, s.st.DeleteDevice(d.ID)) {
		return
	}
	_ = s.st.AddEvent(0, "removed", fmt.Sprintf("Device %s (%s) removed", d.Name, d.IP))
	writeJSON(w, map[string]bool{"ok": true})
}

func (s *Server) pollDevice(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	if fail(w, s.eng.PollDevice(id)) {
		return
	}
	writeJSON(w, map[string]bool{"ok": true})
}

func (s *Server) pollAll(w http.ResponseWriter, r *http.Request) {
	go s.eng.PollAll()
	writeJSON(w, map[string]bool{"ok": true})
}

func (s *Server) history(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	hours, _ := strconv.Atoi(r.URL.Query().Get("hours"))
	hours = min(max(hours, 1), 24*365)
	since := time.Now().Add(-time.Duration(hours) * time.Hour).Unix()
	samples, err := s.st.Samples(id, since)
	if fail(w, err) {
		return
	}
	// Toner drains over weeks, so supply history always covers at least 30 days.
	supplies, err := s.st.SupplySamples(id, min(since, time.Now().AddDate(0, 0, -30).Unix()))
	if fail(w, err) {
		return
	}
	writeJSON(w, map[string]any{"samples": samples, "supplies": supplies})
}

func (s *Server) printers(w http.ResponseWriter, r *http.Request) {
	rows, err := s.rows()
	if fail(w, err) {
		return
	}
	out := []deviceRow{}
	for _, d := range rows {
		if d.Details.Printer != nil || d.Type == snmp.TypePrinter {
			dd := *d.Device
			dd.Details = store.Details{Printer: d.Details.Printer}
			d.Device = &dd
			out = append(out, d)
		}
	}
	writeJSON(w, out)
}

func (s *Server) topology(w http.ResponseWriter, r *http.Request) {
	devs, err := s.st.Devices()
	if fail(w, err) {
		return
	}
	writeJSON(w, engine.BuildTopology(devs))
}

func (s *Server) alerts(w http.ResponseWriter, r *http.Request) {
	var list []store.Alert
	var err error
	if r.URL.Query().Get("open") == "1" {
		list, err = s.st.OpenAlerts(0)
	} else {
		list, err = s.st.RecentAlerts(0, 500)
	}
	if fail(w, err) {
		return
	}
	devs, _ := s.st.Devices()
	names := map[int64]*store.Device{}
	for _, d := range devs {
		names[d.ID] = d
	}
	for i := range list {
		if d := names[list[i].DeviceID]; d != nil {
			list[i].DeviceName, list[i].DeviceIP = d.Name, d.IP
		}
	}
	writeJSON(w, list)
}

func (s *Server) ackAlert(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	if fail(w, s.st.AckAlert(id)) {
		return
	}
	writeJSON(w, map[string]bool{"ok": true})
}

func (s *Server) events(w http.ResponseWriter, r *http.Request) {
	list, err := s.st.Events(0, 300)
	if fail(w, err) {
		return
	}
	writeJSON(w, list)
}

func (s *Server) getConfig(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, map[string]any{"config": engine.MaskConfig(s.eng.Config()), "types": snmp.Types})
}

func (s *Server) putConfig(w http.ResponseWriter, r *http.Request) {
	old := s.eng.Config()
	c := old // fields missing from the body keep their current value
	if !readJSON(w, r, &c) {
		return
	}
	c = engine.MergeConfigSecrets(c, old)
	if err := s.eng.SaveConfig(c); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, engine.MaskConfig(s.eng.Config()))
}

func (s *Server) listCreds(w http.ResponseWriter, r *http.Request) {
	list := s.eng.Credentials()
	out := make([]snmp.Credential, len(list))
	for i, c := range list {
		out[i] = engine.MaskCredential(c)
	}
	writeJSON(w, out)
}

// saveCred handles create (POST) and update (PUT /{id}).
func (s *Server) saveCred(w http.ResponseWriter, r *http.Request) {
	var c snmp.Credential
	if !readJSON(w, r, &c) {
		return
	}
	if c.Name = strings.TrimSpace(c.Name); c.Name == "" {
		c.Name = "SNMP v" + c.Version
	}
	list := s.eng.Credentials()
	if r.Method == http.MethodPut {
		id, ok := pathID(w, r)
		if !ok {
			return
		}
		i := slices.IndexFunc(list, func(x snmp.Credential) bool { return x.ID == id })
		if i < 0 {
			writeErr(w, http.StatusNotFound, "credential not found")
			return
		}
		c = engine.MergeSecrets(c, list[i])
		c.ID = id
		if err := c.Validate(); err != nil {
			writeErr(w, http.StatusBadRequest, err.Error())
			return
		}
		list[i] = c
	} else {
		if err := c.Validate(); err != nil {
			writeErr(w, http.StatusBadRequest, err.Error())
			return
		}
		for _, x := range list {
			c.ID = max(c.ID, x.ID)
		}
		c.ID++
		list = append(list, c)
	}
	if fail(w, s.eng.SaveCredentials(list)) {
		return
	}
	writeJSON(w, engine.MaskCredential(c))
}

func (s *Server) deleteCred(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	list := slices.DeleteFunc(s.eng.Credentials(), func(c snmp.Credential) bool { return c.ID == id })
	if fail(w, s.eng.SaveCredentials(list)) {
		return
	}
	writeJSON(w, map[string]bool{"ok": true})
}

func (s *Server) discoveryStatus(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, s.eng.Status())
}

func (s *Server) runDiscovery(w http.ResponseWriter, r *http.Request) {
	if err := s.eng.StartScan(); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, s.eng.Status())
}

func (s *Server) diagnose(w http.ResponseWriter, r *http.Request) {
	var b struct{ IP string }
	if !readJSON(w, r, &b) {
		return
	}
	steps, err := s.eng.Diagnose(strings.TrimSpace(b.IP))
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, steps)
}

func (s *Server) testNotify(w http.ResponseWriter, r *http.Request) {
	cfg := s.eng.Config()
	if cfg.Webhook == "" && (cfg.SMTPHost == "" || cfg.SMTPTo == "") {
		writeErr(w, http.StatusBadRequest, "configure a webhook or email first, then save")
		return
	}
	if err := engine.Send(cfg, "[NetWatch] Test notification", map[string]any{"state": "TEST"}); err != nil {
		writeErr(w, http.StatusBadGateway, err.Error())
		return
	}
	writeJSON(w, map[string]bool{"ok": true})
}

// ---- exports ----

// csvSafe stops spreadsheet formula injection from SNMP-supplied text.
func csvSafe(s string) string {
	if s != "" && strings.ContainsRune("=+-@\t\r", rune(s[0])) {
		return "'" + s
	}
	return s
}

func writeCSV(w http.ResponseWriter, name string, header []string, rows [][]string) {
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="`+name+`"`)
	cw := csv.NewWriter(w)
	_ = cw.Write(header)
	for _, r := range rows {
		for i := range r {
			r[i] = csvSafe(r[i])
		}
		_ = cw.Write(r)
	}
	cw.Flush()
}

func fmtTime(ts int64) string {
	if ts == 0 {
		return ""
	}
	return time.Unix(ts, 0).Format("2006-01-02 15:04")
}

func (s *Server) exportDevices(w http.ResponseWriter, r *http.Request) {
	rows, err := s.rows()
	if fail(w, err) {
		return
	}
	var out [][]string
	for _, d := range rows {
		out = append(out, []string{d.Name, d.IP, d.MAC, d.Type, d.Vendor, d.Model, d.Serial, d.Status,
			fmt.Sprintf("%.1f", d.Availability), d.Location, d.SysName, fmtTime(d.FirstSeen), fmtTime(d.LastSeen)})
	}
	writeCSV(w, "netwatch-devices-"+time.Now().Format("20060102")+".csv",
		[]string{"Name", "IP", "MAC", "Type", "Vendor", "Model", "Serial", "Status", "Availability24h%", "Location", "SysName", "FirstSeen", "LastSeen"}, out)
}

// exportMeters writes a meter-read report (page counters + supplies) for billing.
func (s *Server) exportMeters(w http.ResponseWriter, r *http.Request) {
	rows, err := s.rows()
	if fail(w, err) {
		return
	}
	var out [][]string
	for _, d := range rows {
		p := d.Details.Printer
		if p == nil {
			continue
		}
		var sup []string
		for _, x := range p.Supplies {
			v := x.State
			if x.Pct >= 0 {
				v = fmt.Sprintf("%.0f%%", x.Pct)
			}
			sup = append(sup, x.Name+": "+v)
		}
		out = append(out, []string{fmtTime(d.LastPolled), d.Name, d.IP, d.Model, d.Serial, strconv.FormatInt(p.Pages, 10), p.Status, strings.Join(sup, "; ")})
	}
	writeCSV(w, "netwatch-meters-"+time.Now().Format("20060102")+".csv",
		[]string{"ReadAt", "Printer", "IP", "Model", "Serial", "PageCount", "Status", "Supplies"}, out)
}

// metrics serves Prometheus text format.
func (s *Server) metrics(w http.ResponseWriter, r *http.Request) {
	devs, err := s.st.Devices()
	if fail(w, err) {
		return
	}
	esc := strings.NewReplacer(`\`, `\\`, `"`, `\"`, "\n", `\n`)
	lbl := func(d *store.Device) string {
		return fmt.Sprintf(`name="%s",ip="%s",type="%s"`, esc.Replace(d.Name), d.IP, d.Type)
	}
	w.Header().Set("Content-Type", "text/plain; version=0.0.4")
	var b strings.Builder
	b.WriteString("# HELP netwatch_up Device reachable (1) or not (0).\n# TYPE netwatch_up gauge\n")
	for _, d := range devs {
		up := 0
		if d.Status == "up" {
			up = 1
		}
		fmt.Fprintf(&b, "netwatch_up{%s} %d\n", lbl(d), up)
	}
	b.WriteString("# HELP netwatch_latency_ms Ping round trip.\n# TYPE netwatch_latency_ms gauge\n")
	for _, d := range devs {
		if d.LatencyMs >= 0 {
			fmt.Fprintf(&b, "netwatch_latency_ms{%s} %g\n", lbl(d), d.LatencyMs)
		}
	}
	b.WriteString("# HELP netwatch_cpu_percent CPU load.\n# TYPE netwatch_cpu_percent gauge\n")
	for _, d := range devs {
		if d.CPU >= 0 {
			fmt.Fprintf(&b, "netwatch_cpu_percent{%s} %g\n", lbl(d), d.CPU)
		}
	}
	b.WriteString("# HELP netwatch_printer_pages_total Printer page counter.\n# TYPE netwatch_printer_pages_total counter\n")
	for _, d := range devs {
		if p := d.Details.Printer; p != nil {
			fmt.Fprintf(&b, "netwatch_printer_pages_total{%s} %d\n", lbl(d), p.Pages)
		}
	}
	b.WriteString("# HELP netwatch_supply_percent Printer supply level.\n# TYPE netwatch_supply_percent gauge\n")
	for _, d := range devs {
		if p := d.Details.Printer; p != nil {
			for _, x := range p.Supplies {
				if x.Pct >= 0 {
					fmt.Fprintf(&b, "netwatch_supply_percent{%s,supply=\"%s\"} %g\n", lbl(d), esc.Replace(x.Name), x.Pct)
				}
			}
		}
	}
	_, _ = w.Write([]byte(b.String()))
}

func (s *Server) quickstartInfo(w http.ResponseWriter, r *http.Request) {
	cfg := s.eng.Config()
	writeJSON(w, map[string]any{"subnets": engine.LocalSubnets(), "ranges": cfg.Ranges, "credentials": len(s.eng.Credentials())})
}

func (s *Server) quickstart(w http.ResponseWriter, r *http.Request) {
	var b struct {
		Ranges    []string `json:"ranges"`
		TryPublic bool     `json:"tryPublic"`
	}
	if !readJSON(w, r, &b) {
		return
	}
	if err := s.eng.QuickStart(b.Ranges, b.TryPublic); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, map[string]bool{"ok": true})
}

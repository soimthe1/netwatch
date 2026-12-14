package snmp

import (
	"errors"
	"net"
	"strconv"
	"strings"

	"github.com/gosnmp/gosnmp"
)

const (
	oidSysDescr    = ".1.3.6.1.2.1.1.1.0"
	oidSysObjectID = ".1.3.6.1.2.1.1.2.0"
	oidSysUpTime   = ".1.3.6.1.2.1.1.3.0"
	oidSysContact  = ".1.3.6.1.2.1.1.4.0"
	oidSysName     = ".1.3.6.1.2.1.1.5.0"
	oidSysLocation = ".1.3.6.1.2.1.1.6.0"
	oidSysServices = ".1.3.6.1.2.1.1.7.0"

	oidHrPrinterStatus = ".1.3.6.1.2.1.25.3.5.1.1"
	oidHrPrinterErrors = ".1.3.6.1.2.1.25.3.5.1.2"
	oidHrDeviceDescr   = ".1.3.6.1.2.1.25.3.2.1.3"
	oidHrDeviceStatus  = ".1.3.6.1.2.1.25.3.2.1.5"
	oidHrProcessorLoad = ".1.3.6.1.2.1.25.3.3.1.2"
	oidHrStorageTable  = ".1.3.6.1.2.1.25.2.3.1"
	oidHrStorageRAM    = "1.3.6.1.2.1.25.2.1.2"

	oidPrtSerial      = ".1.3.6.1.2.1.43.5.1.1.17"
	oidPrtLifeCount   = ".1.3.6.1.2.1.43.10.2.1.4"
	oidPrtSupplies    = ".1.3.6.1.2.1.43.11.1.1"
	oidPrtColorants   = ".1.3.6.1.2.1.43.12.1.1"
	oidPrtInputs      = ".1.3.6.1.2.1.43.8.2.1"
	oidPrtDisplay     = ".1.3.6.1.2.1.43.16.5.1.2"
	oidPrtAlertDescr  = ".1.3.6.1.2.1.43.18.1.1.8"
	oidIfTable        = ".1.3.6.1.2.1.2.2.1"
	oidIfXTable       = ".1.3.6.1.2.1.31.1.1.1"
	oidCiscoCPU5min   = ".1.3.6.1.4.1.9.9.109.1.1.1.1.8"
	oidCiscoMemPool   = ".1.3.6.1.4.1.9.9.48.1.1.1"
	oidCiscoEnvTemp   = ".1.3.6.1.4.1.9.9.13.1.3.1"
	oidCiscoEnvFan    = ".1.3.6.1.4.1.9.9.13.1.4.1"
	oidCiscoEnvPSU    = ".1.3.6.1.4.1.9.9.13.1.5.1"
	oidLldpLocPort    = ".1.0.8802.1.1.2.1.3.7.1"
	oidLldpRem        = ".1.0.8802.1.1.2.1.4.1.1"
	oidLldpRemManAddr = ".1.0.8802.1.1.2.1.4.2.1"
	oidCdpCache       = ".1.3.6.1.4.1.9.9.23.1.2.1.1"
)

// System holds the SNMPv2-MIB system group plus Printer MIB presence.
type System struct {
	Descr      string
	ObjectID   string
	Name       string
	Location   string
	Contact    string
	UptimeSec  int64
	Services   int64
	PrinterDev string // hrDeviceIndex of the printer, "" when not a printer
}

// GetSystem reads the system group. It is also the discovery probe.
func GetSystem(g *gosnmp.GoSNMP) (System, error) {
	m, err := Get(g, oidSysDescr, oidSysObjectID, oidSysUpTime, oidSysContact, oidSysName, oidSysLocation, oidSysServices)
	if err != nil {
		return System{}, err
	}
	if len(m) == 0 {
		return System{}, errors.New("no system MIB")
	}
	s := System{
		Descr:     Str(m[oidSysDescr]),
		ObjectID:  strings.TrimPrefix(Str(m[oidSysObjectID]), "."),
		Name:      Str(m[oidSysName]),
		Location:  Str(m[oidSysLocation]),
		Contact:   Str(m[oidSysContact]),
		UptimeSec: Int(m[oidSysUpTime]) / 100,
		Services:  Int(m[oidSysServices]),
	}
	if res, err := g.GetNext([]string{oidHrPrinterStatus}); err == nil && len(res.Variables) > 0 {
		v := res.Variables[0]
		if dev, ok := strings.CutPrefix(v.Name, oidHrPrinterStatus+"."); ok && !Missing(v) {
			s.PrinterDev = dev
		}
	}
	return s, nil
}

// Iface is one row of IF-MIB with derived rates.
type Iface struct {
	Index     int     `json:"index"`
	Name      string  `json:"name"`
	Alias     string  `json:"alias,omitempty"`
	Type      int     `json:"type"`
	SpeedMbps int64   `json:"speedMbps"`
	MAC       string  `json:"mac,omitempty"`
	Admin     string  `json:"admin"`
	Oper      string  `json:"oper"`
	InOctets  uint64  `json:"inOctets"`
	OutOctets uint64  `json:"outOctets"`
	InErrors  uint64  `json:"inErrors"`
	OutErrors uint64  `json:"outErrors"`
	InBps     float64 `json:"inBps"`
	OutBps    float64 `json:"outBps"`
	Physical  bool    `json:"physical"`
}

var ifStatus = map[int64]string{1: "up", 2: "down", 3: "testing", 4: "unknown", 5: "dormant", 6: "notPresent", 7: "lowerLayerDown"}

// ethernetCsmacd, iso88023, fastEther, fastEtherFX, gigabitEthernet, ieee80211
var physicalTypes = map[int]bool{6: true, 7: true, 62: true, 69: true, 117: true, 71: true}

// Interfaces reads ifTable and ifXTable.
func Interfaces(g *gosnmp.GoSNMP) ([]Iface, error) {
	rows, err := TableWalk(g, oidIfTable)
	if err != nil {
		return nil, err
	}
	xrows, _ := TableWalk(g, oidIfXTable) // optional on old agents
	var out []Iface
	for _, idx := range SortedIndexes(rows) {
		r, x := rows[idx], xrows[idx]
		n, _ := strconv.Atoi(idx)
		f := Iface{
			Index:     n,
			Name:      Str(x[1]),
			Alias:     Str(x[18]),
			Type:      int(Int(r[3])),
			SpeedMbps: Int(x[15]),
			Admin:     ifStatus[Int(r[7])],
			Oper:      ifStatus[Int(r[8])],
			InErrors:  Uint(r[14]),
			OutErrors: Uint(r[20]),
		}
		if b, ok := r[6].Value.([]byte); ok {
			f.MAC = MAC(b)
		}
		if f.Name == "" {
			f.Name = Str(r[2])
		}
		if f.SpeedMbps == 0 {
			f.SpeedMbps = Int(r[5]) / 1_000_000
		}
		if _, ok := x[6]; ok {
			f.InOctets, f.OutOctets = Uint(x[6]), Uint(x[10])
		} else {
			f.InOctets, f.OutOctets = Uint(r[10]), Uint(r[16])
		}
		f.Physical = physicalTypes[f.Type]
		out = append(out, f)
	}
	return out, nil
}

// CPU returns average processor load in percent, or -1.
func CPU(g *gosnmp.GoSNMP) float64 {
	for _, oid := range []string{oidHrProcessorLoad, oidCiscoCPU5min} {
		pdus, err := Walk(g, oid)
		if err != nil || len(pdus) == 0 {
			continue
		}
		var sum int64
		for _, v := range pdus {
			sum += Int(v)
		}
		return float64(sum) / float64(len(pdus))
	}
	return -1
}

// Memory returns RAM utilisation in percent, or -1.
func Memory(g *gosnmp.GoSNMP) float64 {
	if rows, err := TableWalk(g, oidHrStorageTable); err == nil {
		for _, r := range rows {
			if strings.TrimPrefix(Str(r[2]), ".") == oidHrStorageRAM && Int(r[5]) > 0 {
				return float64(Int(r[6])) * 100 / float64(Int(r[5]))
			}
		}
	}
	if rows, err := TableWalk(g, oidCiscoMemPool); err == nil {
		if r, ok := rows["1"]; ok {
			used, free := Int(r[5]), Int(r[6])
			if used+free > 0 {
				return float64(used) * 100 / float64(used+free)
			}
		}
	}
	return -1
}

// Sensor is an environmental reading.
type Sensor struct {
	Kind  string `json:"kind"`
	Name  string `json:"name"`
	Value string `json:"value,omitempty"`
	State string `json:"state"`
}

var envState = map[int64]string{1: "normal", 2: "warning", 3: "critical", 4: "shutdown", 5: "notPresent", 6: "notFunctioning"}

// CiscoSensors reads CISCO-ENVMON-MIB temperature, fan and power tables.
func CiscoSensors(g *gosnmp.GoSNMP) []Sensor {
	var out []Sensor
	if rows, err := TableWalk(g, oidCiscoEnvTemp); err == nil {
		for _, i := range SortedIndexes(rows) {
			r := rows[i]
			out = append(out, Sensor{"temperature", Str(r[2]), strconv.FormatInt(Int(r[3]), 10) + " °C", envState[Int(r[6])]})
		}
	}
	for kind, oid := range map[string]string{"fan": oidCiscoEnvFan, "power": oidCiscoEnvPSU} {
		if rows, err := TableWalk(g, oid); err == nil {
			for _, i := range SortedIndexes(rows) {
				r := rows[i]
				out = append(out, Sensor{Kind: kind, Name: Str(r[2]), State: envState[Int(r[3])]})
			}
		}
	}
	return out
}

// Supply is a printer consumable (toner, drum, waste box...).
type Supply struct {
	Name     string  `json:"name"`
	Color    string  `json:"color,omitempty"`
	Kind     string  `json:"kind"`
	Level    int64   `json:"level"`
	Max      int64   `json:"max"`
	Pct      float64 `json:"pct"` // -1 when unknown
	State    string  `json:"state"`
	DaysLeft float64 `json:"daysLeft"` // forecast, -1 when unknown
}

// Tray is a paper input.
type Tray struct {
	Name  string  `json:"name"`
	Level int64   `json:"level"`
	Max   int64   `json:"max"`
	Pct   float64 `json:"pct"`
	State string  `json:"state"`
}

// Printer is everything the Printer MIB tells us.
type Printer struct {
	Status   string   `json:"status"`
	Errors   []string `json:"errors,omitempty"`
	Display  string   `json:"display,omitempty"`
	Pages    int64    `json:"pages"`
	Serial   string   `json:"serial,omitempty"`
	Model    string   `json:"model,omitempty"`
	Supplies []Supply `json:"supplies"`
	Trays    []Tray   `json:"trays"`
	Alerts   []string `json:"alerts,omitempty"`
}

var printerStatus = map[int64]string{1: "other", 2: "unknown", 3: "idle", 4: "printing", 5: "warmup"}

var supplyKinds = map[int64]string{3: "toner", 4: "waste toner", 5: "ink", 6: "ink", 7: "ribbon", 8: "waste ink",
	9: "drum", 10: "developer", 11: "fuser oil", 15: "fuser", 20: "transfer unit", 21: "toner", 32: "staples"}

// Level renders a Printer MIB level/capacity pair, including the special
// values -1 (other), -2 (unknown) and -3 (some remaining).
func Level(level, max int64) (pct float64, state string) {
	switch {
	case level == -3:
		return -1, "some remaining"
	case level == -2:
		return -1, "unknown"
	case level < 0:
		return -1, "other"
	case level == 0:
		return 0, "empty"
	case max > 0:
		return float64(level) * 100 / float64(max), "ok"
	}
	return -1, "ok"
}

// devRows keeps rows whose index starts with dev and strips that prefix.
func devRows(rows map[string]Row, dev string) map[string]Row {
	out := map[string]Row{}
	for k, r := range rows {
		if rest, ok := strings.CutPrefix(k, dev+"."); ok {
			out[rest] = r
		}
	}
	return out
}

// GetPrinter reads status, counters, supplies and trays for device dev.
func GetPrinter(g *gosnmp.GoSNMP, dev string) Printer {
	p := Printer{Supplies: []Supply{}, Trays: []Tray{}}
	m, _ := Get(g, oidHrPrinterStatus+"."+dev, oidHrPrinterErrors+"."+dev, oidHrDeviceDescr+"."+dev,
		oidHrDeviceStatus+"."+dev, oidPrtSerial+"."+dev, oidPrtLifeCount+"."+dev+".1")
	p.Status = printerStatus[Int(m[oidHrPrinterStatus+"."+dev])]
	switch Int(m[oidHrDeviceStatus+"."+dev]) {
	case 3:
		p.Status = "warning"
	case 5:
		p.Status = "down"
	}
	if b, ok := m[oidHrPrinterErrors+"."+dev].Value.([]byte); ok {
		p.Errors = PrinterErrors(b)
	}
	p.Model = Str(m[oidHrDeviceDescr+"."+dev])
	p.Serial = Str(m[oidPrtSerial+"."+dev])
	p.Pages = Int(m[oidPrtLifeCount+"."+dev+".1"])

	colors := map[string]string{}
	if rows, err := TableWalk(g, oidPrtColorants); err == nil {
		for i, r := range devRows(rows, dev) {
			colors[i] = Str(r[4])
		}
	}
	if rows, err := TableWalk(g, oidPrtSupplies); err == nil {
		rows = devRows(rows, dev)
		for _, i := range SortedIndexes(rows) {
			r := rows[i]
			s := Supply{Name: Str(r[6]), Kind: supplyKinds[Int(r[5])], Level: Int(r[9]), Max: Int(r[8]), DaysLeft: -1}
			if s.Kind == "" {
				s.Kind = "other"
			}
			if c := strconv.FormatInt(Int(r[3]), 10); c != "0" {
				s.Color = colors[c]
			}
			if s.Name == "" {
				s.Name = "Supply " + i
			}
			s.Pct, s.State = Level(s.Level, s.Max)
			p.Supplies = append(p.Supplies, s)
		}
	}
	if rows, err := TableWalk(g, oidPrtInputs); err == nil {
		rows = devRows(rows, dev)
		for _, i := range SortedIndexes(rows) {
			r := rows[i]
			t := Tray{Name: Str(r[13]), Level: Int(r[10]), Max: Int(r[9])}
			if t.Name == "" {
				t.Name = Str(r[18])
			}
			if t.Name == "" {
				t.Name = "Tray " + i
			}
			t.Pct, t.State = Level(t.Level, t.Max)
			p.Trays = append(p.Trays, t)
		}
	}
	if pdus, err := Walk(g, oidPrtDisplay); err == nil {
		var lines []string
		for _, v := range pdus {
			if s := Str(v); s != "" {
				lines = append(lines, s)
			}
		}
		p.Display = strings.Join(lines, " | ")
	}
	if pdus, err := Walk(g, oidPrtAlertDescr); err == nil {
		for _, v := range pdus {
			if s := Str(v); s != "" {
				p.Alerts = append(p.Alerts, s)
			}
		}
	}
	return p
}

// Neighbor is a device seen on a local port via LLDP or CDP.
type Neighbor struct {
	Proto      string `json:"proto"`
	LocalPort  string `json:"localPort"`
	RemoteName string `json:"remoteName"`
	RemoteIP   string `json:"remoteIp,omitempty"`
	RemotePort string `json:"remotePort"`
	Platform   string `json:"platform,omitempty"`
}

func printable(b []byte) bool {
	for _, c := range b {
		if c < 0x20 || c > 0x7e {
			return false
		}
	}
	return len(b) > 0
}

// idString renders an LLDP chassis/port id: text when printable, MAC otherwise.
func idString(v gosnmp.SnmpPDU) string {
	b, _ := v.Value.([]byte)
	if printable(b) {
		return string(b)
	}
	return MAC(b)
}

// Neighbors reads the LLDP and CDP neighbour tables. ifNames maps ifIndex
// to interface name for CDP local ports.
func Neighbors(g *gosnmp.GoSNMP, ifNames map[int]string) []Neighbor {
	var out []Neighbor

	if rem, err := TableWalk(g, oidLldpRem); err == nil && len(rem) > 0 {
		loc, _ := TableWalk(g, oidLldpLocPort)
		addrs := map[string]string{} // "timeMark.local.rem" -> ipv4
		if pdus, err := Walk(g, oidLldpRemManAddr); err == nil {
			for _, v := range pdus {
				rest, _ := strings.CutPrefix(v.Name, oidLldpRemManAddr+".")
				p := strings.Split(rest, ".")
				// col.timeMark.localPort.remIndex.addrSubtype(1=ipv4).addrLen(4).a.b.c.d
				if len(p) >= 10 && p[4] == "1" && p[5] == "4" {
					addrs[strings.Join(p[1:4], ".")] = strings.Join(p[6:10], ".")
				}
			}
		}
		for _, idx := range SortedIndexes(rem) {
			r := rem[idx]
			p := strings.Split(idx, ".")
			if len(p) != 3 {
				continue
			}
			n := Neighbor{Proto: "LLDP", RemoteName: Str(r[9]), RemotePort: idString(r[7]), RemoteIP: addrs[idx]}
			if n.RemoteName == "" {
				n.RemoteName = idString(r[5])
			}
			if d := Str(r[8]); d != "" && n.RemotePort == "" {
				n.RemotePort = d
			}
			if l, ok := loc[p[1]]; ok {
				n.LocalPort = idString(l[3])
				if n.LocalPort == "" || !printable([]byte(n.LocalPort)) {
					n.LocalPort = Str(l[4])
				}
			}
			if n.LocalPort == "" {
				n.LocalPort = "port " + p[1]
			}
			n.Platform = firstLine(Str(r[10]))
			out = append(out, n)
		}
	}

	if rows, err := TableWalk(g, oidCdpCache); err == nil {
		for _, idx := range SortedIndexes(rows) {
			r := rows[idx]
			ifIndex, _, _ := strings.Cut(idx, ".")
			n := Neighbor{Proto: "CDP", RemoteName: Str(r[6]), RemotePort: Str(r[7]), Platform: Str(r[8])}
			if b, ok := r[4].Value.([]byte); ok && len(b) == 4 {
				n.RemoteIP = net.IP(b).String()
			}
			i, _ := strconv.Atoi(ifIndex)
			n.LocalPort = ifNames[i]
			if n.LocalPort == "" {
				n.LocalPort = "ifIndex " + ifIndex
			}
			if n.RemoteName != "" {
				out = append(out, n)
			}
		}
	}
	return out
}

func firstLine(s string) string {
	s, _, _ = strings.Cut(s, "\n")
	if len(s) > 80 {
		s = s[:80]
	}
	return strings.TrimSpace(s)
}

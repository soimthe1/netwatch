package engine

import (
	"math"
	"net"
	"path/filepath"
	"strconv"
	"testing"

	"github.com/soimthe1/netwatch/internal/snmp"
	"github.com/soimthe1/netwatch/internal/store"
)

func TestExpandRange(t *testing.T) {
	for in, want := range map[string][3]string{ // first, last, count
		"192.168.1.0/24":      {"192.168.1.1", "192.168.1.254", "254"},
		"10.0.0.0/31":         {"10.0.0.0", "10.0.0.1", "2"},
		"10.0.0.7":            {"10.0.0.7", "10.0.0.7", "1"},
		"10.0.0.10-10.0.0.12": {"10.0.0.10", "10.0.0.12", "3"},
		"10.0.0.250-10.0.1.2": {"10.0.0.250", "10.0.1.2", "9"},
		" 10.0.0.10 - 20 ":    {"10.0.0.10", "10.0.0.20", "11"},
	} {
		ips, err := ExpandRange(in)
		if err != nil {
			t.Fatalf("%q: %v", in, err)
		}
		if ips[0] != want[0] || ips[len(ips)-1] != want[1] || strconv.Itoa(len(ips)) != want[2] {
			t.Errorf("%q: got %s..%s (%d)", in, ips[0], ips[len(ips)-1], len(ips))
		}
	}
	for _, in := range []string{"10.0.0.0/8", "nope", "10.0.0.20-10", "10.0.0.1-300", "::1/128"} {
		if _, err := ExpandRange(in); err == nil {
			t.Errorf("%q should fail", in)
		}
	}
}

func TestParsePing(t *testing.T) {
	cases := []struct {
		out  string
		exit bool
		ok   bool
		ms   float64
	}{
		{"Reply from 10.0.0.1: bytes=32 time=3ms TTL=64", true, true, 3},
		{"Reply from 10.0.0.1: bytes=32 time<1ms TTL=128", true, true, 0.5},
		{"64 bytes from 10.0.0.1: icmp_seq=1 ttl=64 time=0.045 ms", true, true, 0.045},
		{"Antwort von 10.0.0.1: Bytes=32 Zeit=12ms TTL=255", true, true, 12},
		{"Reply from 10.0.0.9: Destination host unreachable.", true, false, -1},
		{"Request timed out.", false, false, -1},
	}
	for _, c := range cases {
		ok, ms := parsePing(c.out, c.exit)
		if ok != c.ok || math.Abs(ms-c.ms) > 1e-9 {
			t.Errorf("%q: got %v %v", c.out, ok, ms)
		}
	}
}

func TestParseArp(t *testing.T) {
	out := `Interface: 10.0.0.5 --- 0x7
  10.0.0.1              00-1a-2b-3c-4d-5e     dynamic
  10.0.0.255            ff-ff-ff-ff-ff-ff     static
? (10.0.0.9) at 0:1a:2b:3:4d:5e on en0 ifscope [ethernet]`
	m := parseArp(out)
	if m["10.0.0.1"] != "00:1a:2b:3c:4d:5e" || m["10.0.0.9"] != "00:1a:2b:03:4d:5e" || len(m) != 2 {
		t.Fatalf("got %v", m)
	}
}

func TestDaysLeft(t *testing.T) {
	day := int64(86400)
	// 60% falling 2%/day for 5 days -> 50% now, 25 days left
	var pts []Point
	for i := int64(0); i <= 5; i++ {
		pts = append(pts, Point{i * day, 60 - float64(2*i)})
	}
	if d := DaysLeft(pts); math.Abs(d-25) > 0.01 {
		t.Errorf("linear: %v", d)
	}
	// refill resets the window
	withRefill := append([]Point{{-10 * day, 5}, {-9 * day, 3}}, pts...)
	if d := DaysLeft(withRefill); math.Abs(d-25) > 0.01 {
		t.Errorf("after refill: %v", d)
	}
	if DaysLeft(pts[:2]) != -1 || DaysLeft([]Point{{0, 50}, {day, 50}, {2 * day, 50}}) != -1 {
		t.Error("too few points or flat usage should be unknown")
	}
}

func TestEvaluate(t *testing.T) {
	cfg := DefaultConfig()
	d := &store.Device{ID: 1, Status: "down", CPU: 99}
	a, kinds := Evaluate(d, cfg)
	if len(a) != 1 || a[0].Kind != "down" || len(kinds) != 1 {
		t.Fatalf("down device: %v %v", a, kinds)
	}
	d.Status = "up"
	d.Details.Printer = &snmp.Printer{
		Supplies: []snmp.Supply{{Name: "Black", State: "low", Pct: 9, DaysLeft: -1}, {Name: "Cyan", State: "ok", Pct: 40, DaysLeft: 3}},
		Errors:   []string{"jammed", "low toner"},
	}
	a, _ = Evaluate(d, cfg)
	got := map[string]string{}
	for _, x := range a {
		got[x.Kind+"|"+x.Key] = x.Severity
	}
	want := map[string]string{"cpu|": "warning", "supply|Black": "warning", "forecast|Cyan": "info", "printer|jammed": "critical"}
	if len(got) != len(want) {
		t.Fatalf("got %v", got)
	}
	for k, v := range want {
		if got[k] != v {
			t.Errorf("%s: got %q want %q", k, got[k], v)
		}
	}
}

func TestBuildTopology(t *testing.T) {
	devs := []*store.Device{
		{ID: 1, IP: "10.0.0.1", Name: "core", SysName: "core.example.com",
			Details: store.Details{Neighbors: []snmp.Neighbor{
				{Proto: "LLDP", LocalPort: "Gi1/0/1", RemoteName: "access1", RemotePort: "Gi0/48"},
				{Proto: "CDP", LocalPort: "Gi1/0/2", RemoteName: "phone-xyz", RemotePort: "Port 1"},
			}}},
		{ID: 2, IP: "10.0.0.2", Name: "access1",
			Details: store.Details{Neighbors: []snmp.Neighbor{
				{Proto: "LLDP", LocalPort: "Gi0/48", RemoteName: "core.example.com", RemoteIP: "10.0.0.1", RemotePort: "Gi1/0/1"},
			}}},
	}
	topo := BuildTopology(devs)
	if len(topo.Edges) != 2 { // core<->access1 reported twice counts once, plus the phone
		t.Fatalf("edges = %+v", topo.Edges)
	}
	if len(topo.Nodes) != 3 || topo.Nodes[0].Type != "unmanaged" {
		t.Fatalf("nodes = %+v", topo.Nodes)
	}
}

func TestAlertLifecycle(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	e := New(st)
	d := &store.Device{IP: "10.0.0.1", Name: "p1", Status: "up", Details: store.Details{Printer: &snmp.Printer{
		Supplies: []snmp.Supply{{Name: "Black", State: "empty", DaysLeft: -1}}}}}
	if err := st.SaveDevice(d); err != nil {
		t.Fatal(err)
	}
	cfg := DefaultConfig()
	for range 2 { // second sync must not duplicate
		if err := e.syncAlerts(d, cfg); err != nil {
			t.Fatal(err)
		}
	}
	if open, _ := st.OpenAlerts(d.ID); len(open) != 1 || open[0].Severity != "critical" {
		t.Fatalf("open = %+v", open)
	}
	d.Status = "down" // supply alert stays open while the device is unreachable
	_ = e.syncAlerts(d, cfg)
	if open, _ := st.OpenAlerts(d.ID); len(open) != 2 {
		t.Fatalf("while down = %+v", open)
	}
	d.Status = "up"
	d.Details.Printer.Supplies[0] = snmp.Supply{Name: "Black", State: "ok", Pct: 100, DaysLeft: -1}
	_ = e.syncAlerts(d, cfg)
	if open, _ := st.OpenAlerts(d.ID); len(open) != 0 {
		t.Fatalf("after recovery = %+v", open)
	}
}

func TestSuggestSubnet(t *testing.T) {
	cases := []struct {
		iface, cidr, want string
	}{
		{"Ethernet", "50.50.229.132/24", "50.50.229.0/24"},
		{"Wi-Fi", "10.1.20.7/20", "10.1.20.0/24"},          // big networks narrowed to own /24
		{"Ethernet 2", "192.168.5.9/26", "192.168.5.0/26"}, // small ones kept
		{"vEthernet (WSL)", "172.23.224.1/20", ""},
		{"Ethernet", "169.254.3.4/16", ""},
		{"Ethernet", "10.0.0.1/32", ""},
	}
	for _, c := range cases {
		ip, ipn, _ := net.ParseCIDR(c.cidr)
		ipn.IP = ip
		s, ok := suggestSubnet(c.iface, ipn)
		if got := map[bool]string{true: s.CIDR}[ok]; got != c.want {
			t.Errorf("%s %s: got %q want %q", c.iface, c.cidr, got, c.want)
		}
	}
}

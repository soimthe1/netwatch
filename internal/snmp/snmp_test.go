package snmp

import (
	"slices"
	"testing"

	"github.com/gosnmp/gosnmp"
)

func TestTableAndOrder(t *testing.T) {
	base := ".1.3.6.1.2.1.43.8.2.1"
	rows := Table([]gosnmp.SnmpPDU{
		{Name: base + ".13.1.10", Value: []byte("Tray 10")},
		{Name: base + ".13.1.2", Value: []byte("Tray 2")},
		{Name: base + ".22.1.2", Value: []byte("white")}, // column 22 must not clobber 2 or 13
		{Name: ".1.3.6.1.2.1.43.8.2.10.1", Value: 1},     // different table, same prefix text
	}, base)
	if got := SortedIndexes(rows); !slices.Equal(got, []string{"1.2", "1.10"}) {
		t.Fatalf("indexes = %v", got)
	}
	if Str(rows["1.2"][13]) != "Tray 2" || Str(rows["1.2"][22]) != "white" {
		t.Fatalf("row = %v", rows["1.2"])
	}
	if d := devRows(rows, "1"); len(d) != 2 || Str(d["10"][13]) != "Tray 10" {
		t.Fatalf("devRows = %v", d)
	}
}

func TestDecode(t *testing.T) {
	if Str(gosnmp.SnmpPDU{Value: []byte("HP LaserJet\x00\x00 ")}) != "HP LaserJet" {
		t.Error("Str should trim NULs and spaces")
	}
	if Int(gosnmp.SnmpPDU{Value: uint(54321)}) != 54321 || Int(gosnmp.SnmpPDU{Value: -3}) != -3 {
		t.Error("Int should decode uint and negative int")
	}
	if !Missing(gosnmp.SnmpPDU{Type: gosnmp.NoSuchInstance}) {
		t.Error("NoSuchInstance is missing")
	}
}

func TestLevel(t *testing.T) {
	for _, c := range []struct {
		level, max int64
		pct        float64
		state      string
	}{
		{-3, 100, -1, "some remaining"}, {-2, 100, -1, "unknown"}, {-1, 100, -1, "other"},
		{0, 100, 0, "empty"}, {80, 100, 80, "ok"}, {5, -2, -1, "ok"},
	} {
		if p, s := Level(c.level, c.max); p != c.pct || s != c.state {
			t.Errorf("Level(%d,%d) = %v,%q", c.level, c.max, p, s)
		}
	}
}

func TestPrinterErrors(t *testing.T) {
	// first byte 0b01001000 = no paper + door open; second byte 0b00001000 = output full (bit 12)
	got := PrinterErrors([]byte{0x48, 0x08})
	if !slices.Equal(got, []string{"no paper", "door open", "output full"}) {
		t.Fatalf("got %v", got)
	}
	if PrinterErrors(nil) != nil {
		t.Error("empty input should give no errors")
	}
}

func TestClassify(t *testing.T) {
	cases := []struct {
		descr, oid string
		services   int64
		printer    bool
		want       string
	}{
		{"anything", "1.3.6.1.4.1.11.2.3.9.1", 72, true, TypePrinter},
		{"Cisco IOS Software, C2960X Software (C2960X-UNIVERSALK9-M)", "1.3.6.1.4.1.9.1.1208", 2, false, TypeSwitch},
		{"Cisco IOS Software, ISR4300 Software, router", "1.3.6.1.4.1.9.1.1861", 78, false, TypeRouter},
		{"FortiGate-100F v7.2", "1.3.6.1.4.1.12356.101.1.1", 78, false, TypeFirewall},
		{"Linux nas01 4.4.302+", "1.3.6.1.4.1.6574.1", 76, false, TypeStorage},
		{"Hardware: Intel64 - Software: Windows Version 10.0", "1.3.6.1.4.1.311.1.1.3.1.3", 76, false, TypeServer},
		{"Linux UAP-AC-Pro 4.4", "1.3.6.1.4.1.41112.1.6", 2, false, TypeSwitch}, // UniFi reports bridge services; user can lock type
		{"Smart-UPS 1500", "1.3.6.1.4.1.318.1.3.27", 72, false, TypeUPS},
		{"some box", "", 0, false, TypeNetwork},
	}
	for _, c := range cases {
		if got := Classify(c.descr, c.oid, c.services, c.printer); got != c.want {
			t.Errorf("Classify(%q) = %s, want %s", c.descr, got, c.want)
		}
	}
	if Vendor(".1.3.6.1.4.1.9.1.1208") != "Cisco" || Vendor("1.3.6.1.2.1") != "" {
		t.Error("Vendor lookup")
	}
}

func TestCredentialValidate(t *testing.T) {
	ok := []Credential{{Version: "2c", Community: "public"}, {Version: "3", User: "u", AuthProto: "SHA256", PrivProto: "AES"}}
	bad := []Credential{{Version: "2c"}, {Version: "3"}, {Version: "3", User: "u", PrivProto: "AES"}, {Version: "4"}}
	for _, c := range ok {
		if err := c.Validate(); err != nil {
			t.Errorf("%+v: %v", c, err)
		}
	}
	for _, c := range bad {
		if c.Validate() == nil {
			t.Errorf("%+v should fail", c)
		}
	}
}

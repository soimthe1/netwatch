package snmp

import (
	"fmt"
	"net"
	"strings"
)

// Device types shown in the UI.
const (
	TypePrinter  = "printer"
	TypeSwitch   = "switch"
	TypeRouter   = "router"
	TypeFirewall = "firewall"
	TypeAP       = "access-point"
	TypePhone    = "phone"
	TypeUPS      = "ups"
	TypeServer   = "server"
	TypeStorage  = "storage"
	TypeCamera   = "camera"
	TypeNetwork  = "network" // SNMP device we could not narrow down
	TypeHost     = "host"    // answers ping only
)

var Types = []string{TypePrinter, TypeSwitch, TypeRouter, TypeFirewall, TypeAP, TypePhone,
	TypeUPS, TypeServer, TypeStorage, TypeCamera, TypeNetwork, TypeHost}

// vendors maps IANA enterprise numbers (sysObjectID .1.3.6.1.4.1.<n>) to names.
var vendors = map[string]string{
	"9": "Cisco", "11": "HP", "43": "3Com", "171": "D-Link", "232": "HPE", "236": "Samsung",
	"253": "Xerox", "311": "Microsoft", "318": "APC", "367": "Ricoh", "534": "Eaton",
	"641": "Lexmark", "674": "Dell", "1248": "Epson", "1347": "Kyocera", "1588": "Brocade",
	"1602": "Canon", "1916": "Extreme", "1991": "Brocade", "2001": "OKI", "2011": "Huawei",
	"2272": "Nortel", "2435": "Brother", "2620": "Check Point", "2636": "Juniper",
	"3375": "F5", "4526": "Netgear", "5624": "Extreme", "6027": "Dell Force10",
	"6486": "Alcatel-Lucent", "6527": "Nokia", "6876": "VMware", "6889": "Avaya",
	"8072": "Net-SNMP", "8741": "SonicWall", "10002": "Ubiquiti", "11863": "TP-Link",
	"12356": "Fortinet", "13885": "Polycom", "14179": "Cisco WLC", "14823": "Aruba",
	"14988": "MikroTik", "17713": "Cambium", "18334": "Konica Minolta", "24681": "QNAP",
	"25053": "Ruckus", "25461": "Palo Alto", "25506": "H3C", "26866": "Gigamon",
	"30065": "Arista", "37459": "Yealink", "39165": "Hikvision", "41112": "Ubiquiti",
	"42397": "Grandstream", "6574": "Synology", "47196": "Juniper Mist", "50536": "Dahua",
}

var firewallVendors = map[string]bool{"Fortinet": true, "Palo Alto": true, "Check Point": true, "SonicWall": true}
var printerVendors = map[string]bool{"Xerox": true, "Ricoh": true, "Lexmark": true, "Epson": true, "Kyocera": true,
	"Canon": true, "OKI": true, "Brother": true, "Konica Minolta": true}
var phoneVendors = map[string]bool{"Polycom": true, "Yealink": true, "Grandstream": true, "Avaya": true}
var upsVendors = map[string]bool{"APC": true, "Eaton": true}
var storageVendors = map[string]bool{"Synology": true, "QNAP": true}
var cameraVendors = map[string]bool{"Hikvision": true, "Dahua": true}
var apVendors = map[string]bool{"Ruckus": true, "Cambium": true, "Juniper Mist": true}

// Vendor resolves a sysObjectID to a vendor name, or "".
func Vendor(sysObjectID string) string {
	rest, ok := strings.CutPrefix(strings.TrimPrefix(sysObjectID, "."), "1.3.6.1.4.1.")
	if !ok {
		return ""
	}
	n, _, _ := strings.Cut(rest, ".")
	return vendors[n]
}

// Classify guesses a device type from system MIB facts. isPrinter means
// the agent implements the Printer MIB, which is decisive.
func Classify(sysDescr, sysObjectID string, sysServices int64, isPrinter bool) string {
	if isPrinter {
		return TypePrinter
	}
	d := strings.ToLower(sysDescr)
	v := Vendor(sysObjectID)
	has := func(words ...string) bool {
		for _, w := range words {
			if strings.Contains(d, w) {
				return true
			}
		}
		return false
	}
	switch {
	case firewallVendors[v] || has("firewall", "fortigate", "adaptive security appliance", "pfsense", "opnsense", "sophos", "palo alto"):
		return TypeFirewall
	case printerVendors[v] || has("printer", "laserjet", "officejet", "deskjet", "imagerunner", "bizhub", "workcentre", "mfp"):
		return TypePrinter
	case phoneVendors[v] || has("ip phone", "voip", "sip phone"):
		return TypePhone
	case upsVendors[v] || has("ups ", "smart-ups", "uninterruptible"):
		return TypeUPS
	case storageVendors[v] || has(" nas", "nas ", "storage", "netapp"):
		return TypeStorage
	case cameraVendors[v] || has("camera", "ipcam", "nvr"):
		return TypeCamera
	case apVendors[v] || v == "Cisco WLC" || has("access point", "unifi ap", "aironet", "wireless lan"):
		return TypeAP
	case (v == "" || v == "Net-SNMP" || v == "Microsoft" || v == "VMware") && has("windows", "linux", "freebsd", "esxi", "darwin") && !has("cisco", "junos", "routeros"):
		return TypeServer
	}
	// sysServices bit 2 (value 2) = datalink/bridge, bit 3 (value 4) = internet/router.
	switch {
	case sysServices&4 != 0 && (has("router", "isr", "asr", "routeros", "edgeos") || sysServices&2 == 0):
		return TypeRouter
	case sysServices&2 != 0 || has("switch", "catalyst", "procurve", "aruba", "nexus", "junos", "powerconnect"):
		return TypeSwitch
	case has("router", "routeros", "ios xr", "ios-xe", "cisco ios"):
		return TypeRouter
	}
	return TypeNetwork
}

// hrPrinterDetectedErrorState bits, most significant bit of the first byte first (RFC 3805).
var printerErrorBits = []string{
	"low paper", "no paper", "low toner", "no toner", "door open", "jammed", "offline", "service requested",
	"input tray missing", "output tray missing", "marker supply missing", "output near full",
	"output full", "input tray empty", "overdue preventive maintenance",
}

// PrinterErrors decodes hrPrinterDetectedErrorState into readable conditions.
func PrinterErrors(b []byte) []string {
	var out []string
	for i, name := range printerErrorBits {
		if i/8 < len(b) && b[i/8]&(0x80>>(i%8)) != 0 {
			out = append(out, name)
		}
	}
	return out
}

// MAC formats a 6-byte hardware address; anything else yields "".
func MAC(b []byte) string {
	if len(b) != 6 {
		return ""
	}
	return net.HardwareAddr(b).String()
}

// Duration renders seconds as "3d 4h 12m".
func Duration(sec int64) string {
	if sec <= 0 {
		return ""
	}
	d, h, m := sec/86400, sec%86400/3600, sec%3600/60
	switch {
	case d > 0:
		return fmt.Sprintf("%dd %dh %dm", d, h, m)
	case h > 0:
		return fmt.Sprintf("%dh %dm", h, m)
	}
	return fmt.Sprintf("%dm", m)
}

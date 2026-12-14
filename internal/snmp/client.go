// Package snmp wraps gosnmp with credential handling, value decoding and
// table helpers shared by discovery and polling.
package snmp

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/gosnmp/gosnmp"
)

// Credential is one SNMP access profile. Discovery tries them in order.
type Credential struct {
	ID        int64  `json:"id"`
	Name      string `json:"name"`
	Version   string `json:"version"` // "1", "2c" or "3"
	Community string `json:"community,omitempty"`
	User      string `json:"user,omitempty"`
	AuthProto string `json:"authProto,omitempty"` // MD5 SHA SHA224 SHA256 SHA384 SHA512
	AuthPass  string `json:"authPass,omitempty"`
	PrivProto string `json:"privProto,omitempty"` // DES AES AES192 AES256 AES192C AES256C
	PrivPass  string `json:"privPass,omitempty"`
}

var authProtos = map[string]gosnmp.SnmpV3AuthProtocol{
	"MD5": gosnmp.MD5, "SHA": gosnmp.SHA, "SHA224": gosnmp.SHA224,
	"SHA256": gosnmp.SHA256, "SHA384": gosnmp.SHA384, "SHA512": gosnmp.SHA512,
}

var privProtos = map[string]gosnmp.SnmpV3PrivProtocol{
	"DES": gosnmp.DES, "AES": gosnmp.AES, "AES192": gosnmp.AES192,
	"AES256": gosnmp.AES256, "AES192C": gosnmp.AES192C, "AES256C": gosnmp.AES256C,
}

// Validate checks a credential before it is saved.
func (c Credential) Validate() error {
	switch c.Version {
	case "1", "2c":
		if c.Community == "" {
			return fmt.Errorf("community is required")
		}
	case "3":
		if c.User == "" {
			return fmt.Errorf("user is required")
		}
		if c.AuthProto != "" {
			if _, ok := authProtos[c.AuthProto]; !ok {
				return fmt.Errorf("unknown auth protocol %q", c.AuthProto)
			}
		}
		if c.PrivProto != "" {
			if _, ok := privProtos[c.PrivProto]; !ok {
				return fmt.Errorf("unknown privacy protocol %q", c.PrivProto)
			}
			if c.AuthProto == "" {
				return fmt.Errorf("privacy requires an auth protocol")
			}
		}
	default:
		return fmt.Errorf("version must be 1, 2c or 3")
	}
	return nil
}

// Dial opens a UDP session to ip using credential c.
func Dial(ip string, c Credential, timeout time.Duration, retries int) (*gosnmp.GoSNMP, error) {
	g := &gosnmp.GoSNMP{
		Target:         ip,
		Port:           161,
		Timeout:        timeout,
		Retries:        retries,
		MaxOids:        gosnmp.MaxOids,
		MaxRepetitions: 25,
	}
	switch c.Version {
	case "1":
		g.Version, g.Community = gosnmp.Version1, c.Community
	case "3":
		g.Version = gosnmp.Version3
		g.SecurityModel = gosnmp.UserSecurityModel
		usm := &gosnmp.UsmSecurityParameters{UserName: c.User}
		g.MsgFlags = gosnmp.NoAuthNoPriv
		if c.AuthProto != "" {
			g.MsgFlags = gosnmp.AuthNoPriv
			usm.AuthenticationProtocol = authProtos[c.AuthProto]
			usm.AuthenticationPassphrase = c.AuthPass
		}
		if c.PrivProto != "" {
			g.MsgFlags = gosnmp.AuthPriv
			usm.PrivacyProtocol = privProtos[c.PrivProto]
			usm.PrivacyPassphrase = c.PrivPass
		}
		g.SecurityParameters = usm
	default:
		g.Version, g.Community = gosnmp.Version2c, c.Community
	}
	if err := g.Connect(); err != nil {
		return nil, err
	}
	return g, nil
}

// Walk walks a subtree, using GETBULK where the protocol allows it.
func Walk(g *gosnmp.GoSNMP, oid string) ([]gosnmp.SnmpPDU, error) {
	if g.Version == gosnmp.Version1 {
		return g.WalkAll(oid)
	}
	return g.BulkWalkAll(oid)
}

// Missing reports an absent or empty varbind.
func Missing(v gosnmp.SnmpPDU) bool {
	return v.Type == gosnmp.NoSuchObject || v.Type == gosnmp.NoSuchInstance ||
		v.Type == gosnmp.EndOfMibView || v.Type == gosnmp.Null || v.Value == nil
}

// Str decodes text values. gosnmp returns OctetString as []byte.
func Str(v gosnmp.SnmpPDU) string {
	switch val := v.Value.(type) {
	case []byte:
		return strings.TrimSpace(strings.TrimRight(string(val), "\x00 \t\r\n"))
	case string:
		return strings.TrimSpace(val)
	}
	return ""
}

// Int decodes Integer, Counter, Gauge and TimeTicks values alike.
func Int(v gosnmp.SnmpPDU) int64 {
	if v.Value == nil {
		return 0
	}
	return gosnmp.ToBigInt(v.Value).Int64()
}

// Uint decodes 64-bit counters without overflow.
func Uint(v gosnmp.SnmpPDU) uint64 {
	if v.Value == nil {
		return 0
	}
	return gosnmp.ToBigInt(v.Value).Uint64()
}

// Row is one table row keyed by column number.
type Row map[int]gosnmp.SnmpPDU

// Table groups walked PDUs under base into rows keyed by index
// (everything after the column number, e.g. "1.3" for a two-part index).
func Table(pdus []gosnmp.SnmpPDU, base string) map[string]Row {
	rows := map[string]Row{}
	for _, v := range pdus {
		rest, ok := strings.CutPrefix(v.Name, base+".")
		if !ok {
			continue
		}
		colStr, idx, ok := strings.Cut(rest, ".")
		if !ok {
			continue
		}
		col, err := strconv.Atoi(colStr)
		if err != nil {
			continue
		}
		if rows[idx] == nil {
			rows[idx] = Row{}
		}
		rows[idx][col] = v
	}
	return rows
}

// SortedIndexes returns table indexes in numeric OID order ("2" before "10").
func SortedIndexes(rows map[string]Row) []string {
	keys := make([]string, 0, len(rows))
	for k := range rows {
		keys = append(keys, k)
	}
	slices.SortFunc(keys, CompareOID)
	return keys
}

// CompareOID orders dotted numeric strings component by component.
func CompareOID(a, b string) int {
	as, bs := strings.Split(a, "."), strings.Split(b, ".")
	for i := 0; i < len(as) && i < len(bs); i++ {
		x, _ := strconv.Atoi(as[i])
		y, _ := strconv.Atoi(bs[i])
		if x != y {
			return x - y
		}
	}
	return len(as) - len(bs)
}

// TableWalk walks base and returns its rows.
func TableWalk(g *gosnmp.GoSNMP, base string) (map[string]Row, error) {
	pdus, err := Walk(g, base)
	if err != nil {
		return nil, err
	}
	return Table(pdus, base), nil
}

// Get fetches oids and returns them by name, skipping missing ones.
func Get(g *gosnmp.GoSNMP, oids ...string) (map[string]gosnmp.SnmpPDU, error) {
	out := map[string]gosnmp.SnmpPDU{}
	for chunk := range slices.Chunk(oids, 10) {
		res, err := g.Get(chunk)
		if err != nil {
			return out, err
		}
		for _, v := range res.Variables {
			if !Missing(v) {
				out[v.Name] = v
			}
		}
	}
	return out, nil
}

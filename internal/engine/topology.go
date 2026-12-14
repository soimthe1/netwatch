package engine

import (
	"strconv"
	"strings"

	"github.com/soimthe1/netwatch/internal/store"
)

// Node and Edge feed the vis-network graph.
type Node struct {
	ID     string `json:"id"`
	Label  string `json:"label"`
	Type   string `json:"type"`
	Status string `json:"status"`
	IP     string `json:"ip,omitempty"`
	Device int64  `json:"device,omitempty"` // 0 for neighbours we do not monitor
}

type Edge struct {
	From  string `json:"from"`
	To    string `json:"to"`
	Label string `json:"label"`
	Proto string `json:"proto"`
}

type Topology struct {
	Nodes []Node `json:"nodes"`
	Edges []Edge `json:"edges"`
}

func shortName(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	s, _, _ = strings.Cut(s, ".") // drop domain
	s, _, _ = strings.Cut(s, "(") // Cisco "SW1(FOC1234)"
	return s
}

// BuildTopology links devices through their LLDP/CDP neighbour tables.
// Neighbours that are not monitored appear as grey "unmanaged" nodes.
func BuildTopology(devs []*store.Device) Topology {
	byIP, byName := map[string]*store.Device{}, map[string]*store.Device{}
	for _, d := range devs {
		byIP[d.IP] = d
		for _, n := range []string{d.SysName, d.Name} {
			if n != "" {
				byName[shortName(n)] = d
			}
		}
	}
	id := func(d *store.Device) string { return strconv.FormatInt(d.ID, 10) }

	t := Topology{Nodes: []Node{}, Edges: []Edge{}}
	linked := map[string]bool{}
	external := map[string]bool{}
	seen := map[string]bool{}
	for _, d := range devs {
		for _, n := range d.Details.Neighbors {
			peer := byIP[n.RemoteIP]
			if peer == nil {
				peer = byName[shortName(n.RemoteName)]
			}
			var to string
			if peer != nil {
				if peer.ID == d.ID {
					continue
				}
				to = id(peer)
			} else {
				to = "ext:" + shortName(n.RemoteName)
				if !external[to] {
					external[to] = true
					t.Nodes = append(t.Nodes, Node{ID: to, Label: n.RemoteName, Type: "unmanaged", Status: "unknown", IP: n.RemoteIP})
				}
			}
			from := id(d)
			// One edge per pair of ports, whichever side reported it.
			a, b := from+"/"+n.LocalPort, to+"/"+n.RemotePort
			if a > b {
				a, b = b, a
			}
			if seen[a+"|"+b] {
				continue
			}
			seen[a+"|"+b] = true
			linked[from], linked[to] = true, true
			t.Edges = append(t.Edges, Edge{From: from, To: to, Label: n.LocalPort + " ↔ " + n.RemotePort, Proto: n.Proto})
		}
	}
	for _, d := range devs {
		t.Nodes = append(t.Nodes, Node{ID: id(d), Label: d.Name, Type: d.Type, Status: d.Status, IP: d.IP, Device: d.ID})
	}
	return t
}

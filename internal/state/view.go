package state

import (
	"crypto/rand"
	"encoding/hex"
	"net"
	"net/url"
	"strconv"
	"time"

	"github.com/codecube01/porthole/internal/links"
)

// NodeView is a node without its outbound JSON.
type NodeView struct {
	Name     string `json:"name"`
	Protocol string `json:"protocol"`
	Server   string `json:"server"`
	Port     int    `json:"port"`
}

// SourceView is the API-safe projection of a Source: no Raw, no outbounds.
type SourceView struct {
	ID           string     `json:"id"`
	Kind         string     `json:"kind"`
	Name         string     `json:"name"`
	Masked       string     `json:"masked"`
	RefreshHours int        `json:"refresh_hours"`
	UpdatedAt    time.Time  `json:"updated_at"`
	LastError    string     `json:"last_error"`
	Nodes        []NodeView `json:"nodes"`
}

func ViewSource(s Source) SourceView {
	v := SourceView{ID: s.ID, Kind: s.Kind, Name: s.Name, Masked: mask(s),
		RefreshHours: s.RefreshHours, UpdatedAt: s.UpdatedAt, LastError: s.LastError,
		Nodes: []NodeView{}}
	for _, n := range s.Nodes {
		v.Nodes = append(v.Nodes, NodeView{Name: n.Name, Protocol: n.Protocol, Server: n.Server, Port: n.Port})
	}
	return v
}

func mask(s Source) string {
	switch s.Kind {
	case "subscription":
		if u, err := url.Parse(s.Raw); err == nil && u.Scheme != "" && u.Host != "" {
			return u.Scheme + "://" + u.Host + "/…"
		}
		return "…"
	case "wireguard":
		if len(s.Nodes) > 0 {
			return "wireguard://…@" + hostPort(s.Nodes[0])
		}
		return "wireguard://…"
	default:
		// Never fall back to the raw host: for vmess:// and legacy ss:// it is
		// the base64 secret payload.
		scheme := "…"
		if u, err := url.Parse(s.Raw); err == nil && u.Scheme != "" {
			scheme = u.Scheme + "://…"
		}
		if len(s.Nodes) > 0 && scheme != "…" {
			return scheme + "@" + hostPort(s.Nodes[0])
		}
		return scheme
	}
}

func hostPort(n links.Node) string { return net.JoinHostPort(n.Server, strconv.Itoa(n.Port)) }

// NewSourceID returns "src-" + 8 hex chars.
func NewSourceID() string {
	b := make([]byte, 4)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	return "src-" + hex.EncodeToString(b)
}

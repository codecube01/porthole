package api

import (
	"net/http"
	"sort"
	"time"

	"github.com/codecube01/porthole/internal/singbox"
	"github.com/codecube01/porthole/internal/state"
)

// maxHosts caps the destinations listed per profile; the rest is counted in More.
const maxHosts = 50

type hostView struct {
	Host        string    `json:"host"`
	Port        string    `json:"port"`
	Connections int       `json:"connections"`
	Upload      int64     `json:"upload"`
	Download    int64     `json:"download"`
	Since       time.Time `json:"since"` // earliest start among them
}

type connsView struct {
	Count       int        `json:"count"`
	Upload      int64      `json:"upload"`
	Download    int64      `json:"download"`
	Hosts       []hostView `json:"hosts"`
	More        int        `json:"more,omitempty"`
	Unavailable bool       `json:"unavailable,omitempty"`
}

// summarizeConns keeps the connections that came in on one of p's ports
// and groups them by destination host:port, busiest first.
func summarizeConns(conns []singbox.Conn, p state.Profile) connsView {
	inbounds := map[string]bool{}
	for _, port := range p.Ports {
		inbounds[singbox.InboundTag(p.Name, port)] = true
	}
	v := connsView{Hosts: []hostView{}}
	idx := map[string]int{}
	for _, c := range conns {
		if !inbounds[c.Inbound] {
			continue
		}
		v.Count++
		v.Upload += c.Upload
		v.Download += c.Download
		key := c.Host + "\x00" + c.Port
		i, ok := idx[key]
		if !ok {
			i = len(v.Hosts)
			idx[key] = i
			v.Hosts = append(v.Hosts, hostView{Host: c.Host, Port: c.Port, Since: c.Start})
		}
		h := &v.Hosts[i]
		h.Connections++
		h.Upload += c.Upload
		h.Download += c.Download
		if !c.Start.IsZero() && (h.Since.IsZero() || c.Start.Before(h.Since)) {
			h.Since = c.Start
		}
	}
	sort.SliceStable(v.Hosts, func(a, b int) bool {
		x, y := v.Hosts[a], v.Hosts[b]
		if x.Connections != y.Connections {
			return x.Connections > y.Connections
		}
		if bx, by := x.Upload+x.Download, y.Upload+y.Download; bx != by {
			return bx > by
		}
		if x.Host != y.Host {
			return x.Host < y.Host
		}
		return x.Port < y.Port
	})
	if len(v.Hosts) > maxHosts {
		v.More = len(v.Hosts) - maxHosts
		v.Hosts = v.Hosts[:maxHosts]
	}
	return v
}

func (s *Server) routesConnections(mux *http.ServeMux) {
	// What a profile is talking to right now (destinations only; the source
	// is always the Docker gateway, so it is not reported).
	mux.HandleFunc("GET /api/profiles/{name}/connections", func(w http.ResponseWriter, r *http.Request) {
		p, ok := findProfile(s.snapshot(), r.PathValue("name"))
		if !ok {
			s.writeErr(w, errStatus(http.StatusNotFound, "profile %q not found", r.PathValue("name")))
			return
		}
		unavailable := connsView{Hosts: []hostView{}, Unavailable: true}
		if !s.core.Running() {
			writeJSON(w, http.StatusOK, unavailable)
			return
		}
		conns, err := s.clash.Connections(r.Context())
		if err != nil {
			writeJSON(w, http.StatusOK, unavailable)
			return
		}
		writeJSON(w, http.StatusOK, summarizeConns(conns, p))
	})
}

package api

import (
	"net"
	"net/http"
	"sort"
	"strings"
	"time"

	"golang.org/x/net/publicsuffix"

	"github.com/codecube01/porthole/internal/singbox"
	"github.com/codecube01/porthole/internal/state"
)

// maxGroups caps the sites listed per profile; the rest is counted in More.
const maxGroups = 50

type hostView struct {
	Host        string    `json:"host"`
	Port        string    `json:"port"`
	Connections int       `json:"connections"`
	Upload      int64     `json:"upload"`
	Download    int64     `json:"download"`
	Since       time.Time `json:"since"` // earliest start among them
}

// groupView is one site (registrable domain) and its host:port destinations.
type groupView struct {
	Domain      string     `json:"domain"`
	Connections int        `json:"connections"`
	Upload      int64      `json:"upload"`
	Download    int64      `json:"download"`
	Since       time.Time  `json:"since"` // earliest start among them
	Hosts       []hostView `json:"hosts"`
}

type connsView struct {
	Count       int         `json:"count"`
	Upload      int64       `json:"upload"`
	Download    int64       `json:"download"`
	Groups      []groupView `json:"groups"`
	More        int         `json:"more,omitempty"` // groups left out
	Unavailable bool        `json:"unavailable,omitempty"`
}

// siteOf is the registrable domain of host (api.github.com -> github.com,
// news.bbc.co.uk -> bbc.co.uk); IP literals and names without one stay as is.
func siteOf(host string) string {
	h := strings.ToLower(strings.TrimSuffix(host, "."))
	if net.ParseIP(h) != nil {
		return host
	}
	d, err := publicsuffix.EffectiveTLDPlusOne(h)
	if err != nil {
		return host
	}
	return d
}

// busier orders by connections, then bytes, then name (the order of both
// groups and hosts).
func busier(conns1, conns2 int, bytes1, bytes2 int64, name1, name2 string) (less, decided bool) {
	if conns1 != conns2 {
		return conns1 > conns2, true
	}
	if bytes1 != bytes2 {
		return bytes1 > bytes2, true
	}
	if name1 != name2 {
		return name1 < name2, true
	}
	return false, false
}

func earlier(cur, t time.Time) time.Time {
	if !t.IsZero() && (cur.IsZero() || t.Before(cur)) {
		return t
	}
	return cur
}

// summarizeConns keeps the connections that came in on one of p's ports,
// groups them by destination host:port and those by site, busiest first.
func summarizeConns(conns []singbox.Conn, p state.Profile) connsView {
	inbounds := map[string]bool{}
	for _, port := range p.Ports {
		inbounds[singbox.InboundTag(p.Name, port)] = true
	}
	v := connsView{Groups: []groupView{}}
	gidx := map[string]int{}
	hidx := map[string]int{}
	for _, c := range conns {
		if !inbounds[c.Inbound] {
			continue
		}
		v.Count++
		v.Upload += c.Upload
		v.Download += c.Download
		site := siteOf(c.Host)
		gi, ok := gidx[site]
		if !ok {
			gi = len(v.Groups)
			gidx[site] = gi
			v.Groups = append(v.Groups, groupView{Domain: site, Hosts: []hostView{}})
		}
		g := &v.Groups[gi]
		g.Connections++
		g.Upload += c.Upload
		g.Download += c.Download
		g.Since = earlier(g.Since, c.Start)
		key := c.Host + "\x00" + c.Port
		hi, ok := hidx[key]
		if !ok {
			hi = len(g.Hosts)
			hidx[key] = hi
			g.Hosts = append(g.Hosts, hostView{Host: c.Host, Port: c.Port})
		}
		h := &g.Hosts[hi]
		h.Connections++
		h.Upload += c.Upload
		h.Download += c.Download
		h.Since = earlier(h.Since, c.Start)
	}
	for _, g := range v.Groups {
		sort.SliceStable(g.Hosts, func(a, b int) bool {
			x, y := g.Hosts[a], g.Hosts[b]
			if less, ok := busier(x.Connections, y.Connections, x.Upload+x.Download, y.Upload+y.Download, x.Host, y.Host); ok {
				return less
			}
			return x.Port < y.Port
		})
	}
	sort.SliceStable(v.Groups, func(a, b int) bool {
		x, y := v.Groups[a], v.Groups[b]
		less, _ := busier(x.Connections, y.Connections, x.Upload+x.Download, y.Upload+y.Download, x.Domain, y.Domain)
		return less
	})
	if len(v.Groups) > maxGroups {
		v.More = len(v.Groups) - maxGroups
		v.Groups = v.Groups[:maxGroups]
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
		unavailable := connsView{Groups: []groupView{}, Unavailable: true}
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

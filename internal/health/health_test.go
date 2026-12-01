package health

import (
	"context"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/codecube01/porthole/internal/links"
	"github.com/codecube01/porthole/internal/singbox"
	"github.com/codecube01/porthole/internal/state"
)

func proxyPort(t *testing.T, h http.Handler) int {
	t.Helper()
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	u, _ := url.Parse(srv.URL)
	_, p, _ := net.SplitHostPort(u.Host)
	n, _ := strconv.Atoi(p)
	return n
}

func setServices(t *testing.T, s ...string) {
	old := IPServices
	IPServices = s
	t.Cleanup(func() { IPServices = old })
}

func TestProbe(t *testing.T) {
	setServices(t, "http://ip.test/")
	port := proxyPort(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(" 203.0.113.7\n"))
	}))
	ip, lat, err := Probe(context.Background(), port)
	if err != nil || ip != "203.0.113.7" || lat <= 0 {
		t.Fatalf("got %q %v %v", ip, lat, err)
	}
}

func TestProbe_FallsBack(t *testing.T) {
	setServices(t, "http://first.test/", "http://second.test/")
	port := proxyPort(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Host {
		case "first.test":
			http.Error(w, "boom", 500)
		default:
			w.Write([]byte("203.0.113.7"))
		}
	}))
	ip, _, err := Probe(context.Background(), port)
	if err != nil || ip != "203.0.113.7" {
		t.Fatalf("got %q %v", ip, err)
	}
}

func TestProbe_HangingFirstServiceFallsBack(t *testing.T) {
	setServices(t, "http://first.test/", "http://second.test/")
	old := serviceTimeout
	serviceTimeout = 300 * time.Millisecond
	t.Cleanup(func() { serviceTimeout = old })
	port := proxyPort(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Host == "first.test" {
			select {
			case <-r.Context().Done():
			case <-time.After(5 * time.Second):
			}
			return
		}
		w.Write([]byte("203.0.113.9"))
	}))
	start := time.Now()
	ip, _, err := Probe(context.Background(), port)
	if err != nil || ip != "203.0.113.9" {
		t.Fatalf("got %q %v", ip, err)
	}
	if d := time.Since(start); d > 3*time.Second {
		t.Fatalf("took %v", d)
	}
}

func TestProbe_NonIPBody(t *testing.T) {
	setServices(t, "http://first.test/", "http://second.test/")
	port := proxyPort(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Host == "first.test" {
			w.Write([]byte("<html>captive</html>"))
			return
		}
		w.Write([]byte("203.0.113.8"))
	}))
	ip, _, err := Probe(context.Background(), port)
	if err != nil || ip != "203.0.113.8" {
		t.Fatalf("got %q %v", ip, err)
	}
}

func TestProbe_AllFail(t *testing.T) {
	setServices(t, "http://first.test/")
	port := proxyPort(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { http.Error(w, "x", 500) }))
	if _, _, err := Probe(context.Background(), port); err == nil {
		t.Fatal("want error")
	}
}

func TestMatchExpected(t *testing.T) {
	if !MatchExpected("203.0.113.7", []string{"203.0.113.0/24"}) {
		t.Error("cidr")
	}
	if MatchExpected("203.0.113.7", []string{"198.51.100.1"}) {
		t.Error("other ip")
	}
	if !MatchExpected("203.0.113.7", []string{"203.0.113.7"}) {
		t.Error("exact")
	}
	if !MatchExpected("203.0.113.7", nil) {
		t.Error("nil")
	}
}

type fakeCore struct{ run, reality bool }

func (f fakeCore) Running() bool     { return f.run }
func (f fakeCore) RealityHint() bool { return f.reality }

func TestChecker(t *testing.T) {
	setServices(t, "http://ip.test/")
	port := proxyPort(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write([]byte("203.0.113.7")) }))
	st := state.State{Profiles: []state.Profile{
		{Name: "a", Ports: []int{port}, Mode: "node", ExpectedIP: []string{"203.0.113.0/24"}},
		{Name: "b", Ports: []int{port}, Mode: "node", ExpectedIP: []string{"198.51.100.1"}},
	}}
	var c Checker
	if s := c.Get("zzz"); s.State != "" {
		t.Errorf("unknown: %+v", s)
	}
	c.CheckAll(context.Background(), st, fakeCore{run: true}, singboxClash())
	if s := c.Get("a"); s.State != "ok" || s.IP != "203.0.113.7" || s.CheckedAt.IsZero() {
		t.Errorf("a: %+v", s)
	}
	if s := c.Get("b"); s.State != "wrong_ip" || s.Error == "" {
		t.Errorf("b: %+v", s)
	}
	s := c.CheckOne(context.Background(), st, "a", fakeCore{run: false, reality: true}, singboxClash())
	if s.State != "core_down" || s.Hint == "" || !strings.Contains(s.Error, "Logs") {
		t.Errorf("core_down: %+v", s)
	}
	c.CheckAll(context.Background(), state.State{}, fakeCore{run: true}, singboxClash())
	if s := c.Get("a"); s.State != "" {
		t.Errorf("stale kept: %+v", s)
	}
}

func TestCheckOne_AutoReportsNodeName(t *testing.T) {
	setServices(t, "http://ip.test/")
	port := proxyPort(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write([]byte("203.0.113.7")) }))
	clashSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/proxies/p-office" {
			http.NotFound(w, r)
			return
		}
		w.Write([]byte(`{"now":"n-office-1"}`))
	}))
	t.Cleanup(clashSrv.Close)
	out := json.RawMessage(`{"type":"vless"}`)
	st := state.State{
		Sources: []state.Source{{ID: "s", Nodes: []links.Node{
			{Name: "Almaty", Server: "a.example.com", Port: 443, Outbound: out},
			{Name: "Astana", Server: "b.example.com", Port: 443, Outbound: out},
		}}},
		Profiles: []state.Profile{{Name: "office", Ports: []int{port}, Mode: "auto", Nodes: []state.NodeRef{
			{SourceID: "s", Name: "gone"}, // not resolvable, not cached: skipped by Effective
			{SourceID: "s", Name: "Almaty"},
			{SourceID: "s", Name: "Astana"},
		}}},
	}
	var c Checker
	s := c.CheckOne(context.Background(), st, "office", fakeCore{run: true}, singbox.Clash{Base: clashSrv.URL})
	if s.CurrentNode != "Astana" {
		t.Fatalf("current node %q", s.CurrentNode)
	}
	if got := nodeName(st, st.Profiles[0], "n-office-7"); got != "n-office-7" {
		t.Fatalf("fallback %q", got)
	}
}

// A WireGuard endpoint shared with an earlier tunnel carries that tunnel's tag;
// the group's current node still maps back to the node name.
func TestNodeNameSharedEndpoint(t *testing.T) {
	wg := json.RawMessage(`{"type":"wireguard","private_key":"x"}`)
	st := state.State{
		Sources: []state.Source{{ID: "s", Nodes: []links.Node{
			{Name: "Home", Server: "wg.example.com", Port: 51820, Outbound: wg, IsEndpoint: true},
		}}},
		Profiles: []state.Profile{
			{Name: "a", Ports: []int{1080}, Mode: "node", Nodes: []state.NodeRef{{SourceID: "s", Name: "Home"}}},
			{Name: "b", Ports: []int{1081}, Mode: "auto", Nodes: []state.NodeRef{{SourceID: "s", Name: "Home"}}},
		},
	}
	if got := nodeName(st, st.Profiles[1], "n-a-0"); got != "Home" {
		t.Fatalf("shared endpoint maps to %q", got)
	}
}

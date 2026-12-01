// Package health probes each profile's exit IP through its own local proxy
// port and keeps the latest status per profile.
package health

import (
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/codecube01/porthole/internal/singbox"
	"github.com/codecube01/porthole/internal/state"
)

// Status is the latest health verdict of one profile.
type Status struct {
	State       string    `json:"state"` // ok|wrong_ip|down|core_down|no_profiles
	IP          string    `json:"ip"`
	LatencyMs   int       `json:"latency_ms"`
	Error       string    `json:"error"`
	Hint        string    `json:"hint"`
	CurrentNode string    `json:"current_node"`
	CheckedAt   time.Time `json:"checked_at"`
}

// IPServices are asked (in order) for the exit IP; the next one is tried when
// the previous fails. A variable so tests can point it at a stub.
var IPServices = []string{"https://api.ipify.org", "https://ifconfig.me/ip"}

// serviceTimeout bounds each IP service, so a hanging one leaves time for the
// next; probeTimeout bounds the whole probe. A variable so tests can shorten it.
var serviceTimeout = 6 * time.Second

const (
	probeTimeout = 15 * time.Second
	maxParallel  = 4
	realityHint  = "The connection is being intercepted on the way (REALITY got a real certificate). Exclude the server address from your system VPN."
)

// Probe fetches the exit IP through http://127.0.0.1:<port>.
func Probe(ctx context.Context, port int) (ip string, latency time.Duration, err error) {
	ctx, cancel := context.WithTimeout(ctx, probeTimeout)
	defer cancel()
	proxy := &url.URL{Scheme: "http", Host: fmt.Sprintf("127.0.0.1:%d", port)}
	client := &http.Client{Transport: &http.Transport{
		Proxy:             http.ProxyURL(proxy),
		DisableKeepAlives: true,
	}}
	defer client.CloseIdleConnections()
	var lastErr error
	for _, svc := range IPServices {
		start := time.Now()
		sctx, scancel := context.WithTimeout(ctx, serviceTimeout)
		ip, err := fetchIP(sctx, client, svc)
		scancel()
		if err == nil {
			return ip, time.Since(start), nil
		}
		lastErr = err
	}
	if lastErr == nil {
		lastErr = fmt.Errorf("no IP services configured")
	}
	return "", 0, lastErr
}

func fetchIP(ctx context.Context, client *http.Client, svc string) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, svc, nil)
	if err != nil {
		return "", err
	}
	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("ip service: %s", resp.Status)
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, 1024))
	if err != nil {
		return "", err
	}
	s := strings.TrimSpace(string(b))
	if net.ParseIP(s) == nil {
		return "", fmt.Errorf("ip service returned a non-IP body")
	}
	return s, nil
}

// MatchExpected reports whether ip is in the expected list (IPs or CIDRs).
// An empty list matches everything.
func MatchExpected(ip string, expected []string) bool {
	if len(expected) == 0 {
		return true
	}
	parsed := net.ParseIP(ip)
	if parsed == nil {
		return false
	}
	for _, e := range expected {
		e = strings.TrimSpace(e)
		if _, n, err := net.ParseCIDR(e); err == nil {
			if n.Contains(parsed) {
				return true
			}
		} else if x := net.ParseIP(e); x != nil && x.Equal(parsed) {
			return true
		}
	}
	return false
}

// nodeName maps an outbound tag reported by the clash API back to the name of
// the effective node it was generated from (singbox.NodeTags is indexed like
// st.Effective's output). Unknown tags are returned as is.
func nodeName(st state.State, p state.Profile, tag string) string {
	nodes, _ := st.Effective(p)
	tags := singbox.NodeTags(st)[p.Name]
	for i, n := range nodes {
		if i < len(tags) && tags[i] == tag && n.Name != "" {
			return n.Name
		}
	}
	return tag
}

// CoreState is what the checker needs to know about the sing-box process.
type CoreState interface {
	Running() bool
	RealityHint() bool
}

// Checker holds the latest status per profile.
type Checker struct {
	mu sync.Mutex
	m  map[string]Status
}

// Set records a status for a profile.
func (c *Checker) Set(name string, s Status) { c.set(name, s) }

func (c *Checker) set(name string, s Status) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.m == nil {
		c.m = map[string]Status{}
	}
	c.m[name] = s
}

// Get returns the last status of a profile (zero Status if unknown).
func (c *Checker) Get(profile string) Status {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.m[profile]
}

// Drop forgets the status of a profile (it was deleted).
func (c *Checker) Drop(profile string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	delete(c.m, profile)
}

// CheckAll probes every profile (bounded concurrency) and drops statuses of
// profiles that no longer exist. With no profiles, the status stored under
// the empty name is no_profiles.
func (c *Checker) CheckAll(ctx context.Context, st state.State, core CoreState, clash singbox.Clash) {
	if len(st.Profiles) == 0 {
		c.mu.Lock()
		c.m = map[string]Status{"": {State: "no_profiles", CheckedAt: time.Now()}}
		c.mu.Unlock()
		return
	}
	keep := map[string]bool{}
	for _, p := range st.Profiles {
		keep[p.Name] = true
	}
	c.mu.Lock()
	for k := range c.m {
		if !keep[k] {
			delete(c.m, k)
		}
	}
	c.mu.Unlock()

	sem := make(chan struct{}, maxParallel)
	var wg sync.WaitGroup
	for _, p := range st.Profiles {
		wg.Add(1)
		sem <- struct{}{}
		go func(name string) {
			defer wg.Done()
			defer func() { <-sem }()
			c.CheckOne(ctx, st, name, core, clash)
		}(p.Name)
	}
	wg.Wait()
}

// CheckOne probes a single profile and stores the result.
func (c *Checker) CheckOne(ctx context.Context, st state.State, profile string, core CoreState, clash singbox.Clash) Status {
	s := c.Evaluate(ctx, st, profile, core, clash)
	c.set(profile, s)
	return s
}

// Evaluate probes a profile like CheckOne but does not record the result.
func (c *Checker) Evaluate(ctx context.Context, st state.State, profile string, core CoreState, clash singbox.Clash) Status {
	var prof *state.Profile
	for i := range st.Profiles {
		if st.Profiles[i].Name == profile {
			prof = &st.Profiles[i]
		}
	}
	s := Status{CheckedAt: time.Now()}
	switch {
	case prof == nil || len(prof.Ports) == 0:
		s.State = "no_profiles"
		return s
	case !core.Running():
		s.State, s.Error = "core_down", "sing-box is not running — see Logs"
	default:
		if prof.Mode == "auto" {
			if tag, err := clash.Now(singbox.GroupTag(prof.Name)); err == nil {
				s.CurrentNode = nodeName(st, *prof, tag)
			}
		}
		ip, lat, err := Probe(ctx, prof.Ports[0])
		switch {
		case err != nil:
			s.State, s.Error = "down", err.Error()
		case !MatchExpected(ip, prof.ExpectedIP):
			s.State, s.IP, s.LatencyMs = "wrong_ip", ip, int(lat.Milliseconds())
			s.Error = fmt.Sprintf("exit IP %s is not in expected %s", ip, strings.Join(prof.ExpectedIP, ", "))
		default:
			s.State, s.IP, s.LatencyMs = "ok", ip, int(lat.Milliseconds())
		}
	}
	if s.State != "ok" && core.RealityHint() {
		s.Hint = realityHint
	}
	s.CheckedAt = time.Now()
	return s
}

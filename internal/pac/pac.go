// Package pac generates the proxy auto-config file served at /proxy.pac from
// the site rules in state.
package pac

import (
	"fmt"
	"net/url"
	"sort"
	"strconv"
	"strings"

	"github.com/codecube01/porthole/internal/state"
)

// prelude sends local names and private addresses direct, whatever the rules
// say. IPv4 checks are anchored to a whole address so that a bound name such
// as 10.example.com is not mistaken for one; a trailing dot is dropped so that
// example.com. follows the example.com rule.
const prelude = `function FindProxyForURL(url, host) {
  host = host.toLowerCase();
  if (host.charAt(host.length - 1) === ".") host = host.slice(0, -1);
  // always direct: local names and private addresses
  if (isPlainHostName(host) || host === "localhost" || dnsDomainIs(host, ".local") ||
      /^(127|10)\.\d+\.\d+\.\d+$/.test(host) || /^192\.168\.\d+\.\d+$/.test(host) ||
      /^172\.(1[6-9]|2\d|3[01])\.\d+\.\d+$/.test(host) || /^169\.254\.\d+\.\d+$/.test(host) ||
      /^\[?(::1\]?$|f[cd][0-9a-f]*:|fe[89ab][0-9a-f]*:)/.test(host)) return "DIRECT";
`

// Generate returns the PAC file for st: site rules longest domain first (a
// more specific binding wins), each to its tunnel's first port with no DIRECT
// fallback, then the default. Rules whose tunnel is missing or has no ports
// are left out.
func Generate(st state.State) string {
	ports := map[string]int{}
	for _, p := range st.Profiles {
		if len(p.Ports) > 0 {
			ports[p.Name] = p.Ports[0]
		}
	}
	sites := make([]state.Site, 0, len(st.Sites))
	for _, s := range st.Sites {
		if ports[s.Profile] != 0 {
			sites = append(sites, s)
		}
	}
	sort.SliceStable(sites, func(i, j int) bool {
		a, b := sites[i].Domain, sites[j].Domain
		if len(a) != len(b) {
			return len(a) > len(b)
		}
		return a < b
	})

	var b strings.Builder
	b.WriteString(prelude)
	if hosts := ownHosts(st); len(hosts) > 0 {
		b.WriteString("  // porthole's own nodes and subscriptions: Docker Desktop sends container\n")
		b.WriteString("  // traffic through this file too, so these must not loop into a tunnel\n")
		b.WriteString("  if (")
		for i, h := range hosts {
			if i > 0 {
				b.WriteString(" ||\n      ")
			}
			b.WriteString("host === " + strconv.Quote(h))
		}
		b.WriteString(") return \"DIRECT\";\n")
	}
	if len(sites) > 0 {
		b.WriteString("  // site rules, most specific (longest) domain first\n")
	}
	for _, s := range sites {
		fmt.Fprintf(&b, "  if (host === %s || dnsDomainIs(host, %s)) return %s;\n",
			strconv.Quote(s.Domain), strconv.Quote("."+s.Domain), proxy(ports[s.Profile]))
	}
	def := `"DIRECT"`
	if p := ports[st.SitesDefault]; st.SitesDefault != "" && p != 0 {
		def = proxy(p)
	}
	fmt.Fprintf(&b, "  return %s;\n}\n", def)
	return b.String()
}

func proxy(port int) string {
	return strconv.Quote("PROXY 127.0.0.1:" + strconv.Itoa(port))
}

// ownHosts are the hosts porthole itself connects to: every node server (of
// the sources and the profiles' cached copies) and every subscription URL's
// host. Only the host is used; the rest of a subscription URL is a secret.
// Sorted, lower-cased, unique; IPv6 addresses also in their bracketed form.
func ownHosts(st state.State) []string {
	set := map[string]bool{}
	add := func(h string) {
		h = strings.TrimSuffix(strings.ToLower(strings.TrimSpace(h)), ".")
		h = strings.TrimSuffix(strings.TrimPrefix(h, "["), "]")
		if h == "" || strings.ContainsAny(h, "\"\\\n\r") {
			return
		}
		set[h] = true
		if strings.Contains(h, ":") {
			set["["+h+"]"] = true
		}
	}
	for _, src := range st.Sources {
		for _, n := range src.Nodes {
			add(n.Server)
		}
		if src.Kind == "subscription" {
			if u, err := url.Parse(strings.TrimSpace(src.Raw)); err == nil {
				add(u.Hostname())
			}
		}
	}
	for _, p := range st.Profiles {
		for _, n := range p.Cached {
			add(n.Server)
		}
	}
	out := make([]string, 0, len(set))
	for h := range set {
		out = append(out, h)
	}
	sort.Strings(out)
	return out
}

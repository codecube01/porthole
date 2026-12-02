// Package pac generates the proxy auto-config file served at /proxy.pac from
// the site rules in state.
package pac

import (
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/codecube01/porthole/internal/state"
)

// prelude sends local names and private addresses direct, whatever the rules say.
const prelude = `function FindProxyForURL(url, host) {
  host = host.toLowerCase();
  // always direct: local names and private addresses
  if (isPlainHostName(host) || host === "localhost" || dnsDomainIs(host, ".local") ||
      /^127\./.test(host) || /^10\./.test(host) || /^192\.168\./.test(host) ||
      /^172\.(1[6-9]|2\d|3[01])\./.test(host) || host === "::1" || host === "[::1]") return "DIRECT";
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

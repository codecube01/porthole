package pac

import (
	"encoding/json"
	"flag"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/codecube01/porthole/internal/links"
	"github.com/codecube01/porthole/internal/state"
)

var update = flag.Bool("update", false, "rewrite golden files")

func profiles() []state.Profile {
	return []state.Profile{
		{Name: "a", Ports: []int{1081}},
		{Name: "b", Ports: []int{1082, 1083}},
		{Name: "noports"},
	}
}

func cases() map[string]state.State {
	return map[string]state.State{
		"empty":          {Profiles: profiles()},
		"direct_default": {Profiles: profiles(), Sites: []state.Site{{Domain: "example.com", Profile: "a"}}},
		"tunnel_default": {Profiles: profiles(), Sites: []state.Site{{Domain: "example.com", Profile: "a"}}, SitesDefault: "b"},
		"overlap": {Profiles: profiles(), Sites: []state.Site{
			{Domain: "example.com", Profile: "a"},
			{Domain: "api.example.com", Profile: "b"},
			{Domain: "zz.example.org", Profile: "a"},
			{Domain: "gone.example.net", Profile: "ghost"},
			{Domain: "silent.example.net", Profile: "noports"},
		}},
		"servers_direct": serversState(),
	}
}

// Sources and cached nodes whose hosts must bypass the rules: Docker Desktop
// sends container traffic through the system PAC, so porthole's own
// connections to its nodes and subscriptions would loop into the tunnel.
func serversState() state.State {
	ps := profiles()
	ps[0].Cached = []links.Node{{Name: "c", Server: "cached.example.net", Port: 443}}
	return state.State{
		Profiles: ps,
		Sources: []state.Source{
			{ID: "s1", Kind: "link", Raw: "vless://secret@node.example.net:443", Nodes: []links.Node{
				{Name: "n1", Server: "Node.example.net", Port: 443},
				{Name: "n2", Server: "203.0.113.7", Port: 8443},
				{Name: "n3", Server: "bound.example.net", Port: 443},
				{Name: "dup", Server: "node.example.net", Port: 8443},
				{Name: "reality", Server: "node.example.net", Port: 443, Outbound: json.RawMessage(`{"type":"vless","tls":{"enabled":true,"server_name":"sni.example.com","reality":{"enabled":true}}}`)},
				{Name: "ws", Server: "203.0.113.8", Port: 443, Outbound: json.RawMessage(`{"type":"vless","tls":{"server_name":"cdn.example.com"},"transport":{"type":"ws","headers":{"Host":"ws.example.com"}}}`)},
				{Name: "h2", Server: "203.0.113.9", Port: 443, Outbound: json.RawMessage(`{"type":"trojan","transport":{"type":"http","host":["h2a.example.com","h2b.example.com"]}}`)},
				{Name: "hu", Server: "203.0.113.10", Port: 443, Outbound: json.RawMessage(`{"type":"vless","transport":{"type":"httpupgrade","host":"hu.example.com"}}`)},
			}},
			{ID: "s2", Kind: "subscription", Raw: "https://sub.example.org/api/v1/client/subscribe?token=SECRET123", Nodes: []links.Node{}},
			{ID: "s3", Kind: "wireguard", Raw: "[Interface]\nPrivateKey = SECRET", Nodes: []links.Node{{Name: "wg", Server: "2001:db8::5", Port: 51820}}},
		},
		Sites:        []state.Site{{Domain: "example.net", Profile: "a"}},
		SitesDefault: "b",
	}
}

func TestGenerateNoSecrets(t *testing.T) {
	got := Generate(serversState())
	for _, secret := range []string{"SECRET", "token", "/api/v1", "vless://"} {
		if strings.Contains(got, secret) {
			t.Fatalf("PAC leaks %q:\n%s", secret, got)
		}
	}
	if strings.Count(got, `"node.example.net"`) != 1 {
		t.Fatalf("server hosts must be lower-cased and listed once:\n%s", got)
	}
}

func TestGenerateGolden(t *testing.T) {
	for name, st := range cases() {
		t.Run(name, func(t *testing.T) {
			got := Generate(st)
			path := filepath.Join("testdata", name+".golden.pac")
			if *update {
				if err := os.WriteFile(path, []byte(got), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			want, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			if got != string(want) {
				t.Fatalf("differs from %s (run with -update)\n%s", path, got)
			}
		})
	}
}

func TestGenerateOverlapOrder(t *testing.T) {
	got := Generate(cases()["overlap"])
	api := strings.Index(got, `"api.example.com"`)
	root := strings.Index(got, `"example.com"`)
	if api < 0 || root < 0 || api > root {
		t.Fatalf("api.example.com must come before example.com:\n%s", got)
	}
	if !strings.Contains(got, `dnsDomainIs(host, ".api.example.com")) return "PROXY 127.0.0.1:1082";`) {
		t.Fatalf("api.example.com does not go to b's first port:\n%s", got)
	}
	for _, skipped := range []string{"gone.example.net", "silent.example.net"} {
		if strings.Contains(got, skipped) {
			t.Fatalf("%s has no usable tunnel and must be skipped:\n%s", skipped, got)
		}
	}
}

func TestGenerateShape(t *testing.T) {
	for name, st := range cases() {
		got := Generate(st)
		if n := strings.Count(got, "function FindProxyForURL(url, host)"); n != 1 {
			t.Errorf("%s: %d FindProxyForURL functions", name, n)
		}
		if strings.Count(got, "{") != strings.Count(got, "}") {
			t.Errorf("%s: unbalanced braces", name)
		}
		if strings.Count(got, "(") != strings.Count(got, ")") {
			t.Errorf("%s: unbalanced parentheses", name)
		}
	}
}

func TestGenerateDefault(t *testing.T) {
	if got := Generate(cases()["direct_default"]); !strings.HasSuffix(got, "  return \"DIRECT\";\n}\n") {
		t.Fatalf("direct default:\n%s", got)
	}
	if got := Generate(cases()["tunnel_default"]); !strings.HasSuffix(got, "  return \"PROXY 127.0.0.1:1082\";\n}\n") {
		t.Fatalf("tunnel default:\n%s", got)
	}
}

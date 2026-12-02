package pac

import (
	"flag"
	"os"
	"path/filepath"
	"strings"
	"testing"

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

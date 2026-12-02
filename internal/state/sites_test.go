package state

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestNormalizeSite(t *testing.T) {
	ok := map[string]string{
		"example.com":       "example.com",
		"*.example.com":     "example.com",
		".example.com":      "example.com",
		"Example.COM.":      "example.com",
		"  example.com  ":   "example.com",
		"api.example.co.uk": "api.example.co.uk",
		"github.io":         "github.io",
		"cloudfront.net":    "cloudfront.net",
	}
	for in, want := range ok {
		got, err := NormalizeSite(in)
		if err != nil || got != want {
			t.Errorf("NormalizeSite(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
	long := strings.Repeat("a", 60) + "." + strings.Repeat("b", 60) + "." + strings.Repeat("c", 60) + "." + strings.Repeat("d", 60) + ".example.com"
	bad := []string{"", "com", "co.uk", "localhost", "203.0.113.5", "[::1]", "-bad.example.com", "a..example.com", long}
	for _, in := range bad {
		if got, err := NormalizeSite(in); err == nil {
			t.Errorf("NormalizeSite(%q) = %q, want an error", in, got)
		}
	}
}

func TestNormalizeSiteURL(t *testing.T) {
	cases := map[string]string{
		"HTTPS://Git.Acme.example.com:8443/x?y": "git.acme.example.com",
		"example.com/path":                      "example.com",
		"example.com:8080":                      "example.com",
	}
	for in, want := range cases {
		got, err := NormalizeSite(in)
		if err != nil || got != want {
			t.Errorf("NormalizeSite(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
}

func TestNormalizeSiteIDN(t *testing.T) {
	got, err := NormalizeSite("пример.рф")
	if err != nil || got != "xn--e1afmkfd.xn--p1ai" {
		t.Fatalf("got %q, %v", got, err)
	}
}

func sitesState() State {
	st := withProfiles(goodProfile(), Profile{Name: "work", Ports: []int{1082}, Mode: "node", Nodes: []NodeRef{{SourceID: "src-1", Name: "kz"}}})
	st.Sites = []Site{{Domain: "example.com", Profile: "office"}, {Domain: "api.example.com", Profile: "work"}}
	st.SitesDefault = "work"
	return st
}

func TestValidateSites(t *testing.T) {
	if err := ValidateSites(sitesState()); err != nil {
		t.Fatalf("good state rejected: %v", err)
	}
	cases := map[string]func(*State){
		"example.com": func(s *State) { s.Sites = append(s.Sites, Site{Domain: "example.com", Profile: "work"}) },
		"ghost":       func(s *State) { s.Sites[0].Profile = "ghost" },
		"default":     func(s *State) { s.SitesDefault = "ghost" },
		"Example.com": func(s *State) { s.Sites[0].Domain = "Example.com" },
		fmt.Sprint(MaxSites): func(s *State) {
			s.Sites = nil
			for i := 0; i <= MaxSites; i++ {
				s.Sites = append(s.Sites, Site{Domain: fmt.Sprintf("s%d.example.com", i), Profile: "work"})
			}
		},
	}
	for want, mut := range cases {
		st := sitesState()
		mut(&st)
		err := ValidateSites(st)
		if err == nil {
			t.Errorf("%s: accepted", want)
			continue
		}
		if !strings.Contains(err.Error(), want) {
			t.Errorf("%s: error %q does not name it", want, err)
		}
	}
}

func TestPruneSites(t *testing.T) {
	st := sitesState()
	st.Profiles = st.Profiles[:1] // "work" deleted
	st.PruneSites()
	if len(st.Sites) != 1 || st.Sites[0].Domain != "example.com" {
		t.Fatalf("sites = %+v", st.Sites)
	}
	if st.SitesDefault != "" {
		t.Fatalf("default = %q", st.SitesDefault)
	}
}

func TestLoadDefaultsSites(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.json")
	if err := os.WriteFile(path, []byte(`{"version":1}`), 0o600); err != nil {
		t.Fatal(err)
	}
	st, err := NewStore(path).Load()
	if err != nil {
		t.Fatal(err)
	}
	if st.Sites == nil || len(st.Sites) != 0 || st.SitesDefault != "" || !st.PACSeenAt.IsZero() {
		t.Fatalf("sites = %#v default = %q seen = %v", st.Sites, st.SitesDefault, st.PACSeenAt)
	}
}

func TestBrowserBindingBySites(t *testing.T) {
	b := BrowserBinding{Label: "Work", Profile: BySites}
	if err := CheckBrowserBinding(b); err != nil {
		t.Fatalf("@sites rejected: %v", err)
	}
	st := withProfiles(goodProfile())
	st.Browsers = []BrowserBinding{b}
	st.PruneBrowsers()
	if len(st.Browsers) != 1 {
		t.Fatalf("@sites pruned: %+v", st.Browsers)
	}
}

// A stored row is checked for what can't change between versions (a lower-case
// DNS name), not re-normalized: a public suffix list or IDNA update must not
// make one old row block every later save.
func TestValidateSitesStoredRowsStable(t *testing.T) {
	st := sitesState()
	st.Sites = append(st.Sites, Site{Domain: "co.uk", Profile: "work"}) // say the PSL changed under it
	if err := ValidateSites(st); err != nil {
		t.Fatalf("a stored DNS name blocks saves: %v", err)
	}
	for _, bad := range []string{"Example.com", "-x.example.com", "localhost", "a..b"} {
		st := sitesState()
		st.Sites[0].Domain = bad
		if ValidateSites(st) == nil {
			t.Errorf("%q accepted", bad)
		}
	}
}

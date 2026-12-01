package state

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/codecube01/porthole/internal/links"
)

func node(name, server string, port int) links.Node {
	return links.Node{Name: name, Protocol: "vless", Server: server, Port: port,
		Outbound: json.RawMessage(`{"type":"vless"}`)}
}

func TestStore_RoundTripAnd0600(t *testing.T) {
	p := filepath.Join(t.TempDir(), "sub", "state.json")
	s := NewStore(p)
	st, err := s.Load()
	if err != nil {
		t.Fatal(err)
	}
	if st.Version != 1 || len(st.Sources) != 0 || len(st.Profiles) != 0 || len(st.Browsers) != 0 {
		t.Fatalf("empty state wrong: %+v", st)
	}
	st.Sources = []Source{{ID: "src-1", Kind: "link", Raw: "vless://x", Name: "a", RefreshHours: 12,
		UpdatedAt: time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC), Nodes: []links.Node{node("kz", "example.com", 443)}}}
	st.Profiles = []Profile{{Name: "office", Ports: []int{1080}, Mode: "node",
		Nodes:  []NodeRef{{SourceID: "src-1", Name: "kz"}},
		Cached: []links.Node{node("kz", "example.com", 443)},
		Launch: map[string]LaunchPrefs{"chrome": {UserDataDir: "/tmp/x", ExtraArgs: "--a"}}}}
	st.Browsers = []BrowserBinding{{Label: "L", Profile: "office", SeenAt: time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)}}
	if err := s.Save(st); err != nil {
		t.Fatal(err)
	}
	fi, err := os.Stat(p)
	if err != nil {
		t.Fatal(err)
	}
	if fi.Mode().Perm() != 0o600 {
		t.Fatalf("mode %v", fi.Mode().Perm())
	}
	got, err := s.Load()
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, st) {
		t.Fatalf("round trip mismatch:\n%+v\n%+v", got, st)
	}
	if ents, _ := os.ReadDir(filepath.Dir(p)); len(ents) != 1 {
		t.Fatalf("leftover tmp files: %v", ents)
	}
}

func baseState() State {
	return State{Version: 1,
		Sources: []Source{{ID: "src-1", Kind: "subscription", Nodes: []links.Node{node("kz", "example.com", 443)}}},
	}
}

func goodProfile() Profile {
	return Profile{Name: "office", Ports: []int{1080, 1081}, Mode: "node", Nodes: []NodeRef{{SourceID: "src-1", Name: "kz"}}}
}

func TestValidate(t *testing.T) {
	pr := PortRange{1080, 1099}
	ui := 2080
	if err := Validate(withProfiles(goodProfile()), State{}, pr, ui); err != nil {
		t.Fatalf("valid rejected: %v", err)
	}
	cases := []struct {
		name string
		mut  func(ps []Profile)
		want string
	}{
		{"upper slug", func(ps []Profile) { ps[0].Name = "OFFICE" }, "name"},
		{"leading dash", func(ps []Profile) { ps[0].Name = "-office" }, "name"},
		{"too long", func(ps []Profile) { ps[0].Name = strings.Repeat("a", 32) }, "name"},
		{"dup name", func(ps []Profile) {
			q := goodProfile()
			q.Ports = []int{1090}
			ps[0] = goodProfile()
			ps[0].Name = "office"
			ps[1] = q
		}, "duplicate"},
		{"port out of range", func(ps []Profile) { ps[0].Ports = []int{1100} }, "ports"},
		{"port shared", func(ps []Profile) {
			ps[0].Name = "a"
			ps[1].Name = "b"
			ps[1].Ports = []int{1081}
		}, "ports"},
		{"ui port", func(ps []Profile) { ps[0].Ports = []int{2080} }, "ports"},
		{"clash port", func(ps []Profile) { ps[0].Ports = []int{9090} }, "clash_api"},
		{"no ports", func(ps []Profile) { ps[0].Ports = nil }, "ports"},
		{"node two refs", func(ps []Profile) {
			ps[0].Nodes = append(ps[0].Nodes, NodeRef{SourceID: "src-1", Name: "kz"})
		}, "nodes"},
		{"auto empty", func(ps []Profile) { ps[0].Mode = "auto"; ps[0].Nodes = nil }, "nodes"},
		{"bad mode", func(ps []Profile) { ps[0].Mode = "x" }, "mode"},
		{"missing source", func(ps []Profile) { ps[0].Nodes[0].SourceID = "src-9" }, "nodes"},
		{"bad ip", func(ps []Profile) { ps[0].ExpectedIP = []string{"1.2.3"} }, "expected_ip"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			ps := []Profile{goodProfile(), goodProfile()}
			ps[1].Name = "other"
			ps[1].Ports = []int{1090}
			c.mut(ps)
			if c.name != "dup name" && c.name != "port shared" {
				ps = ps[:1]
			}
			err := Validate(withProfiles(ps...), State{}, pr, ui)
			if err == nil {
				t.Fatal("expected error")
			}
			if !strings.Contains(err.Error(), c.want) {
				t.Fatalf("error %q lacks %q", err, c.want)
			}
			if c.name != "upper slug" && c.name != "leading dash" && c.name != "too long" && c.name != "dup name" && c.name != "port shared" {
				if !strings.Contains(err.Error(), ps[0].Name) {
					t.Fatalf("error %q lacks profile name", err)
				}
			}
		})
	}
	good := withProfiles(goodProfile())
	good.Profiles[0].ExpectedIP = []string{"1.2.3.4", "10.0.0.0/8"}
	if err := Validate(good, State{}, pr, ui); err != nil {
		t.Fatal(err)
	}
}

func TestValidate_PreexistingPlacementDoesNotBlock(t *testing.T) {
	pr := PortRange{1080, 1099}
	a, b := goodProfile(), goodProfile()
	a.Name, a.Ports = "a", []int{1180}
	b.Name, b.Ports = "b", []int{1181}
	prev := withProfiles(a, b)

	// unrelated write (state unchanged otherwise) is fine
	if err := Validate(prev, prev, pr, 2080); err != nil {
		t.Fatalf("unchanged: %v", err)
	}
	// deleting one violator works
	if err := Validate(withProfiles(b), prev, pr, 2080); err != nil {
		t.Fatalf("delete: %v", err)
	}
	// moving one into range works while the other keeps its old port
	moved := a
	moved.Ports = []int{1080}
	if err := Validate(withProfiles(moved, b), prev, pr, 2080); err != nil {
		t.Fatalf("fix-up: %v", err)
	}
	// a newly added out-of-range port is still rejected
	grown := a
	grown.Ports = []int{1180, 1182}
	if err := Validate(withProfiles(grown, b), prev, pr, 2080); err == nil || !strings.Contains(err.Error(), "1182") {
		t.Fatalf("new port: %v", err)
	}
	// a new profile cannot take an out-of-range port
	c := goodProfile()
	c.Name, c.Ports = "c", []int{1183}
	if err := Validate(withProfiles(a, b, c), prev, pr, 2080); err == nil {
		t.Fatal("new profile out of range accepted")
	}
	// structural checks stay global: collisions still fail
	dup := b
	dup.Ports = []int{1080}
	if err := Validate(withProfiles(moved, dup), prev, pr, 2080); err == nil || !strings.Contains(err.Error(), "already used") {
		t.Fatalf("collision: %v", err)
	}
}

func TestPortWarnings(t *testing.T) {
	p := goodProfile()
	p.Ports = []int{1080, 1180}
	w := PortWarnings(p, PortRange{1080, 1099}, 2080)
	if len(w) != 1 || w[0] != "port 1180 is outside the published range 1080-1099" {
		t.Fatalf("%q", w)
	}
	if w := PortWarnings(goodProfile(), PortRange{1080, 1099}, 2080); len(w) != 0 {
		t.Fatalf("in range: %q", w)
	}
}

func withProfiles(ps ...Profile) State {
	st := baseState()
	st.Profiles = ps
	return st
}

func TestParsePortRange(t *testing.T) {
	pr, err := ParsePortRange("1080-1099")
	if err != nil || pr != (PortRange{1080, 1099}) {
		t.Fatalf("%v %v", pr, err)
	}
	for _, s := range []string{"", "1080", "1099-1080", "0-10", "a-b", "1-70000"} {
		if _, err := ParsePortRange(s); err == nil {
			t.Errorf("%q accepted", s)
		}
	}
}

func TestResolve(t *testing.T) {
	st := State{Sources: []Source{{ID: "s", Nodes: []links.Node{
		node("a", "h1", 1), node("a", "h2", 2), node("", "h3", 3), node("b", "h4", 4)}}}}
	n, ok := st.Resolve(NodeRef{SourceID: "s", Name: "b"})
	if !ok || n.Server != "h4" {
		t.Fatalf("by name: %v %v", n, ok)
	}
	n, ok = st.Resolve(NodeRef{SourceID: "s", Name: "a", Server: "h2", Port: 2})
	if !ok || n.Server != "h2" {
		t.Fatalf("dup name: %v %v", n, ok)
	}
	n, ok = st.Resolve(NodeRef{SourceID: "s", Server: "h3", Port: 3})
	if !ok || n.Server != "h3" {
		t.Fatalf("empty name: %v %v", n, ok)
	}
	if _, ok = st.Resolve(NodeRef{SourceID: "zz", Name: "a"}); ok {
		t.Fatal("missing source resolved")
	}
	if _, ok = st.Resolve(NodeRef{SourceID: "s", Name: "nope"}); ok {
		t.Fatal("missing node resolved")
	}
}

func TestEffective_MissingNodeUsesCache(t *testing.T) {
	st := State{Sources: []Source{{ID: "s", Name: "sub", Nodes: []links.Node{node("kz", "new.example.com", 443)}}}}
	p := Profile{Name: "office", Mode: "node",
		Nodes:  []NodeRef{{SourceID: "s", Name: "kz"}},
		Cached: []links.Node{node("kz", "old.example.com", 443)}}
	got, warns := st.Effective(p)
	if len(got) != 1 || got[0].Server != "new.example.com" || len(warns) != 0 {
		t.Fatalf("fresh: %v %v", got, warns)
	}
	st.Sources[0].Nodes = nil
	got, warns = st.Effective(p)
	if len(got) != 1 || got[0].Server != "old.example.com" {
		t.Fatalf("cache: %v", got)
	}
	if len(warns) != 1 || warns[0] != `node "kz" missing from source "sub"` {
		t.Fatalf("warns: %q", warns)
	}
	// no cache entry
	p.Cached = nil
	got, warns = st.Effective(p)
	if len(got) != 0 || len(warns) != 1 {
		t.Fatalf("nocache: %v %v", got, warns)
	}
}

func TestRefreshCache(t *testing.T) {
	st := State{Sources: []Source{{ID: "s", Nodes: []links.Node{node("a", "h1", 1), node("b", "h2", 2)}}},
		Profiles: []Profile{{Name: "p", Nodes: []NodeRef{{SourceID: "s", Name: "a"}, {SourceID: "s", Name: "gone"}, {SourceID: "s", Name: "b"}},
			Cached: []links.Node{node("a", "old", 1), node("gone", "g", 9)}}}}
	st.RefreshCache()
	c := st.Profiles[0].Cached
	if len(c) != 3 || c[0].Server != "h1" || c[1].Server != "g" || c[2].Server != "h2" {
		t.Fatalf("%+v", c)
	}
}

func TestProfilesUsingSource(t *testing.T) {
	st := State{Profiles: []Profile{
		{Name: "a", Nodes: []NodeRef{{SourceID: "s"}}},
		{Name: "b", Nodes: []NodeRef{{SourceID: "t"}}},
		{Name: "c", Nodes: []NodeRef{{SourceID: "t"}, {SourceID: "s"}}}}}
	if got := st.ProfilesUsingSource("s"); !reflect.DeepEqual(got, []string{"a", "c"}) {
		t.Fatal(got)
	}
}

func TestViewSource_NoSecrets(t *testing.T) {
	const uuid = "11111111-2222-3333-4444-555555555555"
	raw := "vless://" + uuid + "@example.com:443?security=tls#kz"
	v := ViewSource(Source{ID: "src-1", Kind: "link", Raw: raw, Name: "kz",
		Nodes: []links.Node{node("kz", "example.com", 443)}})
	if v.Masked != "vless://…@example.com:443" {
		t.Fatalf("masked %q", v.Masked)
	}
	b, _ := json.Marshal(v)
	for _, bad := range []string{uuid, "Raw", "security=tls", "Outbound", "outbound", `"type":"vless"`} {
		if strings.Contains(string(b), bad) {
			t.Fatalf("leak %q in %s", bad, b)
		}
	}
	sub := ViewSource(Source{ID: "src-2", Kind: "subscription", Raw: "https://sub.example.com:2096/abc/def"})
	if sub.Masked != "https://sub.example.com:2096/…" {
		t.Fatalf("masked %q", sub.Masked)
	}
	b, _ = json.Marshal(sub)
	if strings.Contains(string(b), "abc/def") {
		t.Fatal("path leaked")
	}
	wg := ViewSource(Source{Kind: "wireguard", Raw: "[Interface]\nPrivateKey = SECRET\n[Peer]\nPublicKey = P\nEndpoint = wg.example.com:51820\n",
		Nodes: []links.Node{{Protocol: "wireguard", Server: "wg.example.com", Port: 51820}}})
	if wg.Masked != "wireguard://…@wg.example.com:51820" {
		t.Fatalf("wg masked %q", wg.Masked)
	}
}

func TestNewSourceID(t *testing.T) {
	a, b := NewSourceID(), NewSourceID()
	if len(a) != 12 || !strings.HasPrefix(a, "src-") || a == b {
		t.Fatal(a, b)
	}
}

func TestViewSource_NoNodes_NoRawLeak(t *testing.T) {
	cases := []Source{
		{Kind: "link", Raw: "vmess://eyJpZCI6IjExMTExMTExLTIyMjItMzMzMy00NDQ0LTU1NTU1NTU1NTU1NSJ9"},
		{Kind: "link", Raw: "ss://YWVzLTI1Ni1nY206c2VjcmV0cGFzcw#name"},
		{Kind: "wireguard", Raw: "[Interface]\nPrivateKey = SECRETKEY\n[Peer]\nEndpoint = wg.example.com:51820\n"},
	}
	for _, s := range cases {
		m := ViewSource(s).Masked
		for _, part := range []string{"eyJpZCI6", "YWVzLTI1", "SECRETKEY", "secretpass", "wg.example.com", "#name"} {
			if strings.Contains(m, part) {
				t.Errorf("%s masked %q leaks %q", s.Kind, m, part)
			}
		}
	}
	if m := ViewSource(cases[0]).Masked; m != "vmess://…" {
		t.Errorf("got %q", m)
	}
}

func TestViewSource_MaskIPv6(t *testing.T) {
	v := ViewSource(Source{Kind: "link", Raw: "vless://u@[2001:db8::1]:443",
		Nodes: []links.Node{node("x", "2001:db8::1", 443)}})
	if v.Masked != "vless://…@[2001:db8::1]:443" {
		t.Fatalf("%q", v.Masked)
	}
}

func TestNoteFolderUpsertAndCap(t *testing.T) {
	st := State{Profiles: []Profile{{Name: "office"}, {Name: "other"}}}
	t0 := time.Date(2026, 11, 30, 12, 0, 0, 0, time.UTC)
	for i := 0; i < 5; i++ {
		st.NoteFolder(FolderMark{Path: fmt.Sprintf("/p/%d", i), Profile: "office", SeenAt: t0.Add(time.Duration(i) * time.Minute)}, 3)
	}
	if len(st.Folders) != 3 {
		t.Fatalf("cap: %d", len(st.Folders))
	}
	got := st.FoldersNewestFirst()
	if got[0].Path != "/p/4" || got[2].Path != "/p/2" {
		t.Fatalf("oldest dropped: %+v", got)
	}
	st.NoteFolder(FolderMark{Path: "/p/2", Profile: "other", SeenAt: t0.Add(time.Hour)}, 3)
	if len(st.Folders) != 3 || st.FoldersNewestFirst()[0].Profile != "other" {
		t.Fatalf("upsert: %+v", st.Folders)
	}
	if !st.ForgetFolder("/p/2") || st.ForgetFolder("/p/2") || len(st.Folders) != 2 {
		t.Fatalf("forget: %+v", st.Folders)
	}
}

func TestCleanFolderPath(t *testing.T) {
	for in, want := range map[string]string{"/a/b/": "/a/b", "/a/./b/../c": "/a/c", "/": "/"} {
		if got, ok := CleanFolderPath(in); !ok || got != want {
			t.Errorf("%q -> %q %v", in, got, ok)
		}
	}
	for _, bad := range []string{"", "a/b", "/a\nb", "/a\rb", "/a\x00b", "/" + strings.Repeat("x", 1024), "/\xff", "/a\tb", "/a\x1b[0m", "/a\x7f", "/a\u0085b"} {
		if _, ok := CleanFolderPath(bad); ok {
			t.Errorf("%q accepted", bad)
		}
	}
}

func TestValidateFoldersAndPrune(t *testing.T) {
	st := State{Profiles: []Profile{{Name: "office"}}, Folders: []FolderMark{{Path: "/a", Profile: "office"}, {Path: "/b", Profile: "gone"}}}
	if err := ValidateFolders(st, 10); err != nil {
		t.Fatal(err)
	}
	st.PruneFolders()
	if len(st.Folders) != 1 || st.Folders[0].Path != "/a" {
		t.Fatalf("prune: %+v", st.Folders)
	}
	for _, bad := range []State{
		{Folders: []FolderMark{{Path: "/a/", Profile: "office"}}},
		{Folders: []FolderMark{{Path: "/a", Profile: "Bad"}}},
		{Folders: []FolderMark{{Path: "/a", Profile: "office"}, {Path: "/a", Profile: "office"}}},
	} {
		if ValidateFolders(bad, 10) == nil {
			t.Errorf("accepted %+v", bad.Folders)
		}
	}
	if ValidateFolders(State{Folders: make([]FolderMark, 3)}, 2) == nil {
		t.Error("over the cap accepted")
	}
}

// Bindings saved before they were validated must not block later state-only
// saves: Load keeps the valid ones (newest per label, within the cap).
func TestStore_LoadDropsInvalidBrowsers(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.json")
	long := strings.Repeat("x", MaxBrowserLabel+1)
	raw := `{"version":1,"browsers":[
	 {"label":"ok","profile":"office","seen_at":"2026-11-01T00:00:00Z"},
	 {"label":"` + long + `","profile":"","seen_at":"2026-11-01T00:00:00Z"},
	 {"label":"bad profile","profile":"Not Slug","seen_at":"2026-11-01T00:00:00Z"},
	 {"label":"ok","profile":"","seen_at":"2026-11-02T00:00:00Z"}
	]}`
	if err := os.WriteFile(path, []byte(raw), 0o600); err != nil {
		t.Fatal(err)
	}
	st, err := NewStore(path).Load()
	if err != nil {
		t.Fatal(err)
	}
	if err := ValidateBrowsers(st, MaxBrowsers); err != nil {
		t.Fatalf("loaded state does not validate: %v", err)
	}
	if len(st.Browsers) != 1 || st.Browsers[0].Label != "ok" || st.Browsers[0].Profile != "" {
		t.Fatalf("browsers = %+v", st.Browsers)
	}
}

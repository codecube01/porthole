package api

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"testing/fstest"
	"time"

	"github.com/codecube01/porthole/internal/health"
	"github.com/codecube01/porthole/internal/links"
	"github.com/codecube01/porthole/internal/redact"
	"github.com/codecube01/porthole/internal/singbox"
	"github.com/codecube01/porthole/internal/state"
	"github.com/codecube01/porthole/internal/subs"
)

type fakeCore struct {
	checkErr, applyErr   error
	applies, stops, chks int
	mu                   sync.Mutex
	running              bool
}

// Apply checks first, like the supervisor: a rejected config is never installed.
func (f *fakeCore) Apply([]byte) error {
	f.chks++
	if f.checkErr != nil {
		return &singbox.CheckError{Msg: f.checkErr.Error()}
	}
	f.applies++
	if f.applyErr != nil {
		return f.applyErr
	}
	f.mu.Lock()
	f.running = true
	f.mu.Unlock()
	return nil
}
func (f *fakeCore) Stop() {
	f.stops++
	f.mu.Lock()
	f.running = false
	f.mu.Unlock()
}
func (f *fakeCore) Running() bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.running
}
func (f *fakeCore) RealityHint() bool { return false }
func (f *fakeCore) Logs() []string    { return []string{"line"} }

const (
	vlessUUID = "11111111-2222-3333-4444-555555555555"
	vlessLink = "vless://" + vlessUUID + "@example.com:443?security=tls&sni=example.com#node1"
	subPath   = "/sub/SECRETPATH123"
)

type env struct {
	t     *testing.T
	srv   *Server
	core  *fakeCore
	h     http.Handler
	store string
}

// newEnv builds a server whose UI is a placeholder (no index.html), so tests
// do not depend on what is in web/dist.
func newEnv(t *testing.T, fetch subs.Fetcher) *env {
	t.Helper()
	return newEnvUI(t, fetch, fstest.MapFS{".gitkeep": {}})
}

func newEnvUI(t *testing.T, fetch subs.Fetcher, ui fs.FS) *env {
	t.Helper()
	// Never touch real IP services or wait for sing-box in API tests.
	oldSvc, oldDelay, oldRetry := health.IPServices, recheckDelay, recheckRetry
	health.IPServices, recheckDelay, recheckRetry = []string{"http://127.0.0.1:1/"}, 0, 0
	t.Cleanup(func() { health.IPServices, recheckDelay, recheckRetry = oldSvc, oldDelay, oldRetry })
	dir := t.TempDir()
	core := &fakeCore{}
	s, err := New(Config{UIPort: 2080, Ports: state.PortRange{From: 1080, To: 1099}, DataDir: dir, UI: ui},
		state.NewStore(filepath.Join(dir, "state.json")), core, &health.Checker{}, redact.New(), fetch)
	if err != nil {
		t.Fatal(err)
	}
	return &env{t: t, srv: s, core: core, h: s.Handler(), store: filepath.Join(dir, "state.json")}
}

func (e *env) do(method, path string, body any) *httptest.ResponseRecorder {
	var rd *bytes.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		rd = bytes.NewReader(b)
	} else {
		rd = bytes.NewReader(nil)
	}
	r := httptest.NewRequest(method, path, rd)
	r.Host = "localhost:2080"
	if method != "GET" {
		r.Header.Set("Origin", "http://localhost:2080")
		if body != nil {
			r.Header.Set("Content-Type", "application/json")
		}
	}
	w := httptest.NewRecorder()
	e.h.ServeHTTP(w, r)
	return w
}

func (e *env) addLink() string {
	w := e.do("POST", "/api/sources", map[string]any{"raw": vlessLink})
	if w.Code != 200 {
		e.t.Fatalf("add source: %d %s", w.Code, w.Body)
	}
	var v state.SourceView
	json.Unmarshal(w.Body.Bytes(), &v)
	return v.ID
}

func profileBody(src, name string, ports ...int) map[string]any {
	return map[string]any{"name": name, "ports": ports, "mode": "node",
		"nodes": []map[string]any{{"source_id": src, "name": "node1", "server": "example.com", "port": 443}}}
}

// The UI must not be framed by another site (clickjacking): every response,
// pages, API and refusals alike, forbids framing.
func TestNoFraming(t *testing.T) {
	e := newEnv(t, nil)
	for _, c := range []struct{ path, host string }{
		{"/", "127.0.0.1:2080"},
		{"/api/profiles", "localhost:2080"},
		{"/api/profiles", "evil.com"},
	} {
		r := httptest.NewRequest("GET", c.path, nil)
		r.Host = c.host
		w := httptest.NewRecorder()
		e.h.ServeHTTP(w, r)
		if got := w.Header().Get("X-Frame-Options"); got != "DENY" {
			t.Errorf("%s %s: X-Frame-Options = %q", c.host, c.path, got)
		}
		if got := w.Header().Get("Content-Security-Policy"); got != "frame-ancestors 'none'" {
			t.Errorf("%s %s: Content-Security-Policy = %q", c.host, c.path, got)
		}
	}
}

func TestGuard(t *testing.T) {
	e := newEnv(t, nil)
	req := func(method, path, host, origin string, body string) int {
		r := httptest.NewRequest(method, path, strings.NewReader(body))
		r.Host = host
		if origin != "" {
			r.Header.Set("Origin", origin)
		}
		if body != "" {
			r.Header.Set("Content-Type", "application/json")
		}
		w := httptest.NewRecorder()
		e.h.ServeHTTP(w, r)
		return w.Code
	}
	if c := req("GET", "/api/profiles", "evil.com", "", ""); c != 421 {
		t.Fatalf("bad host: %d", c)
	}
	if c := req("POST", "/api/profiles", "localhost:2080", "http://evil.com", "{}"); c != 403 {
		t.Fatalf("bad origin: %d", c)
	}
	if c := req("POST", "/api/profiles", "localhost:2080", "", "{}"); c != 403 {
		t.Fatalf("no origin: %d", c)
	}
	if c := req("POST", "/api/browsers", "127.0.0.1:2080", "chrome-extension://abc", `{"label":"L","profile":"office"}`); c != 200 {
		t.Fatalf("extension: %d", c)
	}
	if c := req("POST", "/api/profiles", "127.0.0.1:2080", "chrome-extension://abc", "{}"); c != 403 {
		t.Fatalf("extension on other path: %d", c)
	}
	if c := req("GET", "/api/profiles", "localhost:2080", "", ""); c != 200 {
		t.Fatalf("GET: %d", c)
	}
	// form-style CSRF variant with the right origin
	r := httptest.NewRequest("POST", "/api/profiles", strings.NewReader("a=b"))
	r.Host = "localhost:2080"
	r.Header.Set("Origin", "http://localhost:2080")
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	w := httptest.NewRecorder()
	e.h.ServeHTTP(w, r)
	if w.Code != 415 {
		t.Fatalf("form post: %d", w.Code)
	}
}

func TestProfiles_CRUD(t *testing.T) {
	e := newEnv(t, nil)
	src := e.addLink()
	if w := e.do("POST", "/api/profiles", profileBody(src, "office", 1080, 1081)); w.Code != 200 {
		t.Fatalf("create: %d %s", w.Code, w.Body)
	}
	if e.core.applies != 1 {
		t.Fatalf("applies=%d", e.core.applies)
	}
	w := e.do("GET", "/api/profiles", nil)
	var ps []map[string]any
	json.Unmarshal(w.Body.Bytes(), &ps)
	if len(ps) != 1 || ps[0]["name"] != "office" {
		t.Fatalf("list: %s", w.Body)
	}
	if _, has := ps[0]["cached"]; has {
		t.Fatal("cached leaked")
	}
	if w := e.do("PUT", "/api/profiles/office", profileBody(src, "other", 1080)); w.Code != 400 {
		t.Fatalf("rename: %d", w.Code)
	}
	if w := e.do("DELETE", "/api/profiles/office", nil); w.Code != 200 {
		t.Fatalf("delete: %d %s", w.Code, w.Body)
	}
	if e.core.stops == 0 {
		t.Fatal("Stop not called at 0 profiles")
	}
	w = e.do("GET", "/api/profiles", nil)
	if strings.TrimSpace(w.Body.String()) != "[]" {
		t.Fatalf("after delete: %s", w.Body)
	}
}

func TestAddSource_BrokenLink400(t *testing.T) {
	e := newEnv(t, nil)
	w := e.do("POST", "/api/sources", map[string]any{"raw": "vless://x@example.com"})
	if w.Code != 400 || !strings.Contains(w.Body.String(), "port") {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	if body := e.do("GET", "/api/sources", nil).Body.String(); strings.TrimSpace(body) != "[]" {
		t.Fatalf("sources: %s", body)
	}
	if _, err := os.Stat(e.store); err == nil {
		t.Fatal("state.json created")
	}
}

func TestApply_CheckFailKeepsState(t *testing.T) {
	e := newEnv(t, nil)
	src := e.addLink()
	before, err := os.ReadFile(e.store)
	if err != nil {
		t.Fatal(err)
	}
	e.core.checkErr = errors.New("boom")
	w := e.do("POST", "/api/profiles", profileBody(src, "office", 1080))
	if w.Code != 400 || !strings.Contains(w.Body.String(), "boom") {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	after, _ := os.ReadFile(e.store)
	if !bytes.Equal(before, after) {
		t.Fatal("state.json changed")
	}
	if e.core.applies != 0 {
		t.Fatal("Apply called")
	}
	if strings.TrimSpace(e.do("GET", "/api/profiles", nil).Body.String()) != "[]" {
		t.Fatal("memory changed")
	}
}

func TestDeleteSource_InUse409(t *testing.T) {
	e := newEnv(t, nil)
	src := e.addLink()
	e.do("POST", "/api/profiles", profileBody(src, "office", 1080))
	w := e.do("DELETE", "/api/sources/"+src, nil)
	var out struct{ Profiles []string }
	json.Unmarshal(w.Body.Bytes(), &out)
	if w.Code != 409 || len(out.Profiles) != 1 || out.Profiles[0] != "office" {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
}

func fakeSub(body string, err error) subs.Fetcher {
	return func(ctx context.Context, url string) ([]byte, error) { return []byte(body), err }
}

func TestSources_NoSecretsInResponses(t *testing.T) {
	e := newEnv(t, fakeSub(strings.Join([]string{
		"vless://aaaaaaaa-2222-3333-4444-555555555555@sub.example.com:443?security=tls&sni=sub.example.com#s1",
	}, "\n"), nil))
	src := e.addLink()
	w := e.do("POST", "/api/sources", map[string]any{"raw": "https://panel.example.com" + subPath})
	if w.Code != 200 {
		t.Fatalf("sub: %d %s", w.Code, w.Body)
	}
	e.do("POST", "/api/profiles", profileBody(src, "office", 1080))
	for _, p := range []string{"/api/sources", "/api/profiles", "/api/logs"} {
		b := e.do("GET", p, nil).Body.String()
		for _, secret := range []string{vlessUUID, "aaaaaaaa-2222", "SECRETPATH123"} {
			if strings.Contains(b, secret) {
				t.Fatalf("%s leaks %s: %s", p, secret, b)
			}
		}
	}
	if b := w.Body.String(); strings.Contains(b, "SECRETPATH123") {
		t.Fatalf("POST leaks: %s", b)
	}
}

func TestSubscription_NoNodes400AndRefreshError(t *testing.T) {
	e := newEnv(t, fakeSub("", errors.New("dial https://x/SECRET")))
	w := e.do("POST", "/api/sources", map[string]any{"raw": "https://panel.example.com/SECRET"})
	if w.Code != 400 || strings.Contains(w.Body.String(), "SECRET") {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
}

func TestRefresh_FailureKeepsNodes(t *testing.T) {
	ok := true
	e := newEnv(t, func(ctx context.Context, url string) ([]byte, error) {
		if ok {
			return []byte("vless://aaaaaaaa-2222-3333-4444-555555555555@sub.example.com:443?security=tls#s1"), nil
		}
		return nil, errors.New("down")
	})
	w := e.do("POST", "/api/sources", map[string]any{"raw": "https://panel.example.com/x"})
	var v state.SourceView
	json.Unmarshal(w.Body.Bytes(), &v)
	ok = false
	w = e.do("POST", "/api/sources/"+v.ID+"/refresh", nil)
	var r state.SourceView
	json.Unmarshal(w.Body.Bytes(), &r)
	if w.Code != 200 || r.LastError == "" || len(r.Nodes) != 1 {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
}

func TestValidationErrorsAre400(t *testing.T) {
	e := newEnv(t, nil)
	src := e.addLink()
	e.do("POST", "/api/profiles", profileBody(src, "office", 1080))
	w := e.do("POST", "/api/profiles", profileBody(src, "other", 1080))
	if w.Code != 400 || !strings.Contains(w.Body.String(), "office") {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
}

func TestMetaSnippetsLaunchBrowsers(t *testing.T) {
	e := newEnv(t, nil)
	src := e.addLink()
	e.do("POST", "/api/profiles", profileBody(src, "office", 1080))
	if b := e.do("GET", "/api/meta", nil).Body.String(); !strings.Contains(b, "1080-1099") {
		t.Fatal(b)
	}
	if b := e.do("GET", "/api/profiles/office/snippets", nil).Body.String(); !strings.Contains(b, "127.0.0.1:1080") {
		t.Fatal(b)
	}
	if w := e.do("PUT", "/api/profiles/office/launch", map[string]any{"browser": "chrome", "extra_args": "--lang=en"}); w.Code != 200 {
		t.Fatal(w.Body)
	}
	if b := e.do("GET", "/api/profiles/office/launch?browser=chrome&os=mac", nil).Body.String(); !strings.Contains(b, "--lang=en") {
		t.Fatal(b)
	}
	e.do("POST", "/api/browsers", map[string]any{"label": "L", "profile": "office"})
	e.do("POST", "/api/browsers", map[string]any{"label": "L", "profile": "office"})
	var bs []state.BrowserBinding
	json.Unmarshal(e.do("GET", "/api/browsers", nil).Body.Bytes(), &bs)
	if len(bs) != 1 {
		t.Fatalf("%v", bs)
	}
}

func TestDeleteBrowser(t *testing.T) {
	e := newEnv(t, nil)
	e.do("POST", "/api/browsers", map[string]any{"label": "work chrome", "profile": "office"})
	e.do("POST", "/api/browsers", map[string]any{"label": "other", "profile": ""})

	// same-origin guard applies: the extension exception covers only POST /api/browsers
	r := httptest.NewRequest("DELETE", "/api/browsers/other", nil)
	r.Host = "127.0.0.1:2080"
	r.Header.Set("Origin", "chrome-extension://abc")
	w := httptest.NewRecorder()
	e.h.ServeHTTP(w, r)
	if w.Code != 403 {
		t.Fatalf("extension origin: %d", w.Code)
	}

	if w := e.do("DELETE", "/api/browsers/work%20chrome", nil); w.Code != 200 || !strings.Contains(w.Body.String(), `"deleted":"work chrome"`) {
		t.Fatalf("delete: %d %s", w.Code, w.Body)
	}
	if w := e.do("DELETE", "/api/browsers/work%20chrome", nil); w.Code != 404 {
		t.Fatalf("missing: %d %s", w.Code, w.Body)
	}
	var bs []state.BrowserBinding
	json.Unmarshal(e.do("GET", "/api/browsers", nil).Body.Bytes(), &bs)
	if len(bs) != 1 || bs[0].Label != "other" {
		t.Fatalf("left: %v", bs)
	}
}

func TestSPA(t *testing.T) {
	e := newEnv(t, nil)
	w := e.do("GET", "/", nil)
	if w.Code != 200 || !strings.Contains(w.Body.String(), "UI not built") {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	if w := e.do("GET", "/api/nope", nil); w.Code != 404 {
		t.Fatal(w.Code)
	}
}

func TestSPA_WithBuild(t *testing.T) {
	ui := fstest.MapFS{
		"index.html":    {Data: []byte("<html>INDEX</html>")},
		"assets/app.js": {Data: []byte("JS")},
	}
	e := newEnvUI(t, nil, ui)
	for path, want := range map[string]string{"/": "INDEX", "/sources/42": "INDEX", "/assets/app.js": "JS"} {
		w := e.do("GET", path, nil)
		if w.Code != 200 || !strings.Contains(w.Body.String(), want) || strings.Contains(w.Body.String(), "UI not built") {
			t.Fatalf("%s: %d %s", path, w.Code, w.Body)
		}
	}
	if w := e.do("GET", "/assets/", nil); w.Code != 200 || !strings.Contains(w.Body.String(), "INDEX") {
		t.Fatalf("/assets/ listed or missing: %d %s", w.Code, w.Body)
	}
	if w := e.do("GET", "/api/nope", nil); w.Code != 404 {
		t.Fatal(w.Code)
	}
}

func TestApplyFailure500ThenRetryAppliesAgain(t *testing.T) {
	e := newEnv(t, nil)
	src := e.addLink()
	before, _ := os.ReadFile(e.store)
	e.core.applyErr = errors.New("start failed")
	if w := e.do("POST", "/api/profiles", profileBody(src, "office", 1080)); w.Code != 500 {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	if after, _ := os.ReadFile(e.store); !bytes.Equal(before, after) {
		t.Fatal("state.json changed")
	}
	e.core.applyErr = nil
	n := e.core.applies
	if w := e.do("POST", "/api/profiles", profileBody(src, "office", 1080)); w.Code != 200 {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	if e.core.applies != n+1 {
		t.Fatal("identical mutation after failed Apply did not Apply again")
	}
}

func TestIdenticalConfigSkipOnlyWhenRunning(t *testing.T) {
	e := newEnv(t, nil)
	src := e.addLink()
	e.do("POST", "/api/profiles", profileBody(src, "office", 1080))
	n := e.core.applies
	same := func() {
		if w := e.do("PUT", "/api/profiles/office", profileBody(src, "office", 1080)); w.Code != 200 {
			t.Fatalf("put: %d %s", w.Code, w.Body)
		}
	}
	same()
	if e.core.applies != n {
		t.Fatal("applied although config unchanged and core running")
	}
	e.core.mu.Lock()
	e.core.running = false
	e.core.mu.Unlock()
	same()
	if e.core.applies != n+1 {
		t.Fatal("skipped Apply while core not running")
	}
}

func TestRefresh_FailureDoesNotClobberNewerNodes(t *testing.T) {
	const newer = "vless://bbbbbbbb-2222-3333-4444-555555555555@new.example.com:443?security=tls#n2"
	var e *env
	phase := "ok"
	e = newEnv(t, func(ctx context.Context, url string) ([]byte, error) {
		switch phase {
		case "ok":
			return []byte("vless://aaaaaaaa-2222-3333-4444-555555555555@sub.example.com:443?security=tls#s1"), nil
		}
		// a concurrent refresh lands between our fetch and our apply
		n, _ := parseNodes(newer)
		e.srv.mutate(func(st *state.State) error {
			st.Sources[0].Nodes = n
			return nil
		})
		return nil, errors.New("down")
	})
	w := e.do("POST", "/api/sources", map[string]any{"raw": "https://panel.example.com/x"})
	var v state.SourceView
	json.Unmarshal(w.Body.Bytes(), &v)
	phase = "fail"
	w = e.do("POST", "/api/sources/"+v.ID+"/refresh", nil)
	var r state.SourceView
	json.Unmarshal(w.Body.Bytes(), &r)
	if w.Code != 200 || r.LastError == "" || len(r.Nodes) != 1 || r.Nodes[0].Server != "new.example.com" {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
}

func TestRefresh_CancelledPersistsNothing(t *testing.T) {
	e := newEnv(t, func(ctx context.Context, url string) ([]byte, error) {
		return []byte("vless://aaaaaaaa-2222-3333-4444-555555555555@sub.example.com:443?security=tls#s1"), nil
	})
	w := e.do("POST", "/api/sources", map[string]any{"raw": "https://panel.example.com/x"})
	var v state.SourceView
	json.Unmarshal(w.Body.Bytes(), &v)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := e.srv.refreshSource(ctx, v.ID); err == nil {
		t.Fatal("want error")
	}
	if got := e.srv.snapshot().Sources[0].LastError; got != "" {
		t.Fatalf("LastError persisted: %q", got)
	}
}

func TestSPA_NoDirectoryListing(t *testing.T) {
	fsys := fstest.MapFS{"index.html": {Data: []byte("INDEX")}, "assets/a.js": {Data: []byte("JS")}}
	h := spaHandler(fsys)
	for path, want := range map[string]string{"/assets/": "INDEX", "/assets": "INDEX", "/assets/a.js": "JS", "/route": "INDEX"} {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest("GET", path, nil))
		if w.Code != 200 || w.Body.String() != want {
			t.Fatalf("%s: %d %q", path, w.Code, w.Body)
		}
	}
}

func parseNodes(raw string) ([]links.Node, error) { return links.ParseAny(raw) }

// After PORTHOLE_PORT_RANGE changes, stored profiles outside the new range must
// not deadlock writes: each can be deleted or fixed up on its own.
func TestPortRangeChange_PreexistingViolationsDoNotBlock(t *testing.T) {
	e := newEnv(t, nil)
	src := e.addLink()
	for name, port := range map[string]int{"a": 1080, "b": 1081} {
		if w := e.do("POST", "/api/profiles", profileBody(src, name, port)); w.Code != 200 {
			t.Fatalf("create %s: %d %s", name, w.Code, w.Body)
		}
	}
	// restart with a range that excludes both
	core := &fakeCore{}
	var logs []string
	s, err := New(Config{UIPort: 2080, Ports: state.PortRange{From: 1090, To: 1099}, UI: fstest.MapFS{".gitkeep": {}}},
		state.NewStore(e.store), core, &health.Checker{}, redact.New(), nil)
	if err != nil {
		t.Fatal(err)
	}
	s.Logf = func(f string, a ...any) { logs = append(logs, fmt.Sprintf(f, a...)) }
	if err := s.Bootstrap(); err != nil {
		t.Fatal(err)
	}
	if j := strings.Join(logs, "\n"); !strings.Contains(j, "port 1080 is outside the published range 1090-1099") {
		t.Fatalf("bootstrap log: %q", logs)
	}
	e2 := &env{t: t, srv: s, core: core, h: s.Handler(), store: e.store}

	b := e2.do("GET", "/api/profiles", nil).Body.String()
	if !strings.Contains(b, "port 1081 is outside the published range 1090-1099") {
		t.Fatalf("no warning: %s", b)
	}
	if w := e2.do("POST", "/api/browsers", map[string]any{"label": "L", "profile": "a"}); w.Code != 200 {
		t.Fatalf("heartbeat: %d %s", w.Code, w.Body)
	}
	if w := e2.do("DELETE", "/api/profiles/a", nil); w.Code != 200 {
		t.Fatalf("delete a: %d %s", w.Code, w.Body)
	}
	if w := e2.do("PUT", "/api/profiles/b", profileBody(src, "b", 1090)); w.Code != 200 {
		t.Fatalf("fix b: %d %s", w.Code, w.Body)
	}
	if b := e2.do("GET", "/api/profiles", nil).Body.String(); strings.Contains(b, "outside") {
		t.Fatalf("warning kept: %s", b)
	}
	// new out-of-range ports are still refused
	if w := e2.do("PUT", "/api/profiles/b", profileBody(src, "b", 1085)); w.Code != 400 {
		t.Fatalf("new out-of-range port: %d %s", w.Code, w.Body)
	}
}

func TestProfiles_ClashPortRejected(t *testing.T) {
	e := newEnv(t, nil)
	src := e.addLink()
	e.srv.cfg.Ports = state.PortRange{From: 9000, To: 9100}
	w := e.do("POST", "/api/profiles", profileBody(src, "office", 9090))
	if w.Code != 400 || !strings.Contains(w.Body.String(), "clash_api") {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
}

func TestProfiles_SaveRechecksAndDeleteDropsStatus(t *testing.T) {
	e := newEnv(t, nil)
	src := e.addLink()
	if w := e.do("POST", "/api/profiles", profileBody(src, "office", 1080)); w.Code != 200 {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	deadline := time.Now().Add(15 * time.Second)
	for e.srv.checker.Get("office").CheckedAt.IsZero() {
		if time.Now().After(deadline) {
			t.Fatal("no status after create")
		}
		time.Sleep(20 * time.Millisecond)
	}
	if w := e.do("DELETE", "/api/profiles/office", nil); w.Code != 200 {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	if s := e.srv.checker.Get("office"); s.State != "" {
		t.Fatalf("status kept: %+v", s)
	}
}

// A node that vanished from its subscription is kept on its cached version;
// the profile must stay editable, but unknown refs are still refused.
func TestPutProfile_CachedVanishedNodeAccepted(t *testing.T) {
	body := "vless://aaaaaaaa-2222-3333-4444-555555555555@sub.example.com:443?security=tls#s1"
	e := newEnv(t, func(ctx context.Context, url string) ([]byte, error) { return []byte(body), nil })
	w := e.do("POST", "/api/sources", map[string]any{"raw": "https://panel.example.com/x"})
	var v state.SourceView
	json.Unmarshal(w.Body.Bytes(), &v)
	ref := map[string]any{"source_id": v.ID, "name": "s1", "server": "sub.example.com", "port": 443}
	prof := func(port int, refs ...map[string]any) map[string]any {
		return map[string]any{"name": "office", "ports": []int{port}, "mode": "node", "nodes": refs}
	}
	if w := e.do("POST", "/api/profiles", prof(1080, ref)); w.Code != 200 {
		t.Fatalf("create: %d %s", w.Code, w.Body)
	}
	body = "vless://aaaaaaaa-2222-3333-4444-555555555555@other.example.com:443?security=tls#s2"
	if w := e.do("POST", "/api/sources/"+v.ID+"/refresh", nil); w.Code != 200 {
		t.Fatalf("refresh: %d %s", w.Code, w.Body)
	}
	if w := e.do("PUT", "/api/profiles/office", prof(1081, ref)); w.Code != 200 || !strings.Contains(w.Body.String(), "missing from source") {
		t.Fatalf("edit cached: %d %s", w.Code, w.Body)
	}
	ghost := map[string]any{"source_id": v.ID, "name": "ghost", "server": "ghost.example.com", "port": 443}
	if w := e.do("PUT", "/api/profiles/office", prof(1081, ghost)); w.Code != 400 || !strings.Contains(w.Body.String(), "ghost") {
		t.Fatalf("ghost: %d %s", w.Code, w.Body)
	}
}

func TestProfileConnections(t *testing.T) {
	e := newEnv(t, nil)
	src := e.addLink()
	if w := e.do("POST", "/api/profiles", profileBody(src, "office", 1080, 1081)); w.Code != 200 {
		t.Fatalf("create: %d %s", w.Code, w.Body)
	}
	conn := func(inbound, host, ip, port string, up, down int, start string) string {
		return fmt.Sprintf(`{"metadata":{"type":"mixed/%s","network":"tcp","host":%q,"destinationIP":%q,"destinationPort":%q,"sourceIP":"172.20.0.1"},"chains":["n-office-0"],"upload":%d,"download":%d,"start":%q}`,
			inbound, host, ip, port, up, down, start)
	}
	body := `{"connections":[` + strings.Join([]string{
		conn("in-office-1080", "gitlab.example.com", "203.0.113.1", "443", 10, 100, "2026-11-30T10:00:05Z"),
		conn("in-office-1081", "gitlab.example.com", "203.0.113.1", "443", 20, 200, "2026-11-30T10:00:01Z"),
		conn("in-office-1080", "", "198.51.100.9", "22", 5000, 5000, "2026-11-30T10:01:00Z"),
		conn("in-office-1080", "api.example.com", "203.0.113.2", "443", 1, 1, "2026-11-30T10:02:00Z"),
		conn("in-other-1082", "secret.example.com", "203.0.113.3", "443", 1, 1, "2026-11-30T10:02:00Z"),
	}, ",") + `],"uploadTotal":0,"downloadTotal":0}`
	fail := false
	clash := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if fail || r.URL.Path != "/connections" {
			http.Error(w, "boom", 500)
			return
		}
		w.Write([]byte(body))
	}))
	t.Cleanup(clash.Close)
	e.srv.clash = singbox.Clash{Base: clash.URL}

	var v connsView
	w := e.do("GET", "/api/profiles/office/connections", nil)
	if w.Code != 200 {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	json.Unmarshal(w.Body.Bytes(), &v)
	if v.Count != 4 || v.Upload != 5031 || v.Download != 5301 || v.Unavailable || v.More != 0 || len(v.Groups) != 2 {
		t.Fatalf("summary: %+v", v)
	}
	grp := v.Groups[0]
	if grp.Domain != "example.com" || grp.Connections != 3 || grp.Upload != 31 || grp.Download != 301 || len(grp.Hosts) != 2 ||
		!grp.Since.Equal(time.Date(2026, 11, 30, 10, 0, 1, 0, time.UTC)) {
		t.Fatalf("busiest group: %+v", grp)
	}
	g := grp.Hosts[0]
	if g.Host != "gitlab.example.com" || g.Port != "443" || g.Connections != 2 || g.Upload != 30 || g.Download != 300 ||
		!g.Since.Equal(time.Date(2026, 11, 30, 10, 0, 1, 0, time.UTC)) {
		t.Errorf("busiest: %+v", g)
	}
	if grp.Hosts[1].Host != "api.example.com" {
		t.Errorf("hosts order: %+v", grp.Hosts)
	}
	// an empty host falls back to the IP, which is its own group
	if ip := v.Groups[1]; ip.Domain != "198.51.100.9" || len(ip.Hosts) != 1 || ip.Hosts[0].Port != "22" {
		t.Errorf("ip group: %+v", ip)
	}
	if strings.Contains(w.Body.String(), "secret.example.com") || strings.Contains(w.Body.String(), "172.20.0.1") {
		t.Errorf("leaks other profiles or the source: %s", w.Body)
	}

	if w := e.do("GET", "/api/profiles/nope/connections", nil); w.Code != 404 {
		t.Errorf("unknown profile: %d", w.Code)
	}
	fail = true
	if w := e.do("GET", "/api/profiles/office/connections", nil); w.Code != 200 || !strings.Contains(w.Body.String(), `"unavailable":true`) ||
		!strings.Contains(w.Body.String(), `"groups":[]`) {
		t.Errorf("clash down: %d %s", w.Code, w.Body)
	}
	fail = false
	e.core.mu.Lock()
	e.core.running = false
	e.core.mu.Unlock()
	if w := e.do("GET", "/api/profiles/office/connections", nil); !strings.Contains(w.Body.String(), `"unavailable":true`) {
		t.Errorf("core down: %s", w.Body)
	}
}

func TestSummarizeConnsCapsGroups(t *testing.T) {
	p := state.Profile{Name: "office", Ports: []int{1080}}
	var conns []singbox.Conn
	for i := 0; i < 55; i++ {
		conns = append(conns, singbox.Conn{Inbound: "in-office-1080", Host: fmt.Sprintf("www.site%02d.example", i), Port: "443"})
	}
	v := summarizeConns(conns, p)
	if v.Count != 55 || len(v.Groups) != maxGroups || maxGroups != 50 || v.More != 5 {
		t.Fatalf("count %d groups %d more %d", v.Count, len(v.Groups), v.More)
	}
}

func TestSummarizeConnsGroups(t *testing.T) {
	p := state.Profile{Name: "office", Ports: []int{1080}}
	at := func(s int) time.Time { return time.Date(2026, 12, 1, 10, 0, s, 0, time.UTC) }
	c := func(host string, down int64, start time.Time) singbox.Conn {
		return singbox.Conn{Inbound: "in-office-1080", Host: host, Port: "443", Download: down, Start: start}
	}
	v := summarizeConns([]singbox.Conn{
		c("api.github.com", 10, at(5)),
		c("codeload.github.com", 500, at(3)),
		c("api.github.com", 10, at(4)),
		c("news.bbc.co.uk", 1, at(1)),
		c("203.0.113.9", 7, at(2)),
	}, p)
	if len(v.Groups) != 3 {
		t.Fatalf("groups: %+v", v.Groups)
	}
	gh := v.Groups[0]
	if gh.Domain != "github.com" || gh.Connections != 3 || gh.Download != 520 || !gh.Since.Equal(at(3)) || len(gh.Hosts) != 2 {
		t.Fatalf("github.com: %+v", gh)
	}
	if gh.Hosts[0].Host != "api.github.com" || gh.Hosts[1].Host != "codeload.github.com" {
		t.Fatalf("hosts by connections: %+v", gh.Hosts)
	}
	// one connection each: more bytes first
	if v.Groups[1].Domain != "203.0.113.9" || v.Groups[2].Domain != "bbc.co.uk" {
		t.Fatalf("order: %+v", v.Groups)
	}
}

func TestSiteOf(t *testing.T) {
	cases := map[string]string{
		"api.github.com":   "github.com",
		"github.com":       "github.com",
		"news.bbc.co.uk":   "bbc.co.uk",
		"203.0.113.9":      "203.0.113.9",
		"2001:db8::1":      "2001:db8::1",
		"localhost":        "localhost",
		"co.uk":            "co.uk",
		"x.y.example.test": "example.test",
	}
	for in, want := range cases {
		if got := siteOf(in); got != want {
			t.Errorf("siteOf(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestMetaHookSeenAt(t *testing.T) {
	e := newEnv(t, nil)
	at := time.Date(2026, 11, 30, 12, 0, 0, 0, time.UTC)
	e.srv.now = func() time.Time { return at }
	get := func(kind string) string {
		r := httptest.NewRequest("GET", "/api/meta", nil)
		r.Host = "localhost:2080"
		if kind != "" {
			r.Header.Set("X-Porthole-Client", kind)
		}
		w := httptest.NewRecorder()
		e.h.ServeHTTP(w, r)
		var m map[string]any
		json.Unmarshal(w.Body.Bytes(), &m)
		v, ok := m["hook_seen_at"].(string)
		if !ok {
			t.Fatalf("hook_seen_at missing: %s", w.Body)
		}
		return v
	}
	if v := get(""); v != "" {
		t.Fatalf("never seen: %q", v)
	}
	for _, bad := range []string{"hook/fish", "hook/zsh;x", "evil", "hook/", "cli2"} {
		if v := get(bad); v != "" {
			t.Fatalf("%q recorded: %q", bad, v)
		}
	}
	if v := get("cli"); v != "" {
		t.Fatalf("cli must not set hook_seen_at: %q", v)
	}
	get("hook/zsh")
	if v := get(""); v != at.Format(time.RFC3339) {
		t.Fatalf("after hook/zsh: %q", v)
	}
	later := at.Add(time.Minute)
	e.srv.now = func() time.Time { return later }
	get("hook/bash")
	if v := get(""); v != later.Format(time.RFC3339) {
		t.Fatalf("latest of hooks: %q", v)
	}
}

// After the supervisor rolled a config back, saving the same config again
// must apply it again instead of assuming it already runs.
func TestCoreRolledBackForgetsApplied(t *testing.T) {
	e := newEnv(t, nil)
	src := e.addLink()
	e.do("POST", "/api/profiles", profileBody(src, "office", 1080))
	n := e.core.applies
	e.srv.CoreRolledBack()
	if w := e.do("PUT", "/api/profiles/office", profileBody(src, "office", 1080)); w.Code != 200 {
		t.Fatalf("put: %d %s", w.Code, w.Body)
	}
	if e.core.applies != n+1 {
		t.Fatal("same config not applied again after a rollback")
	}
}

// Refreshed nodes that sing-box rejects leave the old nodes in place — and the
// source says why, instead of looking freshly refreshed with no error.
func TestRefresh_RejectedNodesRecordError(t *testing.T) {
	body := "vless://aaaaaaaa-2222-3333-4444-555555555555@sub.example.com:443?security=tls#s1"
	e := newEnv(t, func(ctx context.Context, url string) ([]byte, error) { return []byte(body), nil })
	w := e.do("POST", "/api/sources", map[string]any{"raw": "https://panel.example.com/x"})
	var v state.SourceView
	json.Unmarshal(w.Body.Bytes(), &v)
	p := map[string]any{"name": "office", "ports": []int{1080}, "mode": "node",
		"nodes": []map[string]any{{"source_id": v.ID, "name": "s1", "server": "sub.example.com", "port": 443}}}
	if w := e.do("POST", "/api/profiles", p); w.Code != 200 {
		t.Fatalf("profile: %d %s", w.Code, w.Body)
	}
	body = "vless://bbbbbbbb-2222-3333-4444-555555555555@sub.example.com:443?security=tls#s1"
	e.core.checkErr = errors.New("bad outbound")
	w = e.do("POST", "/api/sources/"+v.ID+"/refresh", nil)
	if w.Code != 400 {
		t.Fatalf("refresh: %d %s", w.Code, w.Body)
	}
	var list []state.SourceView
	json.Unmarshal(e.do("GET", "/api/sources", nil).Body.Bytes(), &list)
	if len(list) != 1 || !strings.Contains(list[0].LastError, "bad outbound") {
		t.Fatalf("last error not recorded: %+v", list)
	}
	if !list[0].UpdatedAt.Equal(v.UpdatedAt) {
		t.Fatal("source looks refreshed although the new nodes were rejected")
	}
	st, _ := state.NewStore(e.store).Load()
	if st.Sources[0].LastError == "" {
		t.Fatal("error not persisted")
	}
}

// A save runs `sing-box check` once (inside Apply), not twice under the lock.
func TestSaveChecksOnce(t *testing.T) {
	e := newEnv(t, nil)
	src := e.addLink()
	n := e.core.chks
	if w := e.do("POST", "/api/profiles", profileBody(src, "office", 1080)); w.Code != 200 {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	if got := e.core.chks - n; got != 1 {
		t.Fatalf("sing-box check ran %d times", got)
	}
}

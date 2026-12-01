package api

import (
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/codecube01/porthole/internal/state"
)

func (e *env) getWithDir(dir, profile string) int { return e.report("hook/zsh", dir, profile) }

func (e *env) report(client, dir, profile string) int {
	r := httptest.NewRequest("GET", "/api/profiles", nil)
	r.Host = "localhost:2080"
	r.Header.Set("X-Porthole-Client", client)
	r.Header.Set("X-Porthole-Dir", dir)
	r.Header.Set("X-Porthole-Profile", profile)
	w := httptest.NewRecorder()
	e.h.ServeHTTP(w, r)
	return w.Code
}

func (e *env) folders() []state.FolderMark {
	w := e.do("GET", "/api/folders", nil)
	if w.Code != 200 {
		e.t.Fatalf("GET /api/folders: %d %s", w.Code, w.Body)
	}
	var out []state.FolderMark
	if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil {
		e.t.Fatal(err)
	}
	return out
}

func TestFoldersReportedByHook(t *testing.T) {
	e := newEnv(t, nil)
	src := e.addLink()
	if w := e.do("POST", "/api/profiles", profileBody(src, "office", 1080)); w.Code != 200 {
		t.Fatalf("create profile: %d %s", w.Code, w.Body)
	}
	if got := e.folders(); len(got) != 0 {
		t.Fatalf("fresh list: %v", got)
	}
	applies := e.core.applies
	at := time.Date(2026, 11, 30, 12, 0, 0, 0, time.UTC)
	e.srv.now = func() time.Time { return at }

	if c := e.getWithDir("/Users/me/code/acme", "office"); c != 200 {
		t.Fatalf("hook call: %d", c)
	}
	// escaped path (space, non-ASCII) comes back unescaped and cleaned
	e.srv.now = func() time.Time { return at.Add(time.Minute) }
	e.getWithDir("/Users/me/My%20Projects/%D0%BF%D1%80%D0%BE%D0%B5%D0%BA%D1%82/", "office")

	// ignored: relative, line break, NUL, too long, unknown profile, bad escape, no profile
	for _, bad := range [][2]string{
		{"code/acme", "office"}, {"/a%0Ab", "office"}, {"/a%00b", "office"}, {"/" + strings.Repeat("a", 1100), "office"},
		{"/a%09b", "office"}, {"/a%7Fb", "office"}, {"/a%1B[31mb", "office"}, {"/a%C2%85b", "office"},
		{"/Users/me/other", "nope"}, {"/bad%zz", "office"}, {"/Users/me/x", ""},
	} {
		if c := e.getWithDir(bad[0], bad[1]); c != 200 {
			t.Fatalf("%v: the call itself must still work, got %d", bad, c)
		}
	}
	got := e.folders()
	if len(got) != 2 || got[0].Path != "/Users/me/My Projects/проект" || got[1].Path != "/Users/me/code/acme" {
		t.Fatalf("folders newest first: %+v", got)
	}
	if got[1].Profile != "office" || got[1].Source != "terminal" || !got[1].SeenAt.Equal(at) {
		t.Fatalf("entry: %+v", got[1])
	}
	if e.core.applies != applies {
		t.Fatalf("recording a folder must not reload sing-box: applies %d -> %d", applies, e.core.applies)
	}

	// a repeat within 5 minutes is not saved again
	e.srv.now = func() time.Time { return at.Add(2 * time.Minute) }
	e.getWithDir("/Users/me/code/acme", "office")
	if got := e.folders(); got[0].Path != "/Users/me/My Projects/проект" {
		t.Fatalf("fresh repeat saved: %+v", got)
	}
	// later, an upsert by path moves it to the top
	e.srv.now = func() time.Time { return at.Add(10 * time.Minute) }
	e.getWithDir("/Users/me/code/acme", "office")
	if got := e.folders(); len(got) != 2 || got[0].Path != "/Users/me/code/acme" {
		t.Fatalf("after upsert: %+v", got)
	}

	// persisted
	st, err := state.NewStore(e.store).Load()
	if err != nil || len(st.Folders) != 2 {
		t.Fatalf("persisted folders: %v %+v", err, st.Folders)
	}

	// forget
	if w := e.do("DELETE", "/api/folders?path=/Users/me/code/acme", nil); w.Code != 200 {
		t.Fatalf("delete: %d %s", w.Code, w.Body)
	}
	if w := e.do("DELETE", "/api/folders?path=/Users/me/code/acme", nil); w.Code != 404 {
		t.Fatalf("second delete: %d", w.Code)
	}
	if w := e.do("DELETE", "/api/folders?path=relative", nil); w.Code != 400 {
		t.Fatalf("relative delete: %d", w.Code)
	}
	if got := e.folders(); len(got) != 1 {
		t.Fatalf("after delete: %+v", got)
	}

	// DELETE needs the same-origin guard
	r := httptest.NewRequest("DELETE", "/api/folders?path=/Users/me/My%20Projects/x", nil)
	r.Host = "localhost:2080"
	r.Header.Set("Origin", "http://evil.example")
	w := httptest.NewRecorder()
	e.h.ServeHTTP(w, r)
	if w.Code != 403 {
		t.Fatalf("cross-origin delete: %d", w.Code)
	}
}

func TestFolderNotesNeverTouchSingBox(t *testing.T) {
	e := newEnv(t, nil)
	src := e.addLink()
	if w := e.do("POST", "/api/profiles", profileBody(src, "office", 1080)); w.Code != 200 {
		t.Fatalf("create profile: %d %s", w.Code, w.Body)
	}
	// the core crashed: not running, nothing known to be applied
	e.core.Stop()
	e.srv.mu.Lock()
	e.srv.applied = nil
	e.srv.mu.Unlock()
	chks, applies, stops := e.core.chks, e.core.applies, e.core.stops

	e.getWithDir("/Users/me/code/acme", "office")
	if got := e.folders(); len(got) != 1 {
		t.Fatalf("not recorded: %+v", got)
	}
	if w := e.do("DELETE", "/api/folders?path=/Users/me/code/acme", nil); w.Code != 200 {
		t.Fatalf("delete: %d", w.Code)
	}
	if e.core.chks != chks || e.core.applies != applies || e.core.stops != stops {
		t.Fatalf("core touched: check %d->%d apply %d->%d stop %d->%d", chks, e.core.chks, applies, e.core.applies, stops, e.core.stops)
	}
}

func TestDeletingProfilePrunesFolders(t *testing.T) {
	e := newEnv(t, nil)
	src := e.addLink()
	for _, n := range []string{"office", "other"} {
		port := 1080
		if n == "other" {
			port = 1081
		}
		if w := e.do("POST", "/api/profiles", profileBody(src, n, port)); w.Code != 200 {
			t.Fatalf("create %s: %d %s", n, w.Code, w.Body)
		}
	}
	e.getWithDir("/a", "office")
	e.getWithDir("/b", "other")
	if w := e.do("DELETE", "/api/profiles/other", nil); w.Code != 200 {
		t.Fatalf("delete profile: %d %s", w.Code, w.Body)
	}
	if got := e.folders(); len(got) != 1 || got[0].Path != "/a" {
		t.Fatalf("after delete: %+v", got)
	}
	st, _ := state.NewStore(e.store).Load()
	if len(st.Folders) != 1 {
		t.Fatalf("persisted: %+v", st.Folders)
	}
	// GET filters stale entries even if they are in the file
	e.srv.mu.Lock()
	e.srv.st.Folders = append(e.srv.st.Folders, state.FolderMark{Path: "/c", Profile: "gone", Source: "terminal"})
	e.srv.mu.Unlock()
	if got := e.folders(); len(got) != 1 {
		t.Fatalf("stale entry listed: %+v", got)
	}
}

func TestHookSeenAtSurvivesRestartViaFolders(t *testing.T) {
	e := newEnv(t, nil)
	src := e.addLink()
	if w := e.do("POST", "/api/profiles", profileBody(src, "office", 1080)); w.Code != 200 {
		t.Fatalf("create profile: %d %s", w.Code, w.Body)
	}
	meta := func(e *env) string {
		var m map[string]any
		json.Unmarshal(e.do("GET", "/api/meta", nil).Body.Bytes(), &m)
		return m["hook_seen_at"].(string)
	}
	if v := meta(e); v != "" {
		t.Fatalf("fresh: %q", v)
	}
	at := time.Date(2026, 11, 30, 12, 0, 0, 0, time.UTC)
	e.srv.now = func() time.Time { return at }
	e.getWithDir("/Users/me/code/acme", "office")

	// a new server over the same state file: memory is empty, the folder is not
	s, err := New(e.srv.cfg, state.NewStore(e.store), e.core, e.srv.checker, e.srv.red, nil)
	if err != nil {
		t.Fatal(err)
	}
	e2 := &env{t: t, srv: s, core: e.core, h: s.Handler(), store: e.store}
	if v := meta(e2); v != at.Format(time.RFC3339) {
		t.Fatalf("after restart: %q", v)
	}
	// a later hook call wins
	later := at.Add(time.Hour)
	s.now = func() time.Time { return later }
	r := httptest.NewRequest("GET", "/api/meta", nil)
	r.Host = "localhost:2080"
	r.Header.Set("X-Porthole-Client", "hook/zsh")
	e2.h.ServeHTTP(httptest.NewRecorder(), r)
	if v := meta(e2); v != later.Format(time.RFC3339) {
		t.Fatalf("later hook: %q", v)
	}
	// folders of a deleted profile don't count
	if w := e2.do("DELETE", "/api/profiles/office", nil); w.Code != 200 {
		t.Fatalf("delete: %d", w.Code)
	}
	s3, _ := New(e.srv.cfg, state.NewStore(e.store), e.core, e.srv.checker, e.srv.red, nil)
	if v := meta(&env{t: t, srv: s3, core: e.core, h: s3.Handler(), store: e.store}); v != "" {
		t.Fatalf("deleted profile's folder counted: %q", v)
	}
}

func TestLinkReportIsNotAHookSignal(t *testing.T) {
	e := newEnv(t, nil)
	src := e.addLink()
	if w := e.do("POST", "/api/profiles", profileBody(src, "office", 1080)); w.Code != 200 {
		t.Fatalf("create profile: %d %s", w.Code, w.Body)
	}
	meta := func() string {
		var m map[string]any
		json.Unmarshal(e.do("GET", "/api/meta", nil).Body.Bytes(), &m)
		return m["hook_seen_at"].(string)
	}
	at := time.Date(2026, 11, 30, 12, 0, 0, 0, time.UTC)
	e.srv.now = func() time.Time { return at }
	e.report("cli", "/Users/me/linked", "office")
	got := e.folders()
	if len(got) != 1 || got[0].Source != "link" {
		t.Fatalf("link report: %+v", got)
	}
	if v := meta(); v != "" {
		t.Fatalf("porthole link alone made the hook look seen: %q", v)
	}
	// the hook switching into it later makes it a terminal folder
	e.srv.now = func() time.Time { return at.Add(time.Minute) }
	e.getWithDir("/Users/me/linked", "office")
	if got := e.folders(); got[0].Source != "terminal" || meta() != at.Add(time.Minute).Format(time.RFC3339) {
		t.Fatalf("after hook: %+v %q", got, meta())
	}
	// a later link of the same folder keeps the hook's evidence
	e.srv.now = func() time.Time { return at.Add(time.Hour) }
	e.report("cli", "/Users/me/linked", "office")
	if got := e.folders(); got[0].Source != "terminal" || !got[0].SeenAt.Equal(at.Add(time.Minute)) {
		t.Fatalf("link overwrote the hook entry: %+v", got)
	}
	// entries saved before sources existed count as terminal ones
	e.srv.mu.Lock()
	e.srv.st.Folders = []state.FolderMark{{Path: "/old", Profile: "office", SeenAt: at.Add(2 * time.Hour)}}
	e.srv.mu.Unlock()
	if v := meta(); v != at.Add(2*time.Hour).Format(time.RFC3339) {
		t.Fatalf("legacy entry: %q", v)
	}
}

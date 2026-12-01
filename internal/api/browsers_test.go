package api

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/codecube01/porthole/internal/state"
)

func (e *env) browsers() []state.BrowserBinding {
	var bs []state.BrowserBinding
	json.Unmarshal(e.do("GET", "/api/browsers", nil).Body.Bytes(), &bs)
	return bs
}

// The extension heartbeat (every 5 min) must not render, check, apply or stop
// sing-box: browser bindings are not part of the proxy config.
func TestBrowserBindingsNeverTouchSingBox(t *testing.T) {
	e := newEnv(t, nil)
	src := e.addLink()
	if w := e.do("POST", "/api/profiles", profileBody(src, "office", 1080)); w.Code != 200 {
		t.Fatalf("create profile: %d %s", w.Code, w.Body)
	}
	e.core.Stop()
	e.srv.mu.Lock()
	e.srv.applied = nil
	e.srv.mu.Unlock()
	chks, applies, stops := e.core.chks, e.core.applies, e.core.stops

	if w := e.do("POST", "/api/browsers", map[string]any{"label": "L", "profile": "office"}); w.Code != 200 {
		t.Fatalf("post: %d %s", w.Code, w.Body)
	}
	if w := e.do("DELETE", "/api/browsers/L", nil); w.Code != 200 {
		t.Fatalf("delete: %d %s", w.Code, w.Body)
	}
	if e.core.chks != chks || e.core.applies != applies || e.core.stops != stops {
		t.Fatalf("core touched: check %d->%d apply %d->%d stop %d->%d", chks, e.core.chks, applies, e.core.applies, stops, e.core.stops)
	}
}

func TestBrowserBindingValidation(t *testing.T) {
	e := newEnv(t, nil)
	for _, c := range []struct {
		label, profile string
		code           int
	}{
		{"work", "", 200},
		{"work", "office", 200}, // an unknown tunnel is kept: the extension may know it first
		{strings.Repeat("x", 65), "", 400},
		{"tab\there", "", 400},
		{"ok", "Not A Slug", 400},
		{"ok", strings.Repeat("a", 40), 400},
	} {
		if w := e.do("POST", "/api/browsers", map[string]any{"label": c.label, "profile": c.profile}); w.Code != c.code {
			t.Errorf("%q/%q: %d %s", c.label, c.profile, w.Code, w.Body)
		}
	}
}

func TestBrowserBindingsCapped(t *testing.T) {
	e := newEnv(t, nil)
	for i := 0; i < state.MaxBrowsers+5; i++ {
		if w := e.do("POST", "/api/browsers", map[string]any{"label": fmt.Sprintf("b%03d", i), "profile": ""}); w.Code != 200 {
			t.Fatalf("post %d: %d %s", i, w.Code, w.Body)
		}
	}
	bs := e.browsers()
	if len(bs) != state.MaxBrowsers {
		t.Fatalf("kept %d, want %d", len(bs), state.MaxBrowsers)
	}
	for _, b := range bs {
		if b.Label == "b000" {
			t.Fatal("the least recently seen binding should have gone first")
		}
	}
}

func TestDeletingProfilePrunesBrowserBindings(t *testing.T) {
	e := newEnv(t, nil)
	src := e.addLink()
	for i, n := range []string{"office", "other"} {
		if w := e.do("POST", "/api/profiles", profileBody(src, n, 1080+i)); w.Code != 200 {
			t.Fatalf("create %s: %d %s", n, w.Code, w.Body)
		}
	}
	e.do("POST", "/api/browsers", map[string]any{"label": "a", "profile": "office"})
	e.do("POST", "/api/browsers", map[string]any{"label": "b", "profile": "other"})
	e.do("POST", "/api/browsers", map[string]any{"label": "c", "profile": ""})
	if w := e.do("DELETE", "/api/profiles/other", nil); w.Code != 200 {
		t.Fatalf("delete profile: %d %s", w.Code, w.Body)
	}
	var labels []string
	for _, b := range e.browsers() {
		labels = append(labels, b.Label)
	}
	if strings.Join(labels, ",") != "a,c" {
		t.Fatalf("after delete: %v", labels)
	}
}

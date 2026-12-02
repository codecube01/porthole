package api

import (
	"encoding/json"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/codecube01/porthole/internal/state"
)

type sitesResp struct {
	Sites     []state.Site `json:"sites"`
	Default   string       `json:"default"`
	PACURL    string       `json:"pac_url"`
	PACSeenAt string       `json:"pac_seen_at"`
}

func (e *env) sites() sitesResp {
	w := e.do("GET", "/api/sites", nil)
	if w.Code != 200 {
		e.t.Fatalf("GET /api/sites: %d %s", w.Code, w.Body)
	}
	var out sitesResp
	if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil {
		e.t.Fatal(err)
	}
	return out
}

func (e *env) putSites(def string, rows ...[2]string) *httptest.ResponseRecorder {
	sites := []map[string]string{}
	for _, r := range rows {
		sites = append(sites, map[string]string{"domain": r[0], "profile": r[1]})
	}
	return e.do("PUT", "/api/sites", map[string]any{"sites": sites, "default": def})
}

func (e *env) pac(hdr map[string]string) *httptest.ResponseRecorder {
	r := httptest.NewRequest("GET", "/proxy.pac", nil)
	r.Host = "127.0.0.1:2080"
	for k, v := range hdr {
		r.Header.Set(k, v)
	}
	w := httptest.NewRecorder()
	e.h.ServeHTTP(w, r)
	return w
}

func (e *env) withOffice() {
	src := e.addLink()
	if w := e.do("POST", "/api/profiles", profileBody(src, "office", 1080)); w.Code != 200 {
		e.t.Fatalf("create profile: %d %s", w.Code, w.Body)
	}
}

func TestSitesRoundTrip(t *testing.T) {
	e := newEnv(t, nil)
	e.withOffice()
	if got := e.sites(); len(got.Sites) != 0 || got.Default != "" || got.PACSeenAt != "" {
		t.Fatalf("fresh: %+v", got)
	}
	applies := e.core.applies
	w := e.putSites("office", [2]string{"HTTPS://Api.Example.com/x", "office"})
	if w.Code != 200 {
		t.Fatalf("PUT: %d %s", w.Code, w.Body)
	}
	got := e.sites()
	if len(got.Sites) != 1 || got.Sites[0] != (state.Site{Domain: "api.example.com", Profile: "office"}) || got.Default != "office" {
		t.Fatalf("after PUT: %+v", got)
	}
	if got.PACURL != "http://127.0.0.1:2080/proxy.pac" {
		t.Fatalf("pac_url = %q", got.PACURL)
	}
	if e.core.applies != applies {
		t.Fatal("saving sites must not reload sing-box")
	}
	if body := e.pac(nil).Body.String(); !strings.Contains(body, `"api.example.com"`) || !strings.Contains(body, `return "PROXY 127.0.0.1:1080";`+"\n}") {
		t.Fatalf("pac:\n%s", body)
	}
}

func TestSitesRejectsBad(t *testing.T) {
	e := newEnv(t, nil)
	e.withOffice()
	if w := e.putSites("", [2]string{"example.com", "ghost"}); w.Code != 400 {
		t.Fatalf("unknown tunnel: %d %s", w.Code, w.Body)
	}
	w := e.putSites("", [2]string{"com", "office"})
	if w.Code != 400 || !strings.Contains(w.Body.String(), `\"com\"`) {
		t.Fatalf("public suffix: %d %s", w.Code, w.Body)
	}
	if w := e.putSites("ghost"); w.Code != 400 {
		t.Fatalf("unknown default: %d %s", w.Code, w.Body)
	}
	if got := e.sites(); len(got.Sites) != 0 || got.Default != "" {
		t.Fatalf("rejected PUTs changed state: %+v", got)
	}
}

func TestDeleteProfilePrunesSites(t *testing.T) {
	e := newEnv(t, nil)
	e.withOffice()
	if w := e.putSites("office", [2]string{"example.com", "office"}); w.Code != 200 {
		t.Fatalf("PUT: %d %s", w.Code, w.Body)
	}
	if w := e.do("DELETE", "/api/profiles/office", nil); w.Code != 200 {
		t.Fatalf("DELETE: %d %s", w.Code, w.Body)
	}
	if got := e.sites(); len(got.Sites) != 0 || got.Default != "" {
		t.Fatalf("after delete: %+v", got)
	}
	if body := e.pac(nil).Body.String(); !strings.HasSuffix(body, "  return \"DIRECT\";\n}\n") || strings.Contains(body, `dnsDomainIs(host, ".example.com")`) {
		t.Fatalf("pac:\n%s", body)
	}
}

func TestPACHeaders(t *testing.T) {
	e := newEnv(t, nil)
	w := e.pac(nil)
	if w.Code != 200 {
		t.Fatalf("code %d", w.Code)
	}
	want := map[string]string{
		"Content-Type":                 "application/x-ns-proxy-autoconfig",
		"Cache-Control":                "no-store",
		"X-Content-Type-Options":       "nosniff",
		"Cross-Origin-Resource-Policy": "same-origin",
	}
	for k, v := range want {
		if got := w.Header().Get(k); got != v {
			t.Errorf("%s = %q, want %q", k, got, v)
		}
	}
	if !strings.HasPrefix(w.Body.String(), "function FindProxyForURL(url, host) {") {
		t.Fatalf("body:\n%s", w.Body)
	}
}

func TestPACRefusesCrossSite(t *testing.T) {
	e := newEnv(t, nil)
	for _, site := range []string{"cross-site", "same-site"} {
		w := e.pac(map[string]string{"Sec-Fetch-Site": site, "Sec-Fetch-Dest": "script"})
		if w.Code != 403 || strings.Contains(w.Body.String(), "FindProxyForURL") {
			t.Fatalf("%s: %d %s", site, w.Code, w.Body)
		}
	}
	for _, site := range []string{"same-origin", "none", ""} {
		if w := e.pac(map[string]string{"Sec-Fetch-Site": site}); w.Code != 200 {
			t.Fatalf("%q: %d", site, w.Code)
		}
	}
}

func savedSeenAt(t *testing.T, e *env) time.Time {
	t.Helper()
	b, err := os.ReadFile(e.store)
	if err != nil {
		t.Fatal(err)
	}
	var st state.State
	if err := json.Unmarshal(b, &st); err != nil {
		t.Fatal(err)
	}
	return st.PACSeenAt
}

func TestPACSeenThrottled(t *testing.T) {
	e := newEnv(t, nil)
	e.withOffice()
	at := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	e.srv.now = func() time.Time { return at }
	e.pac(nil)
	if got := savedSeenAt(t, e); !got.Equal(at) {
		t.Fatalf("first fetch saved %v", got)
	}
	if got := e.sites().PACSeenAt; got != "2026-12-01T10:00:00Z" {
		t.Fatalf("pac_seen_at = %q", got)
	}
	e.srv.now = func() time.Time { return at.Add(10 * time.Minute) }
	e.pac(nil)
	if got := savedSeenAt(t, e); !got.Equal(at) {
		t.Fatalf("fetch 10 min later saved %v", got)
	}
	later := at.Add(61 * time.Minute)
	e.srv.now = func() time.Time { return later }
	e.pac(nil)
	if got := savedSeenAt(t, e); !got.Equal(later) {
		t.Fatalf("fetch 61 min later saved %v", got)
	}
}

func TestPACBadHost(t *testing.T) {
	e := newEnv(t, nil)
	r := httptest.NewRequest("GET", "/proxy.pac", nil)
	r.Host = "evil.example.com"
	w := httptest.NewRecorder()
	e.h.ServeHTTP(w, r)
	if w.Code != 421 {
		t.Fatalf("code %d", w.Code)
	}
}

// pac_rev changes with the PAC's content: the extension puts it in the PAC URL
// so that Chrome, which caches the file, fetches it again after a change.
func TestSitesPACRev(t *testing.T) {
	e := newEnv(t, nil)
	e.withOffice()
	rev := func() string {
		var v map[string]any
		w := e.do("GET", "/api/sites", nil)
		json.Unmarshal(w.Body.Bytes(), &v)
		s, _ := v["pac_rev"].(string)
		return s
	}
	r1 := rev()
	if len(r1) != 12 {
		t.Fatalf("pac_rev = %q", r1)
	}
	if r := rev(); r != r1 {
		t.Fatalf("unchanged rules changed the rev: %q -> %q", r1, r)
	}
	if w := e.putSites("", [2]string{"example.org", "office"}); w.Code != 200 || !strings.Contains(w.Body.String(), `"pac_rev"`) {
		t.Fatalf("PUT: %d %s", w.Code, w.Body)
	}
	if r := rev(); r == r1 {
		t.Fatal("a new rule kept the rev")
	}
	// the query string is ignored when serving
	r := httptest.NewRequest("GET", "/proxy.pac?r="+r1, nil)
	r.Host = "127.0.0.1:2080"
	w := httptest.NewRecorder()
	e.h.ServeHTTP(w, r)
	if w.Code != 200 || !strings.Contains(w.Body.String(), `"example.org"`) {
		t.Fatalf("pac with ?r=: %d", w.Code)
	}
}

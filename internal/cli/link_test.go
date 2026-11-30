package cli

import (
	"bytes"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

type seenReq struct{ Method, Path, Query, Dir, Profile, Origin, Kind string }

// folderAPI is a fake portholed: profiles office and client-b, a folder list and DELETE.
type folderAPI struct {
	mu      sync.Mutex
	reqs    []seenReq
	folders map[string]bool
	url     string
}

func newFolderAPI(t *testing.T) *folderAPI {
	f := &folderAPI{folders: map[string]bool{}}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		defer f.mu.Unlock()
		f.reqs = append(f.reqs, seenReq{r.Method, r.URL.Path, r.URL.Query().Get("path"), r.Header.Get("X-Porthole-Dir"),
			r.Header.Get("X-Porthole-Profile"), r.Header.Get("Origin"), r.Header.Get("X-Porthole-Client")})
		switch {
		case r.Method == "GET" && r.URL.Path == "/api/profiles":
			fmt.Fprint(w, `[{"name":"office","ports":[1080]},{"name":"client-b","ports":[1081]}]`)
		case r.Method == "GET" && r.URL.Path == "/api/folders":
			fmt.Fprint(w, `[{"path":"/Users/me/code/acme","profile":"office","seen_at":"2026-11-30T11:55:00Z","source":"terminal"},`+
				`{"path":"/x\u001b[31mred\nfake","profile":"office","seen_at":"2026-11-30T11:00:00Z"}]`)
		case r.Method == "DELETE" && r.URL.Path == "/api/folders":
			p := r.URL.Query().Get("path")
			if !f.folders[p] {
				w.WriteHeader(404)
				fmt.Fprint(w, `{"error":"not found"}`)
				return
			}
			delete(f.folders, p)
			fmt.Fprint(w, `{"deleted":"x"}`)
		default:
			w.WriteHeader(404)
		}
	}))
	t.Cleanup(srv.Close)
	f.url = srv.URL
	return f
}

func (f *folderAPI) requests() []seenReq {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]seenReq{}, f.reqs...)
}

func runCmd(t *testing.T, f func(args []string, c Client, o LinkOpts, stdout, stderr io.Writer, fail func() int) int, c Client, cwd string, args ...string) (int, string, string) {
	t.Helper()
	var out, errb bytes.Buffer
	o := LinkOpts{Cwd: func() (string, error) { return cwd, nil }, Now: func() time.Time { return time.Date(2026, 11, 30, 12, 0, 0, 0, time.UTC) }}
	code := f(args, c, o, &out, &errb, func() int { errb.WriteString(usage); return 2 })
	return code, out.String(), errb.String()
}

func readDot(t *testing.T, dir string) string {
	b, err := os.ReadFile(filepath.Join(dir, ".porthole"))
	if err != nil {
		return "<none>"
	}
	return string(b)
}

func TestLink(t *testing.T) {
	api := newFolderAPI(t)
	c := client(t, api.url)
	dir := filepath.Join(t.TempDir(), "My Project")
	os.Mkdir(dir, 0o755)

	// no profile and no .porthole
	if code, _, e := runCmd(t, runLink, c, dir); code != 1 || !strings.Contains(e, "--tunnel") {
		t.Fatalf("no profile: %d %q", code, e)
	}
	// unknown profile: nothing written
	if code, _, e := runCmd(t, runLink, c, dir, "--profile", "nope"); code != 1 || !strings.Contains(e, `unknown tunnel "nope"`) || readDot(t, dir) != "<none>" {
		t.Fatalf("unknown: %d %q %q", code, e, readDot(t, dir))
	}
	// cwd default, writes the file, reports the folder (escaped) with the profile
	code, out, e := runCmd(t, runLink, c, dir, "--tunnel", "office")
	if code != 0 || readDot(t, dir) != "tunnel = office\n" || !strings.Contains(out, "Linked "+dir+" to office") {
		t.Fatalf("link: %d %q %q %q", code, out, e, readDot(t, dir))
	}
	reqs := api.requests()
	last := reqs[len(reqs)-1]
	if last.Path != "/api/profiles" || last.Profile != "office" || last.Dir != strings.ReplaceAll(dir, " ", "%20") || last.Kind != "cli" {
		t.Fatalf("report: %+v", last)
	}
	// the lookup before writing doesn't report anything
	if reqs[len(reqs)-2].Dir != "" {
		t.Fatalf("lookup carried the folder: %+v", reqs[len(reqs)-2])
	}
	// a different profile needs --force
	if code, _, e := runCmd(t, runLink, c, "/", dir, "--tunnel=client-b"); code != 1 || !strings.Contains(e, "linked to office") || readDot(t, dir) != "tunnel = office\n" {
		t.Fatalf("no force: %d %q", code, e)
	}
	if code, _, _ := runCmd(t, runLink, c, "/", dir, "--profile=client-b", "--force"); code != 0 || readDot(t, dir) != "tunnel = client-b\n" {
		t.Fatalf("force: %d %q", code, readDot(t, dir))
	}
	// without --profile an existing link is re-registered as is
	if code, _, _ := runCmd(t, runLink, c, dir); code != 0 || readDot(t, dir) != "tunnel = client-b\n" {
		t.Fatalf("re-register: %d", code)
	}
	// a legacy profile = file is read as is (not rewritten)
	os.WriteFile(filepath.Join(dir, ".porthole"), []byte("profile = client-b\n"), 0o644)
	if code, _, _ := runCmd(t, runLink, c, dir, "--tunnel", "client-b"); code != 0 || readDot(t, dir) != "profile = client-b\n" {
		t.Fatalf("legacy: %d %q", code, readDot(t, dir))
	}
	// unreadable .porthole needs --force
	os.WriteFile(filepath.Join(dir, ".porthole"), []byte("garbage\n"), 0o644)
	if code, _, e := runCmd(t, runLink, c, dir, "--profile", "office"); code != 1 || !strings.Contains(e, "can't be read") {
		t.Fatalf("garbage: %d %q", code, e)
	}
	// a file instead of a folder, bad flags
	file := filepath.Join(t.TempDir(), "f")
	os.WriteFile(file, nil, 0o644)
	if code, _, e := runCmd(t, runLink, c, "/", file, "--profile", "office"); code != 1 || !strings.Contains(e, "not a folder") {
		t.Fatalf("file: %d %q", code, e)
	}
	if code, _, _ := runCmd(t, runLink, c, dir, "--bogus"); code != 2 {
		t.Fatalf("bad flag: %d", code)
	}
}

func TestLinkPortholedDown(t *testing.T) {
	dir := t.TempDir()
	c := client(t, "http://127.0.0.1:1")
	if code, _, e := runCmd(t, runLink, c, dir, "--profile", "office"); code != 1 || !strings.Contains(e, "not running") || readDot(t, dir) != "<none>" {
		t.Fatalf("down: %d %q", code, e)
	}
}

func TestUnlink(t *testing.T) {
	api := newFolderAPI(t)
	c := client(t, api.url)
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, ".porthole"), []byte("profile = office\n"), 0o644)
	api.folders[dir] = true

	code, out, e := runCmd(t, runUnlink, c, dir)
	if code != 0 || readDot(t, dir) != "<none>" || !strings.Contains(out, "Removed") || !strings.Contains(out, "Forgot") {
		t.Fatalf("unlink: %d %q %q", code, out, e)
	}
	last := api.requests()[len(api.requests())-1]
	if last.Method != "DELETE" || last.Query != dir || last.Origin != api.url {
		t.Fatalf("delete request: %+v", last)
	}
	// nothing left
	if code, out, _ := runCmd(t, runUnlink, c, "/", dir); code != 0 || !strings.Contains(out, "nothing to do") {
		t.Fatalf("again: %d %q", code, out)
	}
	// a folder that no longer exists: only the server entry
	gone := filepath.Join(t.TempDir(), "gone")
	api.folders[gone] = true
	if code, out, e := runCmd(t, runUnlink, c, "/", gone); code != 0 || !strings.Contains(out, "Forgot "+gone) {
		t.Fatalf("gone: %d %q %q", code, out, e)
	}
	// a directory named .porthole is left alone
	odd := t.TempDir()
	os.Mkdir(filepath.Join(odd, ".porthole"), 0o755)
	if code, _, e := runCmd(t, runUnlink, c, odd); code != 1 || !strings.Contains(e, "not a regular file") {
		t.Fatalf("odd: %d %q", code, e)
	}
	if code, _, _ := runCmd(t, runUnlink, c, dir, "a", "b"); code != 2 {
		t.Fatalf("usage: %d", code)
	}
}

func TestFolders(t *testing.T) {
	api := newFolderAPI(t)
	code, out, _ := runCmd(t, runFolders, client(t, api.url), "/")
	if code != 0 || !strings.Contains(out, "PATH") || !strings.Contains(out, "/Users/me/code/acme") || !strings.Contains(out, "office") || !strings.Contains(out, "5 min ago") {
		t.Fatalf("folders: %d %q", code, out)
	}
	if strings.ContainsAny(out, "\x1b") || !strings.Contains(out, "/x?[31mred?fake") {
		t.Fatalf("control characters printed: %q", out)
	}
	if code, _, e := runCmd(t, runFolders, client(t, "http://127.0.0.1:1"), "/"); code != 1 || !strings.Contains(e, "not running") {
		t.Fatalf("down: %d %q", code, e)
	}
}

func TestExportReportsFolder(t *testing.T) {
	api := newFolderAPI(t)
	dir := project(t)
	c := client(t, api.url)
	c.Kind = "hook/zsh"
	if _, notice := Export("zsh", filepath.Join(dir), map[string]string{}, c); notice != "porthole: office" {
		t.Fatalf("notice %q", notice)
	}
	r := api.requests()
	if len(r) != 1 || r[0].Dir != dir || r[0].Profile != "office" || r[0].Kind != "hook/zsh" {
		t.Fatalf("hook request: %+v", r)
	}
	// leaving (no .porthole) reports nothing and calls nothing
	Export("zsh", t.TempDir(), map[string]string{"PORTHOLE_ACTIVE": "office"}, c)
	if len(api.requests()) != 1 {
		t.Fatalf("leaving called the API: %+v", api.requests())
	}
}

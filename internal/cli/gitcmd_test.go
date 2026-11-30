package cli

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type fakeGit struct {
	calls [][]string
	set   map[string]string
}

func (f *fakeGit) run(args ...string) (string, int, error) {
	f.calls = append(f.calls, args)
	if f.set == nil {
		f.set = map[string]string{}
	}
	switch args[2] {
	case "--get":
		if v, ok := f.set[args[3]]; ok {
			return v + "\n", 0, nil
		}
		return "", 1, nil
	case "--unset":
		delete(f.set, args[3])
		return "", 0, nil
	}
	f.set[args[2]] = args[3]
	return "", 0, nil
}

func gitRun(t *testing.T, g *fakeGit, cwd string, args ...string) (int, string, string) {
	t.Helper()
	c := Client{BaseURL: fakeAPI(t), CachePath: filepath.Join(t.TempDir(), "p.json")}
	o := GitOpts{Git: g.run, Cwd: func() (string, error) { return cwd, nil }}
	var out, errb bytes.Buffer
	code := runGit(args, c, o, &out, &errb, noFail)
	return code, out.String(), errb.String()
}

func TestGitAddWithProfileFlag(t *testing.T) {
	g := &fakeGit{}
	code, out, errs := gitRun(t, g, t.TempDir(), "add", "github.com", "--profile", "office")
	if code != 0 {
		t.Fatalf("%d %q %q", code, out, errs)
	}
	if g.set["http.https://github.com.proxy"] != "socks5h://127.0.0.1:1080" {
		t.Fatalf("set %v", g.set)
	}
	for _, c := range g.calls {
		if c[0] != "config" || c[1] != "--global" {
			t.Errorf("non-global call %v", c)
		}
	}
}

func TestGitAddProfileFromDotfile(t *testing.T) {
	g := &fakeGit{}
	d := project(t) // profile = office
	sub := filepath.Join(d, "a", "b")
	os.MkdirAll(sub, 0o755)
	if code, _, errs := gitRun(t, g, sub, "add", "git.example.com:8443"); code != 0 {
		t.Fatalf("%d %q", code, errs)
	}
	if g.set["http.https://git.example.com:8443.proxy"] == "" {
		t.Fatalf("set %v", g.set)
	}
}

func TestGitAddNeedsProfile(t *testing.T) {
	g := &fakeGit{}
	code, _, errs := gitRun(t, g, t.TempDir(), "add", "github.com")
	if code != 1 || !strings.Contains(errs, "--tunnel") || len(g.calls) != 0 {
		t.Fatalf("%d %q %v", code, errs, g.calls)
	}
	if code, _, errs := gitRun(t, g, t.TempDir(), "add", "github.com", "--profile", "nope"); code != 1 || !strings.Contains(errs, "unknown tunnel") {
		t.Fatalf("%d %q", code, errs)
	}
}

func TestGitHostValidation(t *testing.T) {
	for _, h := range []string{"a b", "x;rm", "evil.com/path", "$(id)", "h:port", "a\nb", "-x"} {
		g := &fakeGit{}
		code, _, _ := gitRun(t, g, t.TempDir(), "add", h, "--tunnel", "office")
		if code == 0 || len(g.calls) != 0 {
			t.Errorf("%q accepted (code %d, calls %v)", h, code, g.calls)
		}
	}
}

func TestGitRemove(t *testing.T) {
	g := &fakeGit{set: map[string]string{"http.https://github.com.proxy": "socks5h://127.0.0.1:1080"}}
	if code, _, errs := gitRun(t, g, "", "remove", "github.com"); code != 0 {
		t.Fatalf("%d %q", code, errs)
	}
	if len(g.set) != 0 {
		t.Fatalf("still set: %v", g.set)
	}
	code, out, _ := gitRun(t, g, "", "remove", "github.com")
	if code != 0 || !strings.Contains(out, "not set") {
		t.Fatalf("%d %q", code, out)
	}
}

func TestGitRemoveGitErrors(t *testing.T) {
	c := Client{BaseURL: fakeAPI(t)}
	for _, code := range []int{128, 2} {
		var calls int
		o := GitOpts{Git: func(args ...string) (string, int, error) {
			calls++
			return "fatal: bad config\n", code, nil
		}}
		var out, errb bytes.Buffer
		if r := runGit([]string{"remove", "github.com"}, c, o, &out, &errb, noFail); r != 1 || !strings.Contains(errb.String(), "fatal: bad config") || calls != 1 {
			t.Errorf("exit %d: r=%d err=%q calls=%d", code, r, errb.String(), calls)
		}
	}
}

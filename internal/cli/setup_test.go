package cli

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func noFail() int { return 2 }

type setupEnv struct {
	home, bin string
	o         SetupOpts
	c         Client
	hits      *[]string
}

// newSetupEnv: temp HOME, a PATH dir that does (or does not) hold `porthole`,
// and a fake API that records the client header.
func newSetupEnv(t *testing.T, inPath bool) setupEnv {
	t.Helper()
	home, bin := t.TempDir(), t.TempDir()
	if inPath {
		os.WriteFile(filepath.Join(bin, "porthole"), []byte("#!/bin/sh\n"), 0o755)
	}
	exe := filepath.Join(t.TempDir(), "porthole-real")
	os.WriteFile(exe, []byte("x"), 0o755)
	var hits []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits = append(hits, r.Header.Get("X-Porthole-Client"))
		w.Write([]byte(`[]`))
	}))
	t.Cleanup(srv.Close)
	return setupEnv{home: home, bin: bin, hits: &hits,
		c: Client{BaseURL: srv.URL},
		o: SetupOpts{Home: home, Path: bin, Shell: "/bin/zsh", Interactive: true,
			Stdin: strings.NewReader(""), Exe: func() (string, error) { return exe, nil }}}
}

func (e setupEnv) run(args ...string) (int, string, string) {
	var out, errb bytes.Buffer
	code := runSetup(args, e.c, e.o, &out, &errb, noFail)
	return code, out.String(), errb.String()
}

func TestSetupAppendsBlockYes(t *testing.T) {
	e := newSetupEnv(t, true)
	rc := filepath.Join(e.home, ".zshrc")
	os.WriteFile(rc, []byte("export A=1"), 0o600)
	code, out, errs := e.run("--yes")
	if code != 0 {
		t.Fatalf("%d %q %q", code, out, errs)
	}
	b, _ := os.ReadFile(rc)
	want := "export A=1\n\n# porthole: per-project proxy\ncommand -v porthole >/dev/null && eval \"$(porthole hook zsh)\"\n"
	if string(b) != want {
		t.Fatalf("rc = %q", b)
	}
	if fi, _ := os.Stat(rc); fi.Mode().Perm() != 0o600 {
		t.Errorf("mode %v", fi.Mode())
	}
	if !strings.Contains(out, "command -v porthole") {
		t.Errorf("block not printed: %q", out)
	}
	if len(*e.hits) != 1 || (*e.hits)[0] != "cli" {
		t.Errorf("api hits %v", *e.hits)
	}
}

func TestSetupAlreadyAndIdempotent(t *testing.T) {
	e := newSetupEnv(t, true)
	rc := filepath.Join(e.home, ".zshrc")
	orig := "eval \"$(porthole hook zsh)\"\n"
	os.WriteFile(rc, []byte(orig), 0o644)
	code, out, _ := e.run()
	if code != 0 || !strings.Contains(out, "already set up") {
		t.Fatalf("%d %q", code, out)
	}
	if b, _ := os.ReadFile(rc); string(b) != orig {
		t.Fatalf("rc changed: %q", b)
	}
	// run twice after a fresh setup: second is a no-op
	e2 := newSetupEnv(t, true)
	e2.run("--yes")
	_, out, _ = e2.run("--yes")
	if !strings.Contains(out, "already set up") {
		t.Fatalf("second run: %q", out)
	}
	b, _ := os.ReadFile(filepath.Join(e2.home, ".zshrc"))
	if strings.Count(string(b), "porthole hook zsh") != 1 {
		t.Fatalf("duplicated: %q", b)
	}
}

func TestSetupPromptAnswers(t *testing.T) {
	e := newSetupEnv(t, true)
	e.o.Stdin = strings.NewReader("n\n")
	code, out, _ := e.run()
	if code != 0 || !strings.Contains(out, "Append to "+filepath.Join(e.home, ".zshrc")+"? [y/N]") {
		t.Fatalf("%d %q", code, out)
	}
	if _, err := os.Stat(filepath.Join(e.home, ".zshrc")); err == nil {
		t.Fatal("rc created after N")
	}
	e.o.Stdin = strings.NewReader("y\n")
	if code, _, _ := e.run(); code != 0 {
		t.Fatal(code)
	}
	if b, _ := os.ReadFile(filepath.Join(e.home, ".zshrc")); !strings.Contains(string(b), "porthole hook zsh") {
		t.Fatalf("rc %q", b)
	}
}

func TestSetupNonInteractiveRefuses(t *testing.T) {
	e := newSetupEnv(t, true)
	e.o.Interactive = false
	code, _, errs := e.run()
	if code != 1 || !strings.Contains(errs, "--yes") {
		t.Fatalf("%d %q", code, errs)
	}
	if _, err := os.Stat(filepath.Join(e.home, ".zshrc")); err == nil {
		t.Fatal("rc created")
	}
}

func TestSetupShellSelection(t *testing.T) {
	e := newSetupEnv(t, true)
	e.o.Shell = "/usr/bin/fish"
	if code, _, errs := e.run("--yes"); code != 1 || !strings.Contains(errs, "--shell") {
		t.Fatalf("fish: %d %q", code, errs)
	}
	e.o.Shell = ""
	if code, _, _ := e.run("--yes"); code != 1 {
		t.Fatalf("empty: %d", code)
	}
	if code, _, _ := e.run("--shell", "bash", "--yes"); code != 0 {
		t.Fatal(code)
	}
	if b, _ := os.ReadFile(filepath.Join(e.home, ".bashrc")); !strings.Contains(string(b), "porthole hook bash") {
		t.Fatalf("bashrc %q", b)
	}
	if code, _, _ := e.run("--shell", "fish", "--yes"); code != 2 {
		t.Fatalf("explicit fish: %d", code)
	}
}

func TestSetupSymlinkWhenNotInPath(t *testing.T) {
	e := newSetupEnv(t, false)
	code, out, errs := e.run("--yes")
	if code != 0 {
		t.Fatalf("%d %q %q", code, out, errs)
	}
	link := filepath.Join(e.home, ".local", "bin", "porthole")
	tgt, err := os.Readlink(link)
	if err != nil {
		t.Fatal(err)
	}
	exe, _ := e.o.Exe()
	if tgt != exe {
		t.Errorf("link -> %q, want %q", tgt, exe)
	}
	if !strings.Contains(out, "not in your PATH; add it") {
		t.Errorf("no PATH warning: %q", out)
	}
	// no warning when ~/.local/bin is already on PATH
	e2 := newSetupEnv(t, false)
	e2.o.Path = filepath.Join(e2.home, ".local", "bin")
	_, out, _ = e2.run("--yes")
	if strings.Contains(out, "Warning") {
		t.Errorf("unexpected warning: %q", out)
	}
	// declining keeps the rc step going
	e3 := newSetupEnv(t, false)
	e3.o.Stdin = strings.NewReader("n\ny\n")
	if code, _, _ := e3.run(); code != 0 {
		t.Fatal(code)
	}
	if _, err := os.Lstat(filepath.Join(e3.home, ".local", "bin", "porthole")); err == nil {
		t.Error("link created after N")
	}
	if b, _ := os.ReadFile(filepath.Join(e3.home, ".zshrc")); !strings.Contains(string(b), "porthole hook zsh") {
		t.Errorf("rc %q", b)
	}
}

func TestSetupDaemonDownHint(t *testing.T) {
	e := newSetupEnv(t, true)
	e.c = Client{BaseURL: "http://127.0.0.1:1"}
	code, out, _ := e.run("--yes")
	if code != 0 || !strings.Contains(out, "portholed is not running") {
		t.Fatalf("%d %q", code, out)
	}
}

func TestRunUsageMentionsNewCommands(t *testing.T) {
	var out, errb bytes.Buffer
	Run(nil, nil, &out, &errb)
	for _, s := range []string{"porthole setup", "porthole git add", "porthole git remove"} {
		if !strings.Contains(errb.String(), s) {
			t.Errorf("usage lacks %q", s)
		}
	}
}

func TestSetupCommentedHookIsNotSetUp(t *testing.T) {
	for _, line := range []string{"# eval \"$(porthole hook zsh)\"", "  #eval \"$(porthole hook zsh)\"", "echo porthole hook zsh"} {
		e := newSetupEnv(t, true)
		rc := filepath.Join(e.home, ".zshrc")
		os.WriteFile(rc, []byte(line+"\n"), 0o644)
		code, out, _ := e.run("--yes")
		if code != 0 || strings.Contains(out, "already set up") {
			t.Fatalf("%q: %d %q", line, code, out)
		}
		b, _ := os.ReadFile(rc)
		if !strings.Contains(string(b), "command -v porthole") {
			t.Errorf("%q: block not appended: %q", line, b)
		}
	}
	e := newSetupEnv(t, true)
	os.WriteFile(filepath.Join(e.home, ".zshrc"), []byte("[ -x x ] && eval \"$(command porthole hook zsh)\"\n"), 0o644)
	if _, out, _ := e.run("--yes"); !strings.Contains(out, "already set up") {
		t.Errorf("real line not detected: %q", out)
	}
}

func TestSetupNewRCHasNoLeadingBlankLine(t *testing.T) {
	e := newSetupEnv(t, true)
	e.run("--yes")
	b, _ := os.ReadFile(filepath.Join(e.home, ".zshrc"))
	if !strings.HasPrefix(string(b), "# porthole:") {
		t.Fatalf("rc %q", b)
	}
}

func TestSetupSymlinkedRC(t *testing.T) {
	e := newSetupEnv(t, true)
	target := filepath.Join(t.TempDir(), "dotfiles-zshrc")
	os.WriteFile(target, []byte("export A=1\n"), 0o644)
	rc := filepath.Join(e.home, ".zshrc")
	if err := os.Symlink(target, rc); err != nil {
		t.Fatal(err)
	}
	if code, _, errs := e.run("--yes"); code != 0 {
		t.Fatalf("%d %q", code, errs)
	}
	if fi, _ := os.Lstat(rc); fi.Mode()&os.ModeSymlink == 0 {
		t.Fatal("symlink replaced")
	}
	if b, _ := os.ReadFile(target); !strings.Contains(string(b), "porthole hook zsh") {
		t.Fatalf("target %q", b)
	}
}

// zsh reads $ZDOTDIR/.zshrc when ZDOTDIR is set: the hook goes there.
func TestSetupZDOTDIR(t *testing.T) {
	e := newSetupEnv(t, true)
	zd := t.TempDir()
	e.o.ZDotDir = zd
	if code, out, errs := e.run("--yes"); code != 0 {
		t.Fatalf("%d %q %q", code, out, errs)
	}
	if b, _ := os.ReadFile(filepath.Join(zd, ".zshrc")); !strings.Contains(string(b), "porthole hook zsh") {
		t.Fatalf("$ZDOTDIR/.zshrc = %q", b)
	}
	if _, err := os.Stat(filepath.Join(e.home, ".zshrc")); err == nil {
		t.Fatal("wrote ~/.zshrc although ZDOTDIR is set")
	}
}

// macOS terminals start bash as a login shell, which reads ~/.bash_profile,
// not ~/.bashrc — unless .bash_profile sources it.
func TestSetupBashOnMacOS(t *testing.T) {
	e := newSetupEnv(t, true)
	e.o.Shell, e.o.MacOS = "/bin/bash", true
	if code, out, errs := e.run("--yes"); code != 0 {
		t.Fatalf("%d %q %q", code, out, errs)
	}
	if b, _ := os.ReadFile(filepath.Join(e.home, ".bash_profile")); !strings.Contains(string(b), "porthole hook bash") {
		t.Fatalf(".bash_profile = %q", b)
	}

	e = newSetupEnv(t, true)
	e.o.Shell, e.o.MacOS = "/bin/bash", true
	os.WriteFile(filepath.Join(e.home, ".bash_profile"), []byte("[ -f ~/.bashrc ] && . ~/.bashrc\n"), 0o644)
	if code, out, errs := e.run("--yes"); code != 0 {
		t.Fatalf("%d %q %q", code, out, errs)
	}
	if b, _ := os.ReadFile(filepath.Join(e.home, ".bashrc")); !strings.Contains(string(b), "porthole hook bash") {
		t.Fatalf(".bashrc = %q (bash_profile sources it)", b)
	}

	// elsewhere bash keeps ~/.bashrc
	e = newSetupEnv(t, true)
	e.o.Shell = "/bin/bash"
	if code, _, _ := e.run("--yes"); code != 0 {
		t.Fatal(code)
	}
	if b, _ := os.ReadFile(filepath.Join(e.home, ".bashrc")); !strings.Contains(string(b), "porthole hook bash") {
		t.Fatalf(".bashrc = %q", b)
	}
}

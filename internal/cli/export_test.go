package cli

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func fakeAPI(t *testing.T) string {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `[{"name":"office","ports":[1080,1081],"no_proxy":["corp.local"],"status":{"state":"ok","ip":"1.2.3.4"}}]`)
	}))
	t.Cleanup(srv.Close)
	return srv.URL
}

func project(t *testing.T) string {
	t.Helper()
	d := t.TempDir()
	os.WriteFile(filepath.Join(d, ".porthole"), []byte("profile = office\n"), 0o644)
	return d
}

func client(t *testing.T, url string) Client {
	return Client{BaseURL: url, CachePath: filepath.Join(t.TempDir(), "c", "profiles.json")}
}

func TestExport_Activate(t *testing.T) {
	c := client(t, fakeAPI(t))
	script, notice := Export("zsh", project(t), map[string]string{"http_proxy": "http://old:1"}, c)
	if notice != "porthole: office" {
		t.Errorf("notice = %q", notice)
	}
	for _, want := range []string{
		"export http_proxy='http://127.0.0.1:1080'\n",
		"export all_proxy='socks5://127.0.0.1:1080'\n",
		"export NO_PROXY='localhost,127.0.0.1,corp.local'\n",
		"export JAVA_TOOL_OPTIONS='-DsocksProxyHost=127.0.0.1 -DsocksProxyPort=1080'\n",
		"export PORTHOLE_ACTIVE='office'\n",
	} {
		if !strings.Contains(script, want) {
			t.Errorf("script lacks %q:\n%s", want, script)
		}
	}
	saved := savedFrom(t, script)
	if saved["http_proxy"] == nil || *saved["http_proxy"] != "http://old:1" {
		t.Errorf("saved http_proxy = %v", saved["http_proxy"])
	}
	if v, ok := saved["https_proxy"]; !ok || v != nil {
		t.Errorf("saved https_proxy should be null, got %v %v", v, ok)
	}
}

func savedFrom(t *testing.T, script string) map[string]*string {
	t.Helper()
	const p = "export PORTHOLE_SAVED='"
	i := strings.Index(script, p)
	if i < 0 {
		t.Fatalf("no PORTHOLE_SAVED in\n%s", script)
	}
	rest := script[i+len(p):]
	b, err := base64.StdEncoding.DecodeString(rest[:strings.Index(rest, "'")])
	if err != nil {
		t.Fatal(err)
	}
	m := map[string]*string{}
	if err := json.Unmarshal(b, &m); err != nil {
		t.Fatal(err)
	}
	return m
}

func activeEnv(t *testing.T, c Client) map[string]string {
	script, _ := Export("zsh", project(t), map[string]string{"http_proxy": "http://old:1"}, c)
	m := map[string]string{"http_proxy": "http://127.0.0.1:1080", "PORTHOLE_ACTIVE": "office"}
	const p = "export PORTHOLE_SAVED='"
	i := strings.Index(script, p)
	rest := script[i+len(p):]
	m["PORTHOLE_SAVED"] = rest[:strings.Index(rest, "'")]
	return m
}

func TestExport_LeaveRestores(t *testing.T) {
	c := client(t, fakeAPI(t))
	env := activeEnv(t, c)
	script, notice := Export("zsh", t.TempDir(), env, c)
	if notice != "porthole: off" {
		t.Errorf("notice = %q", notice)
	}
	if !strings.Contains(script, "export http_proxy='http://old:1'\n") {
		t.Errorf("no restore:\n%s", script)
	}
	if !strings.Contains(script, "unset https_proxy\n") || !strings.Contains(script, "unset JAVA_TOOL_OPTIONS\n") {
		t.Errorf("no unset:\n%s", script)
	}
	if !strings.Contains(script, "unset PORTHOLE_ACTIVE PORTHOLE_SAVED\n") {
		t.Errorf("no unset PORTHOLE_*:\n%s", script)
	}
}

func TestExport_SameProfileNoop(t *testing.T) {
	c := client(t, fakeAPI(t))
	env := activeEnv(t, c)
	script, notice := Export("zsh", project(t), env, c)
	if script != "" || notice != "" {
		t.Errorf("want empty, got %q %q", script, notice)
	}
}

func TestExport_NoDotfileNoActive(t *testing.T) {
	script, notice := Export("zsh", t.TempDir(), nil, client(t, fakeAPI(t)))
	if script != "" || notice != "" {
		t.Errorf("want empty, got %q %q", script, notice)
	}
}

func TestExport_DaemonDownNoCache(t *testing.T) {
	c := client(t, "http://127.0.0.1:1")
	script, notice := Export("zsh", project(t), map[string]string{"http_proxy": "http://old:1"}, c)
	if script != "" {
		t.Errorf("script = %q", script)
	}
	if !strings.Contains(notice, "unavailable") || !strings.Contains(notice, `"office"`) {
		t.Errorf("notice = %q", notice)
	}
}

func TestExport_UsesCache(t *testing.T) {
	c := client(t, fakeAPI(t))
	if _, err := c.Profiles(); err != nil {
		t.Fatal(err)
	}
	if fi, err := os.Stat(c.CachePath); err != nil || fi.Mode().Perm() != 0o600 {
		t.Fatalf("cache: %v %v", fi, err)
	}
	c.BaseURL = "http://127.0.0.1:1"
	script, notice := Export("zsh", project(t), nil, c)
	if notice != "porthole: office" || !strings.Contains(script, "127.0.0.1:1080") {
		t.Errorf("got %q %q", script, notice)
	}
}

// Moving from a linked project into one whose tunnel can't be resolved must
// not keep the previous project's proxy: that would send this project's
// traffic out through another tunnel's exit. The proxy goes off (originals
// restored) and the next prompt tries again.
func TestExport_UnknownProfileTurnsProxyOff(t *testing.T) {
	c := client(t, fakeAPI(t))
	d := t.TempDir()
	os.WriteFile(filepath.Join(d, ".porthole"), []byte("profile = nope\n"), 0o644)
	env := activeEnv(t, c)
	script, notice := Export("zsh", d, env, c)
	if !strings.Contains(notice, "unavailable") || !strings.Contains(notice, "proxy off") {
		t.Errorf("notice = %q", notice)
	}
	if !strings.Contains(script, "unset PORTHOLE_ACTIVE PORTHOLE_SAVED") || strings.Contains(script, "127.0.0.1:1080") {
		t.Errorf("script = %q", script)
	}
}

func TestExport_SwitchProfileKeepsOriginals(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `[{"name":"office","ports":[1080]},{"name":"other","ports":[1090]}]`)
	}))
	defer srv.Close()
	c := client(t, srv.URL)
	env := activeEnv(t, c)
	d := t.TempDir()
	os.WriteFile(filepath.Join(d, ".porthole"), []byte("profile = other\n"), 0o644)
	script, notice := Export("bash", d, env, c)
	if notice != "porthole: other" || !strings.Contains(script, "127.0.0.1:1090") {
		t.Fatalf("got %q %q", script, notice)
	}
	saved := savedFrom(t, script)
	if saved["http_proxy"] == nil || *saved["http_proxy"] != "http://old:1" {
		t.Errorf("originals lost: %v", saved["http_proxy"])
	}
}

func TestExport_QuotesSingleQuote(t *testing.T) {
	if got := shq("a'b"); got != `'a'\''b'` {
		t.Errorf("shq = %s", got)
	}
}

func TestHook_Zsh(t *testing.T) {
	s, err := Hook("zsh")
	if err != nil || !strings.Contains(s, "add-zsh-hook chpwd") || !strings.Contains(s, "porthole export zsh") {
		t.Errorf("%v\n%s", err, s)
	}
}

func TestHook_Bash(t *testing.T) {
	s, err := Hook("bash")
	if err != nil || !strings.Contains(s, "PROMPT_COMMAND") || !strings.Contains(s, "_PORTHOLE_LAST_PWD") || !strings.Contains(s, "porthole export bash") {
		t.Errorf("%v\n%s", err, s)
	}
	if _, err := Hook("fish"); err == nil {
		t.Error("fish: want error")
	}
}

func TestExport_LostSavedLeave(t *testing.T) {
	c := client(t, fakeAPI(t))
	for _, saved := range []string{"", "!!notbase64", base64.StdEncoding.EncodeToString([]byte("nope"))} {
		env := map[string]string{"PORTHOLE_ACTIVE": "office", "PORTHOLE_SAVED": saved, "http_proxy": "http://127.0.0.1:1080"}
		script, notice := Export("zsh", t.TempDir(), env, c)
		if !strings.Contains(script, "unset http_proxy\n") || !strings.Contains(script, "unset JAVA_TOOL_OPTIONS\n") ||
			!strings.Contains(script, "unset PORTHOLE_ACTIVE PORTHOLE_SAVED\n") {
			t.Errorf("saved=%q script:\n%s", saved, script)
		}
		if !strings.Contains(notice, "porthole: off") || !strings.Contains(notice, "lost") {
			t.Errorf("notice = %q", notice)
		}
	}
}

func TestHook_BashPromptCommandTrailingSemicolon(t *testing.T) {
	bash, err := exec.LookPath("bash")
	if err != nil {
		t.Skip("no bash")
	}
	hook, _ := Hook("bash")
	for _, pc := range []string{"history -a;", "history -a;\n", "true"} {
		cmd := exec.Command(bash, "--norc", "--noprofile", "-c",
			"PROMPT_COMMAND="+shq(pc)+"\n"+hook+"\neval \"$PROMPT_COMMAND\"\necho rc=$?")
		cmd.Env = []string{"PATH=" + t.TempDir(), "HOME=" + t.TempDir()}
		out, _ := cmd.CombinedOutput()
		if strings.Contains(string(out), "syntax error") || !strings.Contains(string(out), "rc=") {
			t.Errorf("PROMPT_COMMAND=%q:\n%s", pc, out)
		}
	}
}

func TestClientSendsKind(t *testing.T) {
	var got string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = r.Header.Get("X-Porthole-Client")
		fmt.Fprint(w, `[{"name":"office","ports":[1080]}]`)
	}))
	defer srv.Close()
	env := map[string]string{"PORTHOLE_URL": srv.URL, "XDG_CACHE_HOME": t.TempDir()}
	var out, errb bytes.Buffer
	if Run([]string{"status"}, env, &out, &errb) != 0 || got != "cli" {
		t.Fatalf("status header %q", got)
	}
	// export from a project dir asks the API; the header must say hook/<shell>.
	d := project(t)
	old, _ := os.Getwd()
	os.Chdir(d)
	defer os.Chdir(old)
	got = ""
	Run([]string{"export", "bash"}, env, &out, &errb)
	if got != "hook/bash" {
		t.Fatalf("export header %q", got)
	}
}

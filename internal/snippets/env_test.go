package snippets

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

func TestEnv(t *testing.T) {
	got := Env(1080, []string{"corp.local"})
	wantKeys := []string{"http_proxy", "https_proxy", "HTTP_PROXY", "HTTPS_PROXY",
		"all_proxy", "ALL_PROXY", "no_proxy", "NO_PROXY", "JAVA_TOOL_OPTIONS"}
	if len(got) != len(wantKeys) {
		t.Fatalf("got %d pairs, want %d", len(got), len(wantKeys))
	}
	for i, kv := range got {
		if kv.Key != wantKeys[i] {
			t.Errorf("pair %d key = %q, want %q", i, kv.Key, wantKeys[i])
		}
	}
	m := map[string]string{}
	for _, kv := range got {
		m[kv.Key] = kv.Value
	}
	want := map[string]string{
		"http_proxy":        "http://127.0.0.1:1080",
		"https_proxy":       "http://127.0.0.1:1080",
		"HTTP_PROXY":        "http://127.0.0.1:1080",
		"HTTPS_PROXY":       "http://127.0.0.1:1080",
		"all_proxy":         "socks5://127.0.0.1:1080",
		"ALL_PROXY":         "socks5://127.0.0.1:1080",
		"no_proxy":          "localhost,127.0.0.1,corp.local",
		"NO_PROXY":          "localhost,127.0.0.1,corp.local",
		"JAVA_TOOL_OPTIONS": "-DsocksProxyHost=127.0.0.1 -DsocksProxyPort=1080",
	}
	if !reflect.DeepEqual(m, want) {
		t.Errorf("env = %v\nwant %v", m, want)
	}
}

func TestEnvNoProxyWithoutExtra(t *testing.T) {
	got := Env(1081, nil)
	for _, kv := range got {
		if kv.Key == "no_proxy" && kv.Value != "localhost,127.0.0.1" {
			t.Errorf("no_proxy = %q", kv.Value)
		}
	}
}

func TestShell(t *testing.T) {
	env := []KV{{"http_proxy", "http://127.0.0.1:1080"}, {"X", `a"b$c\d` + "`e`"}}
	want := "export http_proxy=\"http://127.0.0.1:1080\"\n" +
		"export X=\"a\\\"b\\$c\\\\d\\`e\\`\"\n"
	if got := Shell(env); got != want {
		t.Errorf("Shell =\n%s\nwant\n%s", got, want)
	}
}

func TestClaudeJSON(t *testing.T) {
	env := []KV{{"http_proxy", "http://127.0.0.1:1080"}, {"X", `q"<&>`}}
	got := ClaudeJSON(env)
	want := "{\n  \"env\": {\n    \"http_proxy\": \"http://127.0.0.1:1080\",\n    \"X\": \"q\\\"<&>\"\n  }\n}"
	if got != want {
		t.Errorf("ClaudeJSON =\n%s\nwant\n%s", got, want)
	}
	var parsed struct {
		Env map[string]string `json:"env"`
	}
	if err := json.Unmarshal([]byte(got), &parsed); err != nil {
		t.Fatalf("invalid json: %v", err)
	}
	if parsed.Env["X"] != `q"<&>` {
		t.Errorf("roundtrip X = %q", parsed.Env["X"])
	}
}

func TestClaudeJSONKeepsEnvOrder(t *testing.T) {
	got := ClaudeJSON(Env(1080, nil))
	last := -1
	for _, kv := range Env(1080, nil) {
		i := strings.Index(got, "\""+kv.Key+"\":")
		if i <= last {
			t.Fatalf("key %s out of order in %s", kv.Key, got)
		}
		last = i
	}
}

func TestJVMAndGitConfig(t *testing.T) {
	if got, want := JVM(1080), "-DsocksProxyHost=127.0.0.1 -DsocksProxyPort=1080"; got != want {
		t.Errorf("JVM = %q", got)
	}
	want := "git config --global http.https://example.com.proxy socks5h://127.0.0.1:1080"
	if got := GitConfig(1080); got != want {
		t.Errorf("GitConfig = %q", got)
	}
}

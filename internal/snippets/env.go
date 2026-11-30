// Package snippets builds the copy-paste artifacts of a profile: shell and
// Claude Code env, JVM and git proxy settings, and commands that open a
// separate browser instance through the profile's SOCKS port.
package snippets

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
)

// KV is one environment variable.
type KV struct{ Key, Value string }

// Env returns the proxy environment of a profile listening on port. The order
// of keys is fixed and every consumer (shell, Claude Code JSON) relies on it.
func Env(port int, noProxy []string) []KV {
	p := strconv.Itoa(port)
	httpURL := "http://127.0.0.1:" + p
	socksURL := "socks5://127.0.0.1:" + p
	no := strings.Join(append([]string{"localhost", "127.0.0.1"}, noProxy...), ",")
	return []KV{
		{"http_proxy", httpURL},
		{"https_proxy", httpURL},
		{"HTTP_PROXY", httpURL},
		{"HTTPS_PROXY", httpURL},
		{"all_proxy", socksURL},
		{"ALL_PROXY", socksURL},
		{"no_proxy", no},
		{"NO_PROXY", no},
		{"JAVA_TOOL_OPTIONS", JVM(port)},
	}
}

// Shell renders env as `export KEY="VALUE"` lines. Values are escaped for
// double quotes: backslash, double quote, dollar sign and backtick.
func Shell(env []KV) string {
	var b strings.Builder
	for _, kv := range env {
		fmt.Fprintf(&b, "export %s=\"%s\"\n", kv.Key, shellEscape(kv.Value))
	}
	return b.String()
}

var shellEscaper = strings.NewReplacer(`\`, `\\`, `"`, `\"`, `$`, `\$`, "`", "\\`")

func shellEscape(s string) string { return shellEscaper.Replace(s) }

// ClaudeJSON renders env as a Claude Code settings fragment {"env":{...}},
// indented with two spaces. Keys keep the order of env (not sorted).
func ClaudeJSON(env []KV) string {
	if len(env) == 0 {
		return "{\n  \"env\": {}\n}"
	}
	var b strings.Builder
	b.WriteString("{\n  \"env\": {\n")
	for i, kv := range env {
		k, _ := jsonString(kv.Key)
		v, _ := jsonString(kv.Value)
		fmt.Fprintf(&b, "    %s: %s", k, v)
		if i < len(env)-1 {
			b.WriteString(",")
		}
		b.WriteString("\n")
	}
	b.WriteString("  }\n}")
	return b.String()
}

// jsonString encodes s as a JSON string without HTML escaping.
func jsonString(s string) (string, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(s); err != nil {
		return "", err
	}
	return strings.TrimSuffix(buf.String(), "\n"), nil
}

// JVM returns the JVM socks proxy flags for port.
func JVM(port int) string {
	return fmt.Sprintf("-DsocksProxyHost=127.0.0.1 -DsocksProxyPort=%d", port)
}

// GitConfig returns the command that routes https git traffic through port.
func GitConfig(port int) string {
	return fmt.Sprintf("git config --global http.https://example.com.proxy socks5h://127.0.0.1:%d", port)
}

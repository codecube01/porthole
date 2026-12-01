package cli

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/codecube01/porthole/internal/snippets"
)

// envKeys are the variables a profile sets, in snippets.Env order.
func envKeys() []string {
	kvs := snippets.Env(0, nil)
	keys := make([]string, len(kvs))
	for i, kv := range kvs {
		keys[i] = kv.Key
	}
	return keys
}

// shq quotes s in single quotes, escaping embedded single quotes.
func shq(s string) string { return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'" }

func decodeSaved(s string) (map[string]*string, bool) {
	b, err := base64.StdEncoding.DecodeString(s)
	if err != nil {
		return nil, false
	}
	m := map[string]*string{}
	if json.Unmarshal(b, &m) != nil || m == nil {
		return nil, false
	}
	return m, true
}

// Export computes the shell script (for eval) and the user notice (for stderr)
// that bring the shell in cwd to the state the nearest .porthole asks for. It is
// pure with respect to the process environment: env is the shell's env.
// shell is "zsh" or "bash"; the syntax is identical for both.
func Export(shell string, cwd string, env map[string]string, c Client) (script string, notice string) {
	dotfile, want, ok, err := FindDotfile(cwd)
	if err != nil {
		return "", "porthole: " + err.Error()
	}
	active := env["PORTHOLE_ACTIVE"]
	if (ok && want == active) || (!ok && active == "") {
		return "", ""
	}

	var info ProfileInfo
	unavailable := ""
	if ok {
		// tell portholed which folder switched the shell, for the web page's folder list
		c.Dir, c.DirProfile = filepath.Dir(dotfile), want
		profiles, perr := c.Profiles()
		var found bool
		if perr == nil {
			info, found = profiles[want]
		}
		if !found {
			unavailable = fmt.Sprintf("porthole: tunnel %q unavailable (is portholed running?)", want)
			if active == "" {
				return "", unavailable
			}
			// Keeping the previous tunnel would send this folder's traffic out
			// through another tunnel's exit: turn the proxy off instead; the
			// next prompt tries again.
			ok = false
		}
	}

	keys := envKeys()
	var b strings.Builder
	saved := map[string]*string{}
	lost := ""
	if active != "" {
		prev, valid := decodeSaved(env["PORTHOLE_SAVED"])
		if !valid {
			// Originals are unknown: safest is to unset every managed var.
			prev = map[string]*string{}
			for _, k := range keys {
				prev[k] = nil
			}
			lost = " (saved env was lost, proxy vars unset)"
		}
		for _, k := range keys {
			v, has := prev[k]
			switch {
			case has && v != nil:
				fmt.Fprintf(&b, "export %s=%s\n", k, shq(*v))
			case has:
				fmt.Fprintf(&b, "unset %s\n", k)
			}
		}
		if !ok {
			b.WriteString("unset PORTHOLE_ACTIVE PORTHOLE_SAVED\n")
			if unavailable != "" {
				return b.String(), unavailable + "; proxy off" + lost
			}
			return b.String(), "porthole: off" + lost
		}
		saved = prev // originals stay the originals when switching profiles
	} else {
		for _, k := range keys {
			if v, has := env[k]; has {
				v := v
				saved[k] = &v
			} else {
				saved[k] = nil
			}
		}
	}

	raw, _ := json.Marshal(saved)
	for _, kv := range snippets.Env(info.Port, info.NoProxy) {
		fmt.Fprintf(&b, "export %s=%s\n", kv.Key, shq(kv.Value))
	}
	fmt.Fprintf(&b, "export PORTHOLE_ACTIVE=%s\n", shq(want))
	fmt.Fprintf(&b, "export PORTHOLE_SAVED=%s\n", shq(base64.StdEncoding.EncodeToString(raw)))
	return b.String(), "porthole: " + want + lost
}

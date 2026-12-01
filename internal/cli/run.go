package cli

import (
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/codecube01/porthole/internal/snippets"
	"github.com/codecube01/porthole/internal/version"
)

// ipURL is asked through the profile port; a variable so tests can stub it.
var ipURL = "https://api.ipify.org"

const usage = `usage:
  porthole hook zsh|bash
  porthole export zsh|bash
  porthole env <tunnel> [--format shell|json]
  porthole status
  porthole ip <tunnel>
  porthole setup [--shell zsh|bash] [--yes]
  porthole git add <host> [--tunnel <name>]
  porthole git remove <host>
  porthole link [dir] [--tunnel <name>] [--force]
  porthole unlink [dir]
  porthole folders
  porthole version
`

// EnvMap returns the process environment as a map.
func EnvMap() map[string]string {
	m := map[string]string{}
	for _, kv := range os.Environ() {
		if k, v, ok := strings.Cut(kv, "="); ok {
			m[k] = v
		}
	}
	return m
}

// Run executes the CLI and returns the exit code.
func Run(args []string, env map[string]string, stdout, stderr io.Writer) int {
	if env == nil {
		env = map[string]string{}
	}
	fail := func() int { fmt.Fprint(stderr, usage); return 2 }
	if len(args) == 0 {
		return fail()
	}
	c := NewClient(env)
	switch args[0] {
	case "version", "--version":
		fmt.Fprintf(stdout, "porthole %s\n", version.String())
	case "hook":
		if len(args) != 2 {
			return fail()
		}
		s, err := Hook(args[1])
		if err != nil {
			fmt.Fprintf(stderr, "porthole: %v\n%s", err, usage)
			return 2
		}
		fmt.Fprint(stdout, s)
	case "export":
		if len(args) != 2 || (args[1] != "zsh" && args[1] != "bash") {
			return fail()
		}
		cwd, err := os.Getwd()
		if err != nil {
			fmt.Fprintf(stderr, "porthole: %v\n", err)
			return 1
		}
		c.Kind = "hook/" + args[1]
		script, notice := Export(args[1], cwd, env, c)
		fmt.Fprint(stdout, script)
		if notice != "" {
			fmt.Fprintln(stderr, notice)
		}
	case "env":
		return runEnv(args[1:], c, stdout, stderr, fail)
	case "status":
		if len(args) != 1 {
			return fail()
		}
		list, err := c.List()
		if err != nil {
			fmt.Fprintln(stderr, apiErrText(err, c.BaseURL))
			return 1
		}
		tw := tabwriter.NewWriter(stdout, 0, 4, 2, ' ', 0)
		fmt.Fprintln(tw, "NAME\tPORTS\tSTATE\tIP")
		for _, p := range list {
			ports := make([]string, len(p.Ports))
			for i, n := range p.Ports {
				ports[i] = fmt.Sprint(n)
			}
			fmt.Fprintf(tw, "%s\t%s\t%s\t%s\n", p.Name, strings.Join(ports, ","), p.Status.State, p.Status.IP)
		}
		tw.Flush()
	case "ip":
		if len(args) != 2 {
			return fail()
		}
		return runIP(args[1], c, stdout, stderr)
	case "setup":
		return runSetup(args[1:], c, defaultSetupOpts(env), stdout, stderr, fail)
	case "git":
		return runGit(args[1:], c, defaultGitOpts(), stdout, stderr, fail)
	case "link":
		return runLink(args[1:], c, defaultLinkOpts(), stdout, stderr, fail)
	case "unlink":
		return runUnlink(args[1:], c, defaultLinkOpts(), stdout, stderr, fail)
	case "folders":
		return runFolders(args[1:], c, defaultLinkOpts(), stdout, stderr, fail)
	default:
		return fail()
	}
	return 0
}

func runEnv(args []string, c Client, stdout, stderr io.Writer, fail func() int) int {
	var profile, format string = "", "shell"
	for i := 0; i < len(args); i++ {
		switch {
		case args[i] == "--format" && i+1 < len(args):
			format = args[i+1]
			i++
		case strings.HasPrefix(args[i], "--format="):
			format = strings.TrimPrefix(args[i], "--format=")
		case profile == "" && !strings.HasPrefix(args[i], "-"):
			profile = args[i]
		default:
			return fail()
		}
	}
	if profile == "" || (format != "shell" && format != "json") {
		return fail()
	}
	info, err := lookup(c, profile)
	if err != nil {
		fmt.Fprintf(stderr, "porthole: %v\n", err)
		return 1
	}
	kvs := snippets.Env(info.Port, info.NoProxy)
	if format == "json" {
		fmt.Fprintln(stdout, snippets.ClaudeJSON(kvs))
		return 0
	}
	for _, kv := range kvs {
		fmt.Fprintf(stdout, "export %s=%s\n", kv.Key, shq(kv.Value))
	}
	return 0
}

func apiErrText(err error, base string) string {
	var ce ConnError
	if errors.As(err, &ce) {
		return "portholed is not running at " + c0(base)
	}
	return "portholed error: " + err.Error()
}

func c0(base string) string {
	if base == "" {
		return "http://127.0.0.1:2080"
	}
	return base
}

func lookup(c Client, profile string) (ProfileInfo, error) {
	m, err := c.Profiles()
	if err != nil {
		return ProfileInfo{}, errors.New(apiErrText(err, c.BaseURL))
	}
	info, ok := m[profile]
	if !ok {
		return ProfileInfo{}, fmt.Errorf("unknown tunnel %q", profile)
	}
	return info, nil
}

func runIP(profile string, c Client, stdout, stderr io.Writer) int {
	info, err := lookup(c, profile)
	if err != nil {
		fmt.Fprintf(stderr, "porthole: %v\n", err)
		return 1
	}
	proxy, _ := url.Parse(fmt.Sprintf("http://127.0.0.1:%d", info.Port))
	hc := &http.Client{Timeout: 10 * time.Second, Transport: &http.Transport{Proxy: http.ProxyURL(proxy)}}
	resp, err := hc.Get(ipURL)
	if err != nil {
		fmt.Fprintf(stderr, "porthole: %v\n", err)
		return 1
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		fmt.Fprintf(stderr, "porthole: %s answered %s\n", ipURL, resp.Status)
		return 1
	}
	b, _ := io.ReadAll(io.LimitReader(resp.Body, 256))
	ip := strings.TrimSpace(string(b))
	if net.ParseIP(ip) == nil {
		fmt.Fprintf(stderr, "porthole: %s returned a non-IP body\n", ipURL)
		return 1
	}
	fmt.Fprintln(stdout, ip)
	return 0
}

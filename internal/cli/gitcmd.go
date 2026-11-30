package cli

import (
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"regexp"
	"strings"
)

var hostRe = regexp.MustCompile(`^[A-Za-z0-9.-]+(:[0-9]+)?$`)

// GitRunner runs `git <args>` and returns its stdout and exit code. err is
// set only when git could not be run at all.
type GitRunner func(args ...string) (out string, code int, err error)

// GitOpts holds what `porthole git` takes from the outside world.
type GitOpts struct {
	Git GitRunner
	Cwd func() (string, error)
}

func defaultGitOpts() GitOpts { return GitOpts{Git: execGit, Cwd: os.Getwd} }

func execGit(args ...string) (string, int, error) {
	out, err := exec.Command("git", args...).Output()
	var ee *exec.ExitError
	if errors.As(err, &ee) {
		return string(out) + string(ee.Stderr), ee.ExitCode(), nil
	}
	return string(out), 0, err
}

func gitKey(host string) string { return "http.https://" + host + ".proxy" }

func runGit(args []string, c Client, o GitOpts, stdout, stderr io.Writer, fail func() int) int {
	if len(args) < 2 || (args[0] != "add" && args[0] != "remove") {
		return fail()
	}
	sub, host, profile := args[0], "", ""
	for i := 1; i < len(args); i++ {
		switch {
		case sub == "add" && (args[i] == "--tunnel" || args[i] == "--profile") && i+1 < len(args): // --profile: old name, kept
			profile = args[i+1]
			i++
		case sub == "add" && strings.HasPrefix(args[i], "--tunnel="):
			profile = strings.TrimPrefix(args[i], "--tunnel=")
		case sub == "add" && strings.HasPrefix(args[i], "--profile="):
			profile = strings.TrimPrefix(args[i], "--profile=")
		case host == "" && !strings.HasPrefix(args[i], "-"):
			host = args[i]
		default:
			return fail()
		}
	}
	if host == "" {
		return fail()
	}
	if !hostRe.MatchString(host) {
		fmt.Fprintf(stderr, "porthole: invalid host %q (letters, digits, dots, dashes, optional :port)\n", host)
		return 2
	}
	key := gitKey(host)

	if sub == "remove" {
		out, code, err := o.Git("config", "--global", "--get", key)
		if err != nil {
			fmt.Fprintf(stderr, "porthole: git: %v\n", err)
			return 1
		}
		switch code {
		case 0:
		case 1: // git: the key is not set
			fmt.Fprintf(stdout, "%s is not set; nothing to remove\n", key)
			return 0
		default:
			fmt.Fprintf(stderr, "porthole: git config --get failed (exit %d): %s\n", code, strings.TrimSpace(out))
			return 1
		}
		if _, code, err := o.Git("config", "--global", "--unset", key); err != nil || code != 0 {
			fmt.Fprintf(stderr, "porthole: git config --unset failed (%v, exit %d)\n", err, code)
			return 1
		}
		fmt.Fprintf(stdout, "Removed %s\n", key)
		return 0
	}

	if profile == "" {
		cwd, err := o.Cwd()
		if err == nil {
			_, p, ok, ferr := FindDotfile(cwd)
			if ferr == nil && ok {
				profile = p
			}
		}
		if profile == "" {
			fmt.Fprintln(stderr, "porthole: no .porthole found here; pass --tunnel <name>")
			return 1
		}
	}
	info, err := lookup(c, profile)
	if err != nil {
		fmt.Fprintf(stderr, "porthole: %v\n", err)
		return 1
	}
	val := fmt.Sprintf("socks5h://127.0.0.1:%d", info.Port)
	if _, code, err := o.Git("config", "--global", key, val); err != nil || code != 0 {
		fmt.Fprintf(stderr, "porthole: git config failed (%v, exit %d)\n", err, code)
		return 1
	}
	fmt.Fprintf(stdout, "Set %s = %s (tunnel %s)\n", key, val, profile)
	return 0
}

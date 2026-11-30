// Package cli implements the host `porthole` command: a per-directory shell
// hook that exports a tunnel's proxy env, plus env/status/ip subcommands.
// (Tunnels are called profiles in the API and the code.)
package cli

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// maxDotfile caps how much of .porthole is read.
const maxDotfile = 4096

var slugRe = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,30}$`)

// FindDotfile looks for `.porthole` in dir and its parents up to "/". The file
// holds `tunnel = <slug>` (or the older `profile = <slug>`; the slug may be
// TOML-quoted with " or '); `#`
// starts a comment. ok is false when no file exists.
func FindDotfile(dir string) (path, profile string, ok bool, err error) {
	dir, err = filepath.Abs(dir)
	if err != nil {
		return "", "", false, err
	}
	for {
		p := filepath.Join(dir, ".porthole")
		if fi, e := os.Stat(p); e == nil && !fi.IsDir() {
			// Stat follows symlinks; opening a FIFO or a device (.porthole ->
			// /dev/tty) would block the shell on every cd.
			if !fi.Mode().IsRegular() {
				return p, "", false, fmt.Errorf("%s: not a regular file", p)
			}
			prof, e := parseDotfile(p)
			if e != nil {
				return p, "", false, e
			}
			return p, prof, true, nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", "", false, nil
		}
		dir = parent
	}
}

func parseDotfile(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	sc := bufio.NewScanner(io.LimitReader(f, maxDotfile))
	first := true
	for sc.Scan() {
		line := sc.Text()
		if first {
			line = strings.TrimPrefix(line, "\uFEFF") // editors on some systems add a UTF-8 BOM
			first = false
		}
		if i := strings.Index(line, "#"); i >= 0 {
			line = line[:i]
		}
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		k, v, found := strings.Cut(line, "=")
		if key := strings.TrimSpace(k); !found || (key != "tunnel" && key != "profile") {
			return "", fmt.Errorf("%s: expected `tunnel = <name>`, got %q", path, line)
		}
		v = unquote(strings.TrimSpace(v))
		if !slugRe.MatchString(v) {
			return "", fmt.Errorf("%s: bad tunnel name %q", path, v)
		}
		return v, nil
	}
	if err := sc.Err(); err != nil {
		return "", err
	}
	return "", fmt.Errorf("%s: no `tunnel = <name>` line", path)
}

// unquote strips one pair of matching TOML quotes: "office" or 'office'.
func unquote(v string) string {
	if len(v) >= 2 && (v[0] == '"' || v[0] == '\'') && v[len(v)-1] == v[0] {
		return v[1 : len(v)-1]
	}
	return v
}

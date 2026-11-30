package cli

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"text/tabwriter"
	"time"
	"unicode"
)

// linkTimeout is longer than the hook's: these commands are run by hand.
const linkTimeout = 3 * time.Second

// LinkOpts holds what link/unlink take from the outside world.
type LinkOpts struct {
	Cwd func() (string, error)
	Now func() time.Time
}

func defaultLinkOpts() LinkOpts { return LinkOpts{Cwd: os.Getwd, Now: time.Now} }

// targetDir resolves the optional [dir] argument to an absolute directory.
func targetDir(arg string, o LinkOpts) (string, error) {
	if arg == "" {
		d, err := o.Cwd()
		if err != nil {
			return "", err
		}
		arg = d
	}
	d, err := filepath.Abs(arg)
	if err != nil {
		return "", err
	}
	fi, err := os.Stat(d)
	if err != nil {
		return "", err
	}
	if !fi.IsDir() {
		return "", fmt.Errorf("%s is not a folder", d)
	}
	return d, nil
}

// ownDotfile reads <dir>/.porthole (this folder only, no parents).
// exists is false when there is no such file; profile is "" when it can't be read.
func ownDotfile(dir string) (path, profile string, exists bool, err error) {
	path = filepath.Join(dir, ".porthole")
	fi, err := os.Lstat(path)
	if errors.Is(err, fs.ErrNotExist) {
		return path, "", false, nil
	}
	if err != nil {
		return path, "", false, err
	}
	if !fi.Mode().IsRegular() {
		return path, "", true, fmt.Errorf("%s is not a regular file", path)
	}
	p, perr := parseDotfile(path)
	if perr != nil {
		return path, "", true, nil
	}
	return path, p, true, nil
}

// porthole link [dir] [--tunnel <name>] [--force]
func runLink(args []string, c Client, o LinkOpts, stdout, stderr io.Writer, fail func() int) int {
	var dirArg, profile string
	force := false
	for i := 0; i < len(args); i++ {
		switch {
		case (args[i] == "--tunnel" || args[i] == "--profile") && i+1 < len(args): // --profile: old name, kept
			profile = args[i+1]
			i++
		case strings.HasPrefix(args[i], "--tunnel="):
			profile = strings.TrimPrefix(args[i], "--tunnel=")
		case strings.HasPrefix(args[i], "--profile="):
			profile = strings.TrimPrefix(args[i], "--profile=")
		case args[i] == "--force":
			force = true
		case dirArg == "" && !strings.HasPrefix(args[i], "-"):
			dirArg = args[i]
		default:
			return fail()
		}
	}
	c.Timeout = linkTimeout
	dir, err := targetDir(dirArg, o)
	if err != nil {
		fmt.Fprintf(stderr, "porthole: %v\n", err)
		return 1
	}
	path, current, exists, err := ownDotfile(dir)
	if err != nil {
		fmt.Fprintf(stderr, "porthole: %v\n", err)
		return 1
	}
	if profile == "" {
		if current == "" {
			fmt.Fprintln(stderr, "porthole: pass --tunnel <name>")
			return 1
		}
		profile = current // re-register an existing link
	}
	if !slugRe.MatchString(profile) {
		fmt.Fprintf(stderr, "porthole: bad tunnel name %q\n", profile)
		return 1
	}
	if exists && current != profile && !force {
		if current == "" {
			fmt.Fprintf(stderr, "porthole: %s exists but can't be read; pass --force to replace it\n", path)
		} else {
			fmt.Fprintf(stderr, "porthole: %s is linked to %s; pass --force to switch it to %s\n", dir, current, profile)
		}
		return 1
	}
	if _, err := lookup(c, profile); err != nil {
		fmt.Fprintf(stderr, "porthole: %v\n", err)
		return 1
	}
	if current != profile {
		if err := os.WriteFile(path, []byte("tunnel = "+profile+"\n"), 0o644); err != nil {
			fmt.Fprintf(stderr, "porthole: %v\n", err)
			return 1
		}
	}
	fmt.Fprintf(stdout, "Linked %s to %s\n", dir, profile)

	// Report the folder so the web page lists it right away.
	c.Dir, c.DirProfile = dir, profile
	if _, err := c.List(); err != nil {
		fmt.Fprintf(stderr, "porthole: couldn't tell portholed (%v); the folder shows up on the web page after the next cd into it\n", err)
	}
	fmt.Fprintln(stdout, "Leave the folder and come back (cd) to switch this shell.")
	return 0
}

// porthole unlink [dir]
func runUnlink(args []string, c Client, o LinkOpts, stdout, stderr io.Writer, fail func() int) int {
	if len(args) > 1 || (len(args) == 1 && strings.HasPrefix(args[0], "-")) {
		return fail()
	}
	arg := ""
	if len(args) == 1 {
		arg = args[0]
	}
	c.Timeout = linkTimeout
	dir, err := targetDir(arg, o)
	if err != nil && arg != "" && errors.Is(err, fs.ErrNotExist) {
		// the folder is gone: only the server entry can be forgotten
		dir, err = filepath.Abs(arg)
	}
	if err != nil {
		fmt.Fprintf(stderr, "porthole: %v\n", err)
		return 1
	}
	path, _, exists, err := ownDotfile(dir)
	if err != nil && !exists {
		fmt.Fprintf(stderr, "porthole: %v\n", err)
		return 1
	}
	removed := false
	if exists {
		if err != nil { // not a regular file: leave it alone
			fmt.Fprintf(stderr, "porthole: %v; remove it by hand\n", err)
			return 1
		}
		if err := os.Remove(path); err != nil {
			fmt.Fprintf(stderr, "porthole: %v\n", err)
			return 1
		}
		removed = true
		fmt.Fprintf(stdout, "Removed %s\n", path)
	}
	found, ferr := c.ForgetFolder(dir)
	switch {
	case ferr != nil:
		fmt.Fprintf(stderr, "porthole: couldn't tell portholed to forget %s: %v\n", dir, ferr)
		if !removed {
			return 1
		}
	case found:
		fmt.Fprintf(stdout, "Forgot %s on the web page\n", dir)
	case !removed:
		fmt.Fprintf(stdout, "%s is not linked; nothing to do\n", dir)
	}
	return 0
}

// porthole folders
func runFolders(args []string, c Client, o LinkOpts, stdout, stderr io.Writer, fail func() int) int {
	if len(args) != 0 {
		return fail()
	}
	c.Timeout = linkTimeout
	list, err := c.Folders()
	if err != nil {
		fmt.Fprintln(stderr, apiErrText(err, c.BaseURL))
		return 1
	}
	if len(list) == 0 {
		fmt.Fprintln(stdout, "No folders yet. Link one with: porthole link [dir] --tunnel <name>")
		return 0
	}
	tw := tabwriter.NewWriter(stdout, 0, 4, 2, ' ', 0)
	fmt.Fprintln(tw, "PATH\tTUNNEL\tLAST SEEN")
	for _, f := range list {
		fmt.Fprintf(tw, "%s\t%s\t%s\n", printable(f.Path), printable(f.Profile), ago(o.Now().Sub(f.SeenAt)))
	}
	tw.Flush()
	return 0
}

// printable replaces control characters (escape sequences, line breaks) so
// a server answer can't drive the terminal.
func printable(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return '?'
		}
		return r
	}, s)
}

// ago renders a duration as "just now", "5 min ago", "3 h ago", "2 days ago".
func ago(d time.Duration) string {
	switch {
	case d < time.Minute:
		return "just now"
	case d < time.Hour:
		return fmt.Sprintf("%d min ago", int(d/time.Minute))
	case d < 24*time.Hour:
		return fmt.Sprintf("%d h ago", int(d/time.Hour))
	case d < 48*time.Hour:
		return "1 day ago"
	default:
		return fmt.Sprintf("%d days ago", int(d/(24*time.Hour)))
	}
}

package cli

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
)

// SetupOpts is everything `porthole setup` reads from the outside world, so
// tests can run it against temp dirs.
type SetupOpts struct {
	Home, Path, Shell string // $HOME, $PATH, $SHELL
	ZDotDir           string // $ZDOTDIR: zsh reads its .zshrc from there
	MacOS             bool   // terminals start bash as a login shell (~/.bash_profile)
	Stdin             io.Reader
	Interactive       bool // stdin is a terminal
	Exe               func() (string, error)
}

func defaultSetupOpts(env map[string]string) SetupOpts {
	fi, err := os.Stdin.Stat()
	tty := err == nil && fi.Mode()&os.ModeCharDevice != 0
	return SetupOpts{Home: env["HOME"], Path: env["PATH"], Shell: env["SHELL"], ZDotDir: env["ZDOTDIR"],
		MacOS: runtime.GOOS == "darwin", Stdin: os.Stdin, Interactive: tty, Exe: os.Executable}
}

// rcPath is the file the shell reads for interactive sessions: zsh's .zshrc
// (in $ZDOTDIR when set); for bash ~/.bashrc, except on macOS, where terminal
// sessions are login shells reading ~/.bash_profile — unless that file
// already sources ~/.bashrc.
func rcPath(o SetupOpts, shell string) string {
	if shell == "zsh" {
		dir := o.Home
		if o.ZDotDir != "" {
			dir = o.ZDotDir
		}
		return filepath.Join(dir, ".zshrc")
	}
	bashrc := filepath.Join(o.Home, ".bashrc")
	if !o.MacOS {
		return bashrc
	}
	profile := filepath.Join(o.Home, ".bash_profile")
	if b, err := os.ReadFile(profile); err == nil && sourcesBashrc(string(b)) {
		return bashrc
	}
	return profile
}

var sourceBashrcRe = regexp.MustCompile(`(^|[\s;&|])(\.|source)\s+["']?(~|\$HOME|\$\{HOME\})/\.bashrc`)

func sourcesBashrc(profile string) bool {
	for _, l := range strings.Split(profile, "\n") {
		l = strings.TrimSpace(l)
		if !strings.HasPrefix(l, "#") && sourceBashrcRe.MatchString(l) {
			return true
		}
	}
	return false
}

// rcBlock is appended to the shell's rc file.
func rcBlock(shell string) string {
	return "# porthole: per-project proxy\n" +
		"command -v porthole >/dev/null && eval \"$(porthole hook " + shell + ")\"\n"
}

// hasHookLine reports whether an uncommented line of rc runs the hook, i.e.
// has `$(porthole hook <shell>)` or `<(porthole hook <shell>)`.
func hasHookLine(rc, shell string) bool {
	re := regexp.MustCompile(`[$<]\(\s*(command\s+)?porthole hook ` + shell + `\s*\)`)
	for _, l := range strings.Split(rc, "\n") {
		l = strings.TrimSpace(l)
		if !strings.HasPrefix(l, "#") && re.MatchString(l) {
			return true
		}
	}
	return false
}

func lookPath(name, path string) (string, bool) {
	for _, d := range filepath.SplitList(path) {
		if d == "" {
			continue
		}
		p := filepath.Join(d, name)
		if fi, err := os.Stat(p); err == nil && fi.Mode().IsRegular() && fi.Mode()&0o111 != 0 {
			return p, true
		}
	}
	return "", false
}

func pathHas(path, dir string) bool {
	for _, d := range filepath.SplitList(path) {
		if d != "" && filepath.Clean(d) == filepath.Clean(dir) {
			return true
		}
	}
	return false
}

func runSetup(args []string, c Client, o SetupOpts, stdout, stderr io.Writer, fail func() int) int {
	shell, yes := "", false
	for i := 0; i < len(args); i++ {
		switch {
		case args[i] == "--yes" || args[i] == "-y":
			yes = true
		case args[i] == "--shell" && i+1 < len(args):
			shell = args[i+1]
			i++
		case strings.HasPrefix(args[i], "--shell="):
			shell = strings.TrimPrefix(args[i], "--shell=")
		default:
			return fail()
		}
	}
	if shell == "" {
		shell = filepath.Base(o.Shell)
		if o.Shell == "" || (shell != "zsh" && shell != "bash") {
			fmt.Fprintf(stderr, "porthole: cannot tell the shell from $SHELL (%q); pass --shell zsh or --shell bash\n", o.Shell)
			return 1
		}
	}
	if shell != "zsh" && shell != "bash" {
		fmt.Fprintf(stderr, "porthole: unsupported shell %q (zsh|bash)\n", shell)
		return 2
	}
	if o.Home == "" {
		fmt.Fprintln(stderr, "porthole: $HOME is not set")
		return 1
	}
	rc := rcPath(o, shell)
	existing, err := os.ReadFile(rc)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		fmt.Fprintf(stderr, "porthole: %v\n", err)
		return 1
	}
	rcDone := hasHookLine(string(existing), shell)
	_, inPath := lookPath("porthole", o.Path)

	var stdin io.Reader = strings.NewReader("")
	if o.Stdin != nil {
		stdin = o.Stdin
	}
	in := bufio.NewReader(stdin)
	// confirm returns (answer, refused): without --yes a non-terminal stdin
	// cannot answer, so setup stops rather than guessing.
	confirm := func(q string) (bool, bool) {
		if yes {
			return true, false
		}
		if !o.Interactive {
			fmt.Fprintln(stderr, "porthole: stdin is not a terminal; re-run with --yes to apply the changes above")
			return false, true
		}
		fmt.Fprintf(stdout, "%s [y/N] ", q)
		line, _ := in.ReadString('\n')
		l := strings.ToLower(strings.TrimSpace(line))
		return l == "y" || l == "yes", false
	}

	if !inPath {
		exe, err := exeOf(o)
		if err != nil {
			fmt.Fprintf(stderr, "porthole: cannot find the running binary: %v\n", err)
			return 1
		}
		binDir := filepath.Join(o.Home, ".local", "bin")
		link := filepath.Join(binDir, "porthole")
		fmt.Fprintf(stdout, "porthole is not in your PATH.\nWill link %s -> %s\n", link, exe)
		ok, refused := confirm("Create the link?")
		if refused {
			return 1
		}
		if ok {
			if code := makeLink(exe, binDir, link, stdout, stderr); code != 0 {
				return code
			}
			if !pathHas(o.Path, binDir) {
				fmt.Fprintf(stdout, "Warning: %s is not in your PATH; add it (e.g. export PATH=\"$HOME/.local/bin:$PATH\") before the porthole line in %s.\n", binDir, rc)
			}
		}
	}

	if rcDone {
		fmt.Fprintf(stdout, "%s: already set up\n", rc)
	} else {
		block := rcBlock(shell)
		fmt.Fprintf(stdout, "Will append to %s:\n\n%s\n", rc, block)
		ok, refused := confirm("Append to " + rc + "?")
		if refused {
			return 1
		}
		if !ok {
			fmt.Fprintln(stdout, "Nothing changed.")
			return 0
		}
		if err := appendRC(rc, string(existing), block); err != nil {
			fmt.Fprintf(stderr, "porthole: %v\n", err)
			return 1
		}
		fmt.Fprintf(stdout, "Added to %s. Open a new terminal (or run: source %s).\n", rc, rc)
	}

	// One API call with the cli header so the Connect page sees the CLI.
	if _, err := c.List(); err != nil {
		fmt.Fprintf(stdout, "Note: %s\n", apiErrText(err, c.BaseURL))
	}
	return 0
}

func exeOf(o SetupOpts) (string, error) {
	f := o.Exe
	if f == nil {
		f = os.Executable
	}
	// Deliberately not EvalSymlinks: a package manager that swaps the
	// versioned target must not break the link.
	return f()
}

func makeLink(exe, binDir, link string, stdout, stderr io.Writer) int {
	if fi, err := os.Lstat(link); err == nil {
		if fi.Mode()&os.ModeSymlink != 0 {
			if t, err := os.Readlink(link); err == nil && t == exe {
				fmt.Fprintf(stdout, "%s already points here\n", link)
				return 0
			}
		}
		fmt.Fprintf(stderr, "porthole: %s already exists; not touching it\n", link)
		return 1
	}
	if err := os.MkdirAll(binDir, 0o755); err != nil {
		fmt.Fprintf(stderr, "porthole: %v\n", err)
		return 1
	}
	if err := os.Symlink(exe, link); err != nil {
		fmt.Fprintf(stderr, "porthole: %v\n", err)
		return 1
	}
	fmt.Fprintf(stdout, "Linked %s\n", link)
	return 0
}

// appendRC appends block after a blank line (os.O_APPEND keeps the file's
// mode; a new file gets 0644).
func appendRC(rc, existing, block string) error {
	f, err := os.OpenFile(rc, os.O_WRONLY|os.O_APPEND|os.O_CREATE, 0o644)
	if err != nil {
		return err
	}
	pre := "\n"
	switch {
	case existing == "":
		pre = ""
	case !strings.HasSuffix(existing, "\n"):
		pre = "\n\n"
	}
	if _, err := f.WriteString(pre + block); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}

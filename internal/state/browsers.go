package state

import (
	"fmt"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"
)

// MaxBrowsers caps the remembered browser bindings; the least recently seen go first.
const MaxBrowsers = 50

// MaxBrowserLabel is the longest browser profile label, in characters.
const MaxBrowserLabel = 64

// CheckBrowserBinding validates one binding from the extension: a label of
// 1..MaxBrowserLabel characters without control characters, and a profile
// that is "" (direct), BySites or a profile name. The profile may not exist (yet).
func CheckBrowserBinding(b BrowserBinding) error {
	if b.Label == "" || strings.TrimSpace(b.Label) != b.Label {
		return fmt.Errorf("browser label must be non-empty and trimmed")
	}
	if !utf8.ValidString(b.Label) || utf8.RuneCountInString(b.Label) > MaxBrowserLabel || strings.IndexFunc(b.Label, unicode.IsControl) >= 0 {
		return fmt.Errorf("browser label must be at most %d characters, no control characters", MaxBrowserLabel)
	}
	if b.Profile != "" && b.Profile != BySites && !slugRe.MatchString(b.Profile) {
		return fmt.Errorf("browser %q: bad profile %q", b.Label, b.Profile)
	}
	return nil
}

// ValidateBrowsers checks the binding list on its own (the state-only save path).
func ValidateBrowsers(st State, max int) error {
	if len(st.Browsers) > max {
		return fmt.Errorf("browsers: %d entries, at most %d", len(st.Browsers), max)
	}
	seen := map[string]bool{}
	for _, b := range st.Browsers {
		if err := CheckBrowserBinding(b); err != nil {
			return err
		}
		if seen[b.Label] {
			return fmt.Errorf("browsers: duplicate label %q", b.Label)
		}
		seen[b.Label] = true
	}
	return nil
}

// NoteBrowser adds or replaces the binding with b's label, then drops the
// least recently seen bindings beyond max.
func (st *State) NoteBrowser(b BrowserBinding, max int) {
	replaced := false
	for i := range st.Browsers {
		if st.Browsers[i].Label == b.Label {
			st.Browsers[i] = b
			replaced = true
			break
		}
	}
	if !replaced {
		st.Browsers = append(st.Browsers, b)
	}
	if over := len(st.Browsers) - max; over > 0 {
		idx := make([]int, len(st.Browsers))
		for i := range idx {
			idx[i] = i
		}
		sort.SliceStable(idx, func(a, c int) bool { return st.Browsers[idx[a]].SeenAt.Before(st.Browsers[idx[c]].SeenAt) })
		drop := map[int]bool{}
		for _, i := range idx[:over] {
			drop[i] = true
		}
		out := st.Browsers[:0]
		for i, x := range st.Browsers {
			if !drop[i] {
				out = append(out, x)
			}
		}
		st.Browsers = out
	}
}

// PruneBrowsers drops bindings whose profile no longer exists (direct and
// by-sites ones stay).
func (st *State) PruneBrowsers() {
	out := st.Browsers[:0]
	for _, b := range st.Browsers {
		if b.Profile == "" || b.Profile == BySites || st.hasProfile(b.Profile) {
			out = append(out, b)
		}
	}
	st.Browsers = out
}

// cleanBrowsers keeps the valid bindings of a loaded file (written before they
// were validated): the most recently seen one per label, within MaxBrowsers.
func cleanBrowsers(in []BrowserBinding) []BrowserBinding {
	var st State
	st.Browsers = []BrowserBinding{}
	for _, b := range in {
		if CheckBrowserBinding(b) != nil {
			continue
		}
		dup := false
		for i, x := range st.Browsers {
			if x.Label == b.Label {
				dup = true
				if b.SeenAt.After(x.SeenAt) {
					st.Browsers[i] = b
				}
			}
		}
		if !dup {
			st.NoteBrowser(b, MaxBrowsers)
		}
	}
	return st.Browsers
}

package state

import (
	"fmt"
	"path"
	"sort"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// MaxFolders caps the remembered folders; the least recently seen go first.
const MaxFolders = 200

// CleanFolderPath validates a reported folder path: absolute (POSIX, the host
// is macOS or Linux), at most 1024 bytes, valid UTF-8, no NUL or line breaks.
// It returns the cleaned path.
func CleanFolderPath(p string) (string, bool) {
	if p == "" || len(p) > 1024 || !utf8.ValidString(p) || !strings.HasPrefix(p, "/") || strings.IndexFunc(p, unicode.IsControl) >= 0 {
		return "", false
	}
	return path.Clean(p), true
}

// PruneFolders drops folders whose profile no longer exists.
func (st *State) PruneFolders() {
	out := st.Folders[:0]
	for _, f := range st.Folders {
		if st.hasProfile(f.Profile) {
			out = append(out, f)
		}
	}
	st.Folders = out
}

func (st State) hasProfile(name string) bool {
	for _, p := range st.Profiles {
		if p.Name == name {
			return true
		}
	}
	return false
}

// ValidateFolders checks the folder list on its own (the state-only save path).
func ValidateFolders(st State, max int) error {
	if len(st.Folders) > max {
		return fmt.Errorf("folders: %d entries, at most %d", len(st.Folders), max)
	}
	seen := map[string]bool{}
	for _, f := range st.Folders {
		if c, ok := CleanFolderPath(f.Path); !ok || c != f.Path {
			return fmt.Errorf("folders: bad path %q", f.Path)
		}
		if !slugRe.MatchString(f.Profile) {
			return fmt.Errorf("folders: bad profile %q", f.Profile)
		}
		if seen[f.Path] {
			return fmt.Errorf("folders: duplicate path %q", f.Path)
		}
		seen[f.Path] = true
	}
	return nil
}

// Folder sources: who reported a folder.
const (
	SourceTerminal = "terminal" // the shell hook switched into it
	SourceLink     = "link"     // `porthole link` (not proof the hook works)
)

// FromTerminal is true for folders the shell hook reported. Entries saved
// before sources existed have none and came from the hook.
func (f FolderMark) FromTerminal() bool { return f.Source == SourceTerminal || f.Source == "" }

// NoteFolder records f (upsert by path) and keeps at most max entries,
// dropping the least recently seen. A `porthole link` report about a folder
// the hook already reported only updates the tunnel: the hook's time stays
// (it is the evidence that the terminal is connected).
func (st *State) NoteFolder(f FolderMark, max int) {
	found := false
	for i := range st.Folders {
		if st.Folders[i].Path == f.Path {
			if f.Source == SourceLink && st.Folders[i].FromTerminal() {
				st.Folders[i].Profile = f.Profile
			} else {
				st.Folders[i] = f
			}
			found = true
			break
		}
	}
	if !found {
		st.Folders = append(st.Folders, f)
	}
	if len(st.Folders) > max {
		sort.SliceStable(st.Folders, func(i, j int) bool { return st.Folders[i].SeenAt.After(st.Folders[j].SeenAt) })
		st.Folders = st.Folders[:max]
	}
}

// FolderFresh is true when the folder is already recorded with the same tunnel
// and source less than maxAge ago: a repeat report needs no save.
func (st State) FolderFresh(f FolderMark, maxAge time.Duration) bool {
	for _, g := range st.Folders {
		if g.Path == f.Path {
			sameSource := g.Source == f.Source || (f.Source == SourceTerminal && g.FromTerminal())
			return g.Profile == f.Profile && sameSource && f.SeenAt.Sub(g.SeenAt) < maxAge && !f.SeenAt.Before(g.SeenAt)
		}
	}
	return false
}

// ForgetFolder removes the entry for p; false when there was none.
func (st *State) ForgetFolder(p string) bool {
	for i := range st.Folders {
		if st.Folders[i].Path == p {
			st.Folders = append(st.Folders[:i], st.Folders[i+1:]...)
			return true
		}
	}
	return false
}

// FoldersNewestFirst returns a copy sorted by SeenAt, newest first, without
// folders of profiles that no longer exist.
func (st State) FoldersNewestFirst() []FolderMark {
	out := []FolderMark{}
	for _, f := range st.Folders {
		if st.hasProfile(f.Profile) {
			out = append(out, f)
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].SeenAt.After(out[j].SeenAt) })
	return out
}

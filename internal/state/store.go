package state

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
)

// Store persists State as a JSON file.
type Store struct{ path string }

func NewStore(path string) *Store { return &Store{path: path} }

// Load returns the saved state, or an empty State{Version:1} if no file exists.
func (s *Store) Load() (State, error) {
	b, err := os.ReadFile(s.path)
	if errors.Is(err, fs.ErrNotExist) {
		return empty(), nil
	}
	if err != nil {
		return State{}, err
	}
	var st State
	if err := json.Unmarshal(b, &st); err != nil {
		return State{}, fmt.Errorf("state file %s: %w", s.path, err)
	}
	if st.Version == 0 {
		st.Version = 1
	}
	if st.Sources == nil {
		st.Sources = []Source{}
	}
	if st.Profiles == nil {
		st.Profiles = []Profile{}
	}
	st.Browsers = cleanBrowsers(st.Browsers)
	if st.Folders == nil {
		st.Folders = []FolderMark{}
	}
	if st.Sites == nil {
		st.Sites = []Site{}
	}
	return st, nil
}

func empty() State {
	return State{Version: 1, Sources: []Source{}, Profiles: []Profile{}, Browsers: []BrowserBinding{}, Folders: []FolderMark{}, Sites: []Site{}}
}

// Save writes atomically (tmp file + rename) with mode 0600.
func (s *Store) Save(st State) error {
	b, err := json.Marshal(st) // compact: keeps Node.Outbound bytes verbatim
	if err != nil {
		return err
	}
	dir := filepath.Dir(s.path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".state-*.tmp") // created 0600
	if err != nil {
		return err
	}
	name := tmp.Name()
	fail := func(err error) error {
		tmp.Close()
		os.Remove(name)
		return err
	}
	if err := tmp.Chmod(0o600); err != nil {
		return fail(err)
	}
	if _, err := tmp.Write(b); err != nil {
		return fail(err)
	}
	if err := tmp.Sync(); err != nil {
		return fail(err)
	}
	if err := tmp.Close(); err != nil {
		os.Remove(name)
		return err
	}
	if err := os.Rename(name, s.path); err != nil {
		os.Remove(name)
		return err
	}
	return nil
}

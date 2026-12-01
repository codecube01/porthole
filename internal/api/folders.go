package api

import (
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/codecube01/porthole/internal/state"
)

// Headers the CLI sends when it acts for a project folder: the hook on a
// profile switch, `porthole link`. The path is URL-path-escaped (slashes kept)
// so any folder name fits in a header.
const (
	hdrDir     = "X-Porthole-Dir"
	hdrProfile = "X-Porthole-Profile"
)

// folderRefresh: a repeat report of the same folder within this is not saved.
const folderRefresh = 5 * time.Minute

// noteFolder records the folder a CLI call reports, if any. Bad or unknown
// values are ignored: this is a hint for the UI, never an error for the caller.
func (s *Server) noteFolder(r *http.Request) {
	raw := r.Header.Get(hdrDir)
	if raw == "" {
		return
	}
	unesc, err := url.PathUnescape(raw)
	if err != nil {
		return
	}
	dir, ok := state.CleanFolderPath(unesc)
	prof := r.Header.Get(hdrProfile)
	if !ok || prof == "" {
		return
	}
	if _, known := findProfile(s.snapshot(), prof); !known {
		return
	}
	// The hook proves the terminal is connected; `porthole link` only links.
	src := state.SourceLink
	if strings.HasPrefix(r.Header.Get("X-Porthole-Client"), "hook/") {
		src = state.SourceTerminal
	}
	f := state.FolderMark{Path: dir, Profile: prof, SeenAt: s.now().UTC(), Source: src}
	if s.snapshot().FolderFresh(f, folderRefresh) {
		return // reported a moment ago: skip the save (and its fsync) on every cd
	}
	// State only: a folder note never touches sing-box.
	if err := s.mutateState(func(st *state.State) error { st.NoteFolder(f, state.MaxFolders); return nil }); err != nil {
		s.logf("folder %q: %v", dir, err)
	}
}

func (s *Server) routesFolders(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/folders", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, s.snapshot().FoldersNewestFirst())
	})

	// Forgets a reported folder. The .porthole file stays: the server can't
	// reach the host's files (`porthole unlink` removes it).
	mux.HandleFunc("DELETE /api/folders", func(w http.ResponseWriter, r *http.Request) {
		p, ok := state.CleanFolderPath(r.URL.Query().Get("path"))
		if !ok {
			s.writeErr(w, errStatus(http.StatusBadRequest, "path must be an absolute folder path"))
			return
		}
		err := s.mutateState(func(st *state.State) error {
			if !st.ForgetFolder(p) {
				return errStatus(http.StatusNotFound, "folder %q not found", p)
			}
			return nil
		})
		if err != nil {
			s.writeErr(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"deleted": p})
	})
}

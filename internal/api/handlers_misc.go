package api

import (
	"fmt"
	"net/http"
	"strings"

	"github.com/codecube01/porthole/internal/snippets"
	"github.com/codecube01/porthole/internal/state"
	"github.com/codecube01/porthole/internal/version"
)

func (s *Server) routesMisc(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/meta", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]any{
			"port_range":   fmt.Sprintf("%d-%d", s.cfg.Ports.From, s.cfg.Ports.To),
			"ui_port":      s.cfg.UIPort,
			"core_running": s.core.Running(),
			"version":      version.String(),
			"hook_seen_at": s.hookSeenAt(),
		})
	})

	mux.HandleFunc("GET /api/browsers", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, s.snapshot().Browsers)
	})

	mux.HandleFunc("POST /api/browsers", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Label   string `json:"label"`
			Profile string `json:"profile"`
		}
		if err := decode(w, r, &body); err != nil {
			s.writeErr(w, err)
			return
		}
		body.Label = strings.TrimSpace(body.Label)
		if body.Label == "" {
			s.writeErr(w, errStatus(http.StatusBadRequest, "label is required"))
			return
		}
		b := state.BrowserBinding{Label: body.Label, Profile: body.Profile, SeenAt: s.now()}
		if err := state.CheckBrowserBinding(b); err != nil {
			s.writeErr(w, errStatus(http.StatusBadRequest, "%v", err))
			return
		}
		// bindings are not part of the proxy config: the state-only path
		err := s.mutateState(func(st *state.State) error {
			st.NoteBrowser(b, state.MaxBrowsers)
			return nil
		})
		if err != nil {
			s.writeErr(w, err)
			return
		}
		writeJSON(w, http.StatusOK, b)
	})

	// Removes a browser binding (the UI's Remove). The extension heartbeat
	// re-registers a Chrome profile that still has it installed.
	mux.HandleFunc("DELETE /api/browsers/{label}", func(w http.ResponseWriter, r *http.Request) {
		label := r.PathValue("label")
		err := s.mutateState(func(st *state.State) error {
			for i := range st.Browsers {
				if st.Browsers[i].Label == label {
					st.Browsers = append(st.Browsers[:i], st.Browsers[i+1:]...)
					return nil
				}
			}
			return errStatus(http.StatusNotFound, "browser %q not found", label)
		})
		if err != nil {
			s.writeErr(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"deleted": label})
	})

	mux.HandleFunc("GET /api/logs", func(w http.ResponseWriter, r *http.Request) {
		lines := []string{}
		for _, l := range s.core.Logs() {
			lines = append(lines, s.red.String(l))
		}
		writeJSON(w, http.StatusOK, map[string]any{"lines": lines})
	})

	mux.HandleFunc("GET /api/browsers-list", func(w http.ResponseWriter, r *http.Request) {
		out := []map[string]string{}
		for _, b := range snippets.Browsers {
			out = append(out, map[string]string{"id": b.ID, "title": b.Title, "mac_app": b.MacApp, "linux_bin": b.LinuxBin})
		}
		writeJSON(w, http.StatusOK, out)
	})
}

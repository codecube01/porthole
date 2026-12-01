package api

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"strings"

	"github.com/codecube01/porthole/internal/links"
	"github.com/codecube01/porthole/internal/redact"
	"github.com/codecube01/porthole/internal/state"
	"github.com/codecube01/porthole/internal/subs"
)

func (s *Server) routesSources(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/sources", func(w http.ResponseWriter, r *http.Request) {
		out := []state.SourceView{}
		for _, src := range s.snapshot().Sources {
			out = append(out, state.ViewSource(src))
		}
		writeJSON(w, http.StatusOK, out)
	})

	mux.HandleFunc("POST /api/sources", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Raw          string `json:"raw"`
			Name         string `json:"name"`
			RefreshHours int    `json:"refresh_hours"`
		}
		if err := decode(w, r, &body); err != nil {
			s.writeErr(w, err)
			return
		}
		src, err := s.buildSource(r.Context(), strings.TrimSpace(body.Raw), body.Name, body.RefreshHours)
		if err != nil {
			s.writeErr(w, err)
			return
		}
		if err := s.mutate(func(st *state.State) error {
			st.Sources = append(st.Sources, src)
			return nil
		}); err != nil {
			s.writeErr(w, err)
			return
		}
		writeJSON(w, http.StatusOK, state.ViewSource(src))
	})

	mux.HandleFunc("POST /api/sources/{id}/refresh", func(w http.ResponseWriter, r *http.Request) {
		v, err := s.refreshSource(r.Context(), r.PathValue("id"))
		if err != nil {
			s.writeErr(w, err)
			return
		}
		writeJSON(w, http.StatusOK, v)
	})

	mux.HandleFunc("DELETE /api/sources/{id}", func(w http.ResponseWriter, r *http.Request) {
		id := r.PathValue("id")
		err := s.mutate(func(st *state.State) error {
			idx := -1
			for i := range st.Sources {
				if st.Sources[i].ID == id {
					idx = i
				}
			}
			if idx < 0 {
				return errStatus(http.StatusNotFound, "source %q not found", id)
			}
			if used := st.ProfilesUsingSource(id); len(used) > 0 {
				return &statusErr{code: http.StatusConflict, msg: "source is used by profiles",
					extra: map[string]any{"profiles": used}}
			}
			st.Sources = append(st.Sources[:idx], st.Sources[idx+1:]...)
			return nil
		})
		if err != nil {
			s.writeErr(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"deleted": id})
	})
}

// buildSource parses raw into a new Source (fetching a subscription once).
func (s *Server) buildSource(ctx context.Context, raw, name string, hours int) (state.Source, error) {
	if raw == "" {
		return state.Source{}, errStatus(http.StatusBadRequest, "raw is empty")
	}
	src := state.Source{ID: state.NewSourceID(), Raw: raw, Name: name, RefreshHours: hours, Nodes: []links.Node{}}
	lower := strings.ToLower(raw)
	switch {
	case !strings.ContainsAny(raw, "\r\n") && (strings.HasPrefix(lower, "http://") || strings.HasPrefix(lower, "https://")):
		src.Kind = "subscription"
		subs.Refresh(ctx, &src, s.fetch, s.now())
		if len(src.Nodes) == 0 {
			msg := "subscription yielded no nodes"
			if src.LastError != "" {
				msg += ": " + src.LastError
			}
			return state.Source{}, errStatus(http.StatusBadRequest, "%s", msg)
		}
		if src.Name == "" {
			if u, err := url.Parse(raw); err == nil {
				src.Name = u.Host
			}
		}
	default:
		src.Kind = "link"
		if strings.Contains(raw, "[Interface]") {
			src.Kind = "wireguard"
		}
		nodes, err := links.ParseAny(raw)
		if err != nil {
			return state.Source{}, err
		}
		if len(nodes) == 0 {
			return state.Source{}, errStatus(http.StatusBadRequest, "no links found")
		}
		src.Nodes = nodes
		src.UpdatedAt = s.now()
		if src.Name == "" {
			if src.Name = nodes[0].Name; src.Name == "" {
				src.Name = nodes[0].Server
			}
		}
	}
	return src, nil
}

// refreshSource fetches outside the lock, then persists the result (a failed
// fetch still persists LastError, with Nodes untouched).
func (s *Server) refreshSource(ctx context.Context, id string) (state.SourceView, error) {
	var cp state.Source
	found := false
	for _, src := range s.snapshot().Sources {
		if src.ID == id {
			cp, found = src, true
		}
	}
	if !found {
		return state.SourceView{}, errStatus(http.StatusNotFound, "source %q not found", id)
	}
	if cp.Kind != "subscription" {
		return state.SourceView{}, errStatus(http.StatusBadRequest, "only subscriptions can be refreshed")
	}
	prevUpdated := cp.UpdatedAt
	subs.Refresh(ctx, &cp, s.fetch, s.now())
	if ctx.Err() != nil { // shutdown/cancel: nothing was learned, persist nothing
		return state.SourceView{}, ctx.Err()
	}
	succeeded := !cp.UpdatedAt.Equal(prevUpdated)
	var view state.SourceView
	err := s.mutate(func(st *state.State) error {
		for i := range st.Sources {
			if st.Sources[i].ID == id {
				if succeeded {
					st.Sources[i].Nodes = cp.Nodes
					st.Sources[i].UpdatedAt = cp.UpdatedAt
				}
				st.Sources[i].LastError = cp.LastError
				view = state.ViewSource(st.Sources[i])
				return nil
			}
		}
		return errStatus(http.StatusNotFound, "source %q not found", id)
	})
	var se *statusErr
	if err != nil && succeeded && !(errors.As(err, &se) && se.code == http.StatusNotFound) {
		// The new nodes were rejected (validation, sing-box check, apply): keep
		// the old ones but record why, so the source doesn't look fresh. The
		// message may carry the new nodes' secrets, which the shared redactor
		// doesn't know yet.
		red := redact.New()
		red.SetSecrets(union(redact.SecretsOf(s.snapshot()), redact.SecretsOf(state.State{Sources: []state.Source{cp}})))
		msg := "new nodes rejected: " + red.String(err.Error())
		if serr := s.mutateState(func(st *state.State) error {
			for i := range st.Sources {
				if st.Sources[i].ID == id {
					st.Sources[i].LastError = msg
				}
			}
			return nil
		}); serr != nil {
			s.logf("refresh %s: recording the error failed: %v", id, serr)
		}
	}
	return view, err
}

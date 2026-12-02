package api

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"time"

	"github.com/codecube01/porthole/internal/pac"
	"github.com/codecube01/porthole/internal/state"
)

// pacSeenRefresh: a repeat PAC fetch within this is not saved.
const pacSeenRefresh = time.Hour

type sitesBody struct {
	Sites   []state.Site `json:"sites"`
	Default string       `json:"default"`
}

func (s *Server) sitesView() map[string]any {
	st := s.snapshot()
	seen := ""
	if !st.PACSeenAt.IsZero() {
		seen = st.PACSeenAt.UTC().Format(time.RFC3339)
	}
	sites := st.Sites
	if sites == nil {
		sites = []state.Site{}
	}
	sum := sha256.Sum256([]byte(pac.Generate(st)))
	return map[string]any{
		"sites":       sites,
		"default":     st.SitesDefault,
		"pac_url":     fmt.Sprintf("http://127.0.0.1:%d/proxy.pac", s.cfg.UIPort),
		"pac_seen_at": seen,
		// changes with the PAC's content; the extension adds it to the PAC URL
		// (?r=) so that Chrome, which caches the file, fetches it again
		"pac_rev": hex.EncodeToString(sum[:6]),
	}
}

// notePACFetch records that the PAC was fetched (proof that the system or a
// browser uses it), saving at most once per pacSeenRefresh.
func (s *Server) notePACFetch() {
	now := s.now().UTC()
	if now.Sub(s.snapshot().PACSeenAt) < pacSeenRefresh {
		return
	}
	if err := s.mutateState(func(st *state.State) error { st.PACSeenAt = now; return nil }); err != nil {
		s.logf("pac fetch: %v", err)
	}
}

func (s *Server) routesSites(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/sites", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, s.sitesView())
	})

	// Replaces the whole set. Domains are normalized here; the rest is
	// validated by mutateState. Site rules never touch sing-box: the PAC is
	// generated per request.
	mux.HandleFunc("PUT /api/sites", func(w http.ResponseWriter, r *http.Request) {
		var body sitesBody
		if err := decode(w, r, &body); err != nil {
			s.writeErr(w, err)
			return
		}
		sites := make([]state.Site, 0, len(body.Sites))
		for _, x := range body.Sites {
			d, err := state.NormalizeSite(x.Domain)
			if err != nil {
				s.writeErr(w, errStatus(http.StatusBadRequest, "site %q: %v", x.Domain, err))
				return
			}
			sites = append(sites, state.Site{Domain: d, Profile: x.Profile})
		}
		err := s.mutateState(func(st *state.State) error {
			st.Sites, st.SitesDefault = sites, body.Default
			return nil
		})
		if err != nil {
			s.writeErr(w, err)
			return
		}
		writeJSON(w, http.StatusOK, s.sitesView())
	})

	// The PAC is for the system proxy fetcher and browsers' own proxy code,
	// never for web pages: a page could otherwise load it with <script> and
	// learn the user's site list. Browsers mark page requests with
	// Sec-Fetch-Site; nosniff with this MIME type also stops script execution.
	mux.HandleFunc("GET /proxy.pac", func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Cross-Origin-Resource-Policy", "same-origin")
		h.Set("Cache-Control", "no-store")
		if site := r.Header.Get("Sec-Fetch-Site"); site != "" && site != "same-origin" && site != "none" {
			writeJSON(w, http.StatusForbidden, map[string]any{"error": "the PAC file is not for web pages"})
			return
		}
		body := pac.Generate(s.snapshot())
		s.notePACFetch()
		h.Set("Content-Type", "application/x-ns-proxy-autoconfig")
		w.WriteHeader(http.StatusOK)
		io.WriteString(w, body)
	})
}

package api

import (
	"fmt"
	"mime"
	"net/http"
	"regexp"
	"strings"
	"time"
)

// guard blocks DNS rebinding (Host), cross-site writes (Origin), form-style
// CSRF (Content-Type) and framing by other sites (clickjacking). No CORS
// headers are ever sent.
func (s *Server) guard(next http.Handler) http.Handler {
	hosts := map[string]bool{
		fmt.Sprintf("localhost:%d", s.cfg.UIPort): true,
		fmt.Sprintf("127.0.0.1:%d", s.cfg.UIPort): true,
	}
	origins := map[string]bool{
		fmt.Sprintf("http://localhost:%d", s.cfg.UIPort): true,
		fmt.Sprintf("http://127.0.0.1:%d", s.cfg.UIPort): true,
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Content-Security-Policy", "frame-ancestors 'none'")
		if !hosts[strings.ToLower(r.Host)] {
			writeJSON(w, http.StatusMisdirectedRequest, map[string]any{"error": "bad Host"})
			return
		}
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			o := r.Header.Get("Origin")
			ext := r.Method == http.MethodPost && r.URL.Path == "/api/browsers" &&
				strings.HasPrefix(o, "chrome-extension://")
			if !origins[o] && !ext {
				writeJSON(w, http.StatusForbidden, map[string]any{"error": "bad Origin"})
				return
			}
			if r.ContentLength != 0 {
				mt, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
				if err != nil || mt != "application/json" {
					writeJSON(w, http.StatusUnsupportedMediaType, map[string]any{"error": "Content-Type must be application/json"})
					return
				}
			}
		}
		s.noteClient(r.Header.Get("X-Porthole-Client"))
		s.noteFolder(r)
		next.ServeHTTP(w, r)
	})
}

var clientKindRe = regexp.MustCompile(`^(hook/(zsh|bash)|cli)$`)

// noteClient remembers when each kind of CLI client last called (in memory
// only). Values outside the known set are ignored, so the map stays tiny.
func (s *Server) noteClient(kind string) {
	if !clientKindRe.MatchString(kind) {
		return
	}
	s.clientMu.Lock()
	defer s.clientMu.Unlock()
	if s.clientSeen == nil {
		s.clientSeen = map[string]time.Time{}
	}
	s.clientSeen[kind] = s.now()
}

// hookSeenAt is the RFC3339 time the shell hook was last heard from: the
// latest hook/* call (memory) or the newest folder a terminal reported
// (persisted, so it survives a restart — a reported folder proves the hook
// works). "" if neither.
func (s *Server) hookSeenAt() string {
	var last time.Time
	for _, f := range s.snapshot().FoldersNewestFirst() {
		if f.FromTerminal() {
			last = f.SeenAt
			break
		}
	}
	s.clientMu.Lock()
	defer s.clientMu.Unlock()
	for k, t := range s.clientSeen {
		if strings.HasPrefix(k, "hook/") && t.After(last) {
			last = t
		}
	}
	if last.IsZero() {
		return ""
	}
	return last.UTC().Format(time.RFC3339)
}

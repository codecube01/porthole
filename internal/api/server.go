// Package api is portholed's REST API: Host/Origin guard, transactional state
// mutation and the embedded UI.
package api

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"path"
	"sync"
	"time"

	"github.com/codecube01/porthole/internal/health"
	"github.com/codecube01/porthole/internal/redact"
	"github.com/codecube01/porthole/internal/singbox"
	"github.com/codecube01/porthole/internal/state"
	"github.com/codecube01/porthole/internal/subs"
	"github.com/codecube01/porthole/web"
)

// Core is the sing-box process as the API sees it. *singbox.Supervisor satisfies it.
type Core interface {
	Apply([]byte) error
	Stop()
	Running() bool
	RealityHint() bool
	Logs() []string
}

// Config is the static server configuration.
type Config struct {
	UIPort  int
	Ports   state.PortRange
	DataDir string
	// UI is the rooted UI build (the contents of web/dist). Nil means the
	// embedded web.DistFS.
	UI fs.FS
}

// Server owns the state. Store has no lock, so every Load/modify/Save goes
// through mu.
type Server struct {
	cfg     Config
	store   *state.Store
	core    Core
	checker *health.Checker
	red     *redact.Redactor
	fetch   subs.Fetcher
	now     func() time.Time
	clash   singbox.Clash // sing-box's clash API; tests point it at a fake

	// Logf, if set, receives portholed's own log lines (it must redact).
	Logf func(format string, args ...any)

	clientMu   sync.Mutex
	clientSeen map[string]time.Time // X-Porthole-Client kind -> last call

	mu      sync.Mutex
	st      state.State
	applied []byte // last config handed to the core; nil when the core is stopped
}

// New loads the state and primes the redactor.
func New(cfg Config, store *state.Store, core Core, chk *health.Checker, red *redact.Redactor, fetch subs.Fetcher) (*Server, error) {
	st, err := store.Load()
	if err != nil {
		return nil, err
	}
	if fetch == nil {
		fetch = subs.HTTPFetcher
	}
	if cfg.UI == nil {
		cfg.UI = web.DistFS
	}
	red.SetSecrets(redact.SecretsOf(st))
	return &Server{cfg: cfg, store: store, core: core, checker: chk, red: red, fetch: fetch,
		now: time.Now, st: st, clash: singbox.Clash{Base: "http://" + singbox.ClashAddr}}, nil
}

func (s *Server) logf(format string, args ...any) {
	if s.Logf != nil {
		s.Logf(format, args...)
	}
}

// snapshot returns the current state. States are replaced, never edited in
// place, so the copy is safe to read without the lock.
func (s *Server) snapshot() state.State {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.st
}

// Handler is guard -> mux (API + SPA).
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	s.routesProfiles(mux)
	s.routesSources(mux)
	s.routesMisc(mux)
	s.routesConnections(mux)
	s.routesFolders(mux)
	s.routesSites(mux)
	mux.HandleFunc("/api/", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusNotFound, map[string]any{"error": "not found"})
	})
	mux.Handle("/", spaHandler(s.cfg.UI))
	return s.guard(mux)
}

func spaHandler(dist fs.FS) http.Handler {
	files := http.FileServerFS(dist)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if _, err := fs.Stat(dist, "index.html"); err != nil {
			if r.URL.Path == "/" {
				w.Header().Set("Content-Type", "text/plain; charset=utf-8")
				fmt.Fprintln(w, "porthole API is running; UI not built")
				return
			}
			http.NotFound(w, r)
			return
		}
		if p := path.Clean(r.URL.Path); p != "/" {
			// only regular files are served as is; directories and unknown
			// paths fall back to index.html (no listings)
			if fi, err := fs.Stat(dist, p[1:]); err != nil || fi.IsDir() {
				r = r.Clone(r.Context())
				r.URL.Path = "/"
			}
		}
		files.ServeHTTP(w, r)
	})
}

// ---- JSON helpers ----

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(v)
}

// statusErr carries an HTTP status through mutate.
type statusErr struct {
	code  int
	msg   string
	extra map[string]any
}

func (e *statusErr) Error() string { return e.msg }

func errStatus(code int, format string, args ...any) error {
	return &statusErr{code: code, msg: fmt.Sprintf(format, args...)}
}

// writeErr maps an error to a response: statusErr keeps its code, anything
// else is a 400 (validation/check failures).
func (s *Server) writeErr(w http.ResponseWriter, err error) {
	code, body := http.StatusBadRequest, map[string]any{}
	var se *statusErr
	if errors.As(err, &se) {
		code = se.code
		for k, v := range se.extra {
			body[k] = v
		}
	}
	body["error"] = s.red.String(err.Error())
	writeJSON(w, code, body)
}

func decode(w http.ResponseWriter, r *http.Request, v any) error {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	if err := json.NewDecoder(r.Body).Decode(v); err != nil {
		return errStatus(http.StatusBadRequest, "invalid JSON body: %v", err)
	}
	return nil
}

// ---- background jobs used by portholed ----

// Bootstrap applies the loaded state to the core at startup.
func (s *Server) Bootstrap() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, p := range s.st.Profiles {
		for _, w := range state.PortWarnings(p, s.cfg.Ports, s.cfg.UIPort) {
			s.logf("profile %q: %s", p.Name, w)
		}
	}
	cfg, active, err := s.render(s.st)
	if err != nil {
		return err
	}
	if !active {
		return nil
	}
	if err := s.core.Apply(cfg); err != nil { // checks first
		return err
	}
	s.applied = cfg
	return nil
}

// CheckAll runs a health pass over every profile.
func (s *Server) CheckAll(ctx context.Context) {
	s.checker.CheckAll(ctx, s.snapshot(), s.core, singbox.Clash{Base: "http://" + singbox.ClashAddr})
}

// RefreshDue refreshes every subscription whose interval has elapsed.
func (s *Server) RefreshDue(ctx context.Context) {
	now := s.now()
	for _, src := range s.snapshot().Sources {
		if !subs.Due(src, now) {
			continue
		}
		if _, err := s.refreshSource(ctx, src.ID); err != nil {
			s.logf("subscription %s refresh: %v", src.ID, err)
		}
	}
}

func equalCfg(a, b []byte) bool { return a != nil && bytes.Equal(a, b) }

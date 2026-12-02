package api

import (
	"encoding/json"
	"errors"
	"net/http"

	"github.com/codecube01/porthole/internal/redact"
	"github.com/codecube01/porthole/internal/singbox"
	"github.com/codecube01/porthole/internal/state"
)

func cloneState(st state.State) (state.State, error) {
	b, err := json.Marshal(st)
	if err != nil {
		return state.State{}, err
	}
	var out state.State
	if err := json.Unmarshal(b, &out); err != nil {
		return state.State{}, err
	}
	if out.Version == 0 {
		out.Version = 1
	}
	if out.Sources == nil {
		out.Sources = []state.Source{}
	}
	if out.Profiles == nil {
		out.Profiles = []state.Profile{}
	}
	if out.Browsers == nil {
		out.Browsers = []state.BrowserBinding{}
	}
	if out.Folders == nil {
		out.Folders = []state.FolderMark{}
	}
	if out.Sites == nil {
		out.Sites = []state.Site{}
	}
	return out, nil
}

// render generates the config; active is false when no profile has an
// effective node (the core should then be stopped, not started).
func (s *Server) render(st state.State) (cfg []byte, active bool, err error) {
	cfg, err = singbox.Generate(st)
	if err != nil {
		return nil, false, err
	}
	for _, p := range st.Profiles {
		if nodes, _ := st.Effective(p); len(nodes) > 0 {
			active = true
		}
	}
	return cfg, active, nil
}

func union(a, b []string) []string {
	return append(append([]string{}, a...), b...)
}

// mutate runs fn on a copy of the state and commits it only if it validates,
// generates, passes `sing-box check`, applies and saves. Any error leaves the
// memory and the file untouched. Callers must NOT hold s.mu.
func (s *Server) mutate(fn func(*state.State) error) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	next, err := cloneState(s.st)
	if err != nil {
		return errStatus(http.StatusInternalServerError, "copy state: %v", err)
	}
	if err := fn(&next); err != nil {
		return err
	}
	next.RefreshCache()
	if err := state.Validate(next, s.st, s.cfg.Ports, s.cfg.UIPort); err != nil {
		return err
	}
	if err := state.ValidateSites(next); err != nil {
		return err
	}
	cfg, active, err := s.render(next)
	if err != nil {
		return err
	}

	oldSecrets, newSecrets := redact.SecretsOf(s.st), redact.SecretsOf(next)
	s.red.SetSecrets(union(oldSecrets, newSecrets)) // mask startup lines carrying new secrets
	restore := func() { s.red.SetSecrets(oldSecrets) }

	prevApplied := s.applied
	switch {
	case !active:
		s.core.Stop()
		s.applied = nil
	case equalCfg(s.applied, cfg) && s.core.Running():
		// config unchanged and core up: do not disturb it
	default:
		// Apply runs `sing-box check` before installing anything.
		if err := s.core.Apply(cfg); err != nil {
			restore()
			var ce *singbox.CheckError
			if errors.As(err, &ce) {
				return err // the config is wrong (400); nothing was installed
			}
			// Supervisor.Apply may already have installed the rejected file,
			// so what the core runs is unknown: never skip a later Apply.
			s.applied = nil
			return errStatus(http.StatusInternalServerError, "apply failed: %v", err)
		}
		s.applied = cfg
	}
	if err := s.store.Save(next); err != nil {
		s.rollbackCore(prevApplied)
		restore()
		return errStatus(http.StatusInternalServerError, "save state: %v", err)
	}
	s.st = next
	s.red.SetSecrets(newSecrets)
	return nil
}

// mutateState is mutate for changes that can't affect the proxy config (the
// folder list, browser bindings): copy, change, validate those lists, save,
// swap. It never renders, checks, applies or stops sing-box. Callers must NOT
// hold s.mu.
func (s *Server) mutateState(fn func(*state.State) error) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	next, err := cloneState(s.st)
	if err != nil {
		return errStatus(http.StatusInternalServerError, "copy state: %v", err)
	}
	if err := fn(&next); err != nil {
		return err
	}
	if err := state.ValidateFolders(next, state.MaxFolders); err != nil {
		return err
	}
	if err := state.ValidateBrowsers(next, state.MaxBrowsers); err != nil {
		return err
	}
	if err := state.ValidateSites(next); err != nil {
		return err
	}
	if err := s.store.Save(next); err != nil {
		return errStatus(http.StatusInternalServerError, "save state: %v", err)
	}
	s.st = next
	return nil
}

// CoreRolledBack tells the server that the supervisor replaced a config that
// failed to start with the previous one: what runs is no longer s.applied, so
// the next save applies even an identical config.
func (s *Server) CoreRolledBack() {
	s.mu.Lock()
	s.applied = nil
	s.mu.Unlock()
}

// rollbackCore best-effort puts the previous config back after a failed save.
func (s *Server) rollbackCore(prev []byte) {
	switch {
	case prev == nil:
		s.core.Stop()
	case !equalCfg(s.applied, prev):
		if err := s.core.Apply(prev); err != nil {
			s.logf("rollback to previous config failed: %v", err)
			return
		}
	}
	s.applied = prev
}

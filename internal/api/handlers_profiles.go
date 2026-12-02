package api

import (
	"context"
	"fmt"
	"net/http"
	"time"

	"github.com/codecube01/porthole/internal/health"
	"github.com/codecube01/porthole/internal/links"
	"github.com/codecube01/porthole/internal/singbox"
	"github.com/codecube01/porthole/internal/snippets"
	"github.com/codecube01/porthole/internal/state"
)

type profileView struct {
	Name       string                       `json:"name"`
	Ports      []int                        `json:"ports"`
	Mode       string                       `json:"mode"`
	Nodes      []state.NodeRef              `json:"nodes"`
	ExpectedIP []string                     `json:"expected_ip"`
	NoProxy    []string                     `json:"no_proxy"`
	Launch     map[string]state.LaunchPrefs `json:"launch"`
	Status     health.Status                `json:"status"`
	Warnings   []string                     `json:"warnings"`
}

func (s *Server) viewProfile(st state.State, p state.Profile) profileView {
	_, warns := st.Effective(p)
	warns = append(state.PortWarnings(p, s.cfg.Ports, s.cfg.UIPort), warns...)
	v := profileView{Name: p.Name, Ports: p.Ports, Mode: p.Mode, Nodes: p.Nodes,
		ExpectedIP: p.ExpectedIP, NoProxy: p.NoProxy, Launch: p.Launch,
		Status: s.checker.Get(p.Name), Warnings: warns}
	if v.Ports == nil {
		v.Ports = []int{}
	}
	if v.Nodes == nil {
		v.Nodes = []state.NodeRef{}
	}
	if v.ExpectedIP == nil {
		v.ExpectedIP = []string{}
	}
	if v.NoProxy == nil {
		v.NoProxy = []string{}
	}
	if v.Launch == nil {
		v.Launch = map[string]state.LaunchPrefs{}
	}
	if v.Warnings == nil {
		v.Warnings = []string{}
	}
	return v
}

func findProfile(st state.State, name string) (state.Profile, bool) {
	for _, p := range st.Profiles {
		if p.Name == name {
			return p, true
		}
	}
	return state.Profile{}, false
}

func (s *Server) routesProfiles(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/profiles", func(w http.ResponseWriter, r *http.Request) {
		st := s.snapshot()
		out := []profileView{}
		for _, p := range st.Profiles {
			out = append(out, s.viewProfile(st, p))
		}
		writeJSON(w, http.StatusOK, out)
	})

	mux.HandleFunc("POST /api/profiles", func(w http.ResponseWriter, r *http.Request) {
		var p state.Profile
		if err := decode(w, r, &p); err != nil {
			s.writeErr(w, err)
			return
		}
		p.Cached = nil
		err := s.mutate(func(st *state.State) error {
			if _, dup := findProfile(*st, p.Name); dup {
				return fmt.Errorf("profile %q: duplicate name", p.Name)
			}
			if err := checkRefs(*st, p); err != nil {
				return err
			}
			st.Profiles = append(st.Profiles, p)
			return nil
		})
		if err == nil {
			s.recheck(p.Name)
		}
		s.respondProfile(w, p.Name, err)
	})

	mux.HandleFunc("PUT /api/profiles/{name}", func(w http.ResponseWriter, r *http.Request) {
		name := r.PathValue("name")
		var p state.Profile
		if err := decode(w, r, &p); err != nil {
			s.writeErr(w, err)
			return
		}
		if p.Name == "" {
			p.Name = name
		}
		if p.Name != name {
			s.writeErr(w, errStatus(http.StatusBadRequest, "renaming profiles is not supported"))
			return
		}
		p.Cached = nil
		err := s.mutate(func(st *state.State) error {
			for i := range st.Profiles {
				if st.Profiles[i].Name != name {
					continue
				}
				p.Cached = carryCache(st.Profiles[i], p.Nodes)
				if err := checkRefs(*st, p); err != nil {
					return err
				}
				if p.Launch == nil {
					p.Launch = st.Profiles[i].Launch
				}
				st.Profiles[i] = p
				return nil
			}
			return errStatus(http.StatusNotFound, "profile %q not found", name)
		})
		if err == nil {
			s.recheck(name)
		}
		s.respondProfile(w, name, err)
	})

	mux.HandleFunc("DELETE /api/profiles/{name}", func(w http.ResponseWriter, r *http.Request) {
		name := r.PathValue("name")
		err := s.mutate(func(st *state.State) error {
			for i := range st.Profiles {
				if st.Profiles[i].Name == name {
					st.Profiles = append(st.Profiles[:i], st.Profiles[i+1:]...)
					st.PruneFolders() // folders of this profile point nowhere now
					st.PruneBrowsers()
					st.PruneSites()
					return nil
				}
			}
			return errStatus(http.StatusNotFound, "profile %q not found", name)
		})
		if err != nil {
			s.writeErr(w, err)
			return
		}
		s.checker.Drop(name)
		writeJSON(w, http.StatusOK, map[string]any{"deleted": name})
	})

	mux.HandleFunc("POST /api/profiles/{name}/check", func(w http.ResponseWriter, r *http.Request) {
		name := r.PathValue("name")
		st := s.snapshot()
		if _, ok := findProfile(st, name); !ok {
			s.writeErr(w, errStatus(http.StatusNotFound, "profile %q not found", name))
			return
		}
		res := s.checker.CheckOne(r.Context(), st, name, s.core, singbox.Clash{Base: "http://" + singbox.ClashAddr})
		writeJSON(w, http.StatusOK, res)
	})

	mux.HandleFunc("GET /api/profiles/{name}/snippets", func(w http.ResponseWriter, r *http.Request) {
		p, ok := findProfile(s.snapshot(), r.PathValue("name"))
		if !ok || len(p.Ports) == 0 {
			s.writeErr(w, errStatus(http.StatusNotFound, "profile not found"))
			return
		}
		env := snippets.Env(p.Ports[0], p.NoProxy)
		writeJSON(w, http.StatusOK, map[string]string{
			"shell":       snippets.Shell(env),
			"claude_json": snippets.ClaudeJSON(env),
			"jvm":         snippets.JVM(p.Ports[0]),
			"gitconfig":   snippets.GitConfig(p.Ports[0]),
		})
	})

	mux.HandleFunc("GET /api/profiles/{name}/launch", func(w http.ResponseWriter, r *http.Request) {
		p, ok := findProfile(s.snapshot(), r.PathValue("name"))
		if !ok || len(p.Ports) == 0 {
			s.writeErr(w, errStatus(http.StatusNotFound, "profile not found"))
			return
		}
		browser, osName := r.URL.Query().Get("browser"), r.URL.Query().Get("os")
		if osName == "" {
			osName = "mac"
		}
		cmd, err := snippets.LaunchCommand(browser, osName, p.Name, p.Ports[0], p.Launch[browser])
		if err != nil {
			s.writeErr(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{"command": cmd})
	})

	mux.HandleFunc("PUT /api/profiles/{name}/launch", func(w http.ResponseWriter, r *http.Request) {
		name := r.PathValue("name")
		var body struct {
			Browser     string `json:"browser"`
			UserDataDir string `json:"user_data_dir"`
			ExtraArgs   string `json:"extra_args"`
		}
		if err := decode(w, r, &body); err != nil {
			s.writeErr(w, err)
			return
		}
		known := false
		for _, b := range snippets.Browsers {
			known = known || b.ID == body.Browser
		}
		if !known {
			s.writeErr(w, fmt.Errorf("unknown browser %q", body.Browser))
			return
		}
		err := s.mutate(func(st *state.State) error {
			for i := range st.Profiles {
				if st.Profiles[i].Name == name {
					if st.Profiles[i].Launch == nil {
						st.Profiles[i].Launch = map[string]state.LaunchPrefs{}
					}
					st.Profiles[i].Launch[body.Browser] = state.LaunchPrefs{UserDataDir: body.UserDataDir, ExtraArgs: body.ExtraArgs}
					return nil
				}
			}
			return errStatus(http.StatusNotFound, "profile %q not found", name)
		})
		s.respondProfile(w, name, err)
	})
}

// checkRefs makes sure every node a profile points at exists right now or,
// for a node that vanished from its source, is kept as a cached last-known
// version (p.Cached, same order as p.Nodes).
func checkRefs(st state.State, p state.Profile) error {
	for i, ref := range p.Nodes {
		if _, ok := st.Resolve(ref); !ok && (i >= len(p.Cached) || p.Cached[i].Server == "") {
			return fmt.Errorf("profile %q: nodes: node %q not found in source %q", p.Name, ref.Name, ref.SourceID)
		}
	}
	return nil
}

// Delays of recheck: Supervisor.Apply returns before sing-box binds the new
// inbound, so the first probe waits, and a "down" result is retried once.
// Package vars so tests can zero them.
var (
	recheckDelay = 1500 * time.Millisecond
	recheckRetry = 2 * time.Second
)

// recheck probes a just-saved profile in the background (outside s.mu) so
// its status is not stale until the next periodic pass.
func (s *Server) recheck(name string) {
	go func() {
		clash := singbox.Clash{Base: "http://" + singbox.ClashAddr}
		time.Sleep(recheckDelay)
		st := s.checker.Evaluate(context.Background(), s.snapshot(), name, s.core, clash)
		if st.State == "down" {
			time.Sleep(recheckRetry)
			st = s.checker.Evaluate(context.Background(), s.snapshot(), name, s.core, clash)
		}
		if _, ok := findProfile(s.snapshot(), name); !ok {
			s.checker.Drop(name) // deleted while we were probing
			return
		}
		s.checker.Set(name, st)
	}()
}

// carryCache returns the cached node versions of old for refs that are kept
// in nodes (by exact ref), aligned with nodes; new refs get no cache.
func carryCache(old state.Profile, nodes []state.NodeRef) []links.Node {
	out := make([]links.Node, len(nodes))
	for i, ref := range nodes {
		for j, o := range old.Nodes {
			if o == ref && j < len(old.Cached) {
				out[i] = old.Cached[j]
				break
			}
		}
	}
	return out
}

func (s *Server) respondProfile(w http.ResponseWriter, name string, err error) {
	if err != nil {
		s.writeErr(w, err)
		return
	}
	st := s.snapshot()
	p, _ := findProfile(st, name)
	writeJSON(w, http.StatusOK, s.viewProfile(st, p))
}

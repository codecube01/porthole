package cli

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"time"
)

// ProfileInfo is what the shell hook needs to know about a profile.
type ProfileInfo struct {
	Port    int      `json:"port"`
	NoProxy []string `json:"no_proxy"`
}

// ProfileView is the part of GET /api/profiles used by `porthole status`.
type ProfileView struct {
	Name    string   `json:"name"`
	Ports   []int    `json:"ports"`
	NoProxy []string `json:"no_proxy"`
	Status  struct {
		State string `json:"state"`
		IP    string `json:"ip"`
	} `json:"status"`
}

// Client talks to portholed. Zero fields take defaults (see NewClient).
type Client struct {
	BaseURL   string
	CachePath string
	Timeout   time.Duration
	// Kind is sent as X-Porthole-Client so the server can tell the shell hook
	// from other commands. Empty means "cli".
	Kind string
	// Dir and DirProfile, when set, report a linked project folder (absolute
	// path of the folder holding .porthole, and the profile it names) on the
	// API call, so the web page can list folders linked from the terminal.
	Dir, DirProfile string
}

// FolderView is one entry of GET /api/folders.
type FolderView struct {
	Path    string    `json:"path"`
	Profile string    `json:"profile"`
	SeenAt  time.Time `json:"seen_at"`
}

// NewClient builds a Client from the given environment map.
func NewClient(env map[string]string) Client {
	c := Client{BaseURL: env["PORTHOLE_URL"], Timeout: 300 * time.Millisecond}
	if c.BaseURL == "" {
		c.BaseURL = "http://127.0.0.1:2080"
	}
	switch {
	case env["XDG_CACHE_HOME"] != "":
		c.CachePath = filepath.Join(env["XDG_CACHE_HOME"], "porthole", "profiles.json")
	case env["HOME"] != "":
		c.CachePath = filepath.Join(env["HOME"], ".cache", "porthole", "profiles.json")
	}
	return c
}

// ConnError means portholed could not be reached at all (as opposed to
// answering with an error).
type ConnError struct{ Err error }

func (e ConnError) Error() string { return e.Err.Error() }
func (e ConnError) Unwrap() error { return e.Err }

// call sends one API request and decodes a 200 answer into out (if non-nil).
// A non-200 answer is an *APIError.
func (c Client) call(method, path string, out any) error {
	base := c.BaseURL
	if base == "" {
		base = "http://127.0.0.1:2080"
	}
	timeout := c.Timeout
	if timeout == 0 {
		timeout = 300 * time.Millisecond
	}
	// Proxy is nil on purpose: the shell has http_proxy set, and the call to
	// 127.0.0.1 must not go through it.
	hc := &http.Client{Timeout: timeout, Transport: &http.Transport{Proxy: nil}}
	req, err := http.NewRequest(method, base+path, nil)
	if err != nil {
		return ConnError{err}
	}
	kind := c.Kind
	if kind == "" {
		kind = "cli"
	}
	req.Header.Set("X-Porthole-Client", kind)
	if c.Dir != "" && c.DirProfile != "" {
		req.Header.Set("X-Porthole-Dir", (&url.URL{Path: c.Dir}).EscapedPath())
		req.Header.Set("X-Porthole-Profile", c.DirProfile)
	}
	if method != http.MethodGet {
		// portholed only takes writes from its own origin
		if u, err := url.Parse(base); err == nil {
			req.Header.Set("Origin", u.Scheme+"://"+u.Host)
		}
	}
	resp, err := hc.Do(req)
	if err != nil {
		return ConnError{err}
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		var body struct {
			Error string `json:"error"`
		}
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		json.Unmarshal(b, &body)
		return &APIError{Status: resp.StatusCode, Msg: fmt.Sprintf("%s %s: %s", method, path, resp.Status), Body: body.Error}
	}
	if out == nil {
		return nil
	}
	return json.NewDecoder(resp.Body).Decode(out)
}

// APIError is a non-200 answer from portholed.
type APIError struct {
	Status int
	Msg    string
	Body   string // the "error" field, if any
}

func (e *APIError) Error() string {
	if e.Body != "" {
		return e.Msg + " (" + e.Body + ")"
	}
	return e.Msg
}

// List fetches the raw profile list from the API (no cache involved).
func (c Client) List() ([]ProfileView, error) {
	var list []ProfileView
	if err := c.call(http.MethodGet, "/api/profiles", &list); err != nil {
		return nil, err
	}
	return list, nil
}

// Folders lists the project folders portholed knows of, newest first.
func (c Client) Folders() ([]FolderView, error) {
	var list []FolderView
	if err := c.call(http.MethodGet, "/api/folders", &list); err != nil {
		return nil, err
	}
	return list, nil
}

// ForgetFolder asks portholed to drop a folder from its list. found is false
// when it wasn't listed.
func (c Client) ForgetFolder(dir string) (found bool, err error) {
	err = c.call(http.MethodDelete, "/api/folders?path="+url.QueryEscape(dir), nil)
	if ae, ok := err.(*APIError); ok && ae.Status == http.StatusNotFound {
		return false, nil
	}
	return err == nil, err
}

// Profiles returns name -> info. A successful API call rewrites the cache; on
// failure the cache is used; without a cache the error is returned.
func (c Client) Profiles() (map[string]ProfileInfo, error) {
	list, err := c.List()
	if err != nil {
		m, cerr := c.readCache()
		if cerr != nil {
			return nil, err
		}
		return m, nil
	}
	m := map[string]ProfileInfo{}
	for _, p := range list {
		if len(p.Ports) == 0 {
			continue
		}
		m[p.Name] = ProfileInfo{Port: p.Ports[0], NoProxy: p.NoProxy}
	}
	c.writeCache(m) // best effort
	return m, nil
}

func (c Client) readCache() (map[string]ProfileInfo, error) {
	if c.CachePath == "" {
		return nil, fmt.Errorf("no cache path")
	}
	b, err := os.ReadFile(c.CachePath)
	if err != nil {
		return nil, err
	}
	m := map[string]ProfileInfo{}
	if err := json.Unmarshal(b, &m); err != nil {
		return nil, err
	}
	return m, nil
}

func (c Client) writeCache(m map[string]ProfileInfo) {
	if c.CachePath == "" {
		return
	}
	b, err := json.Marshal(m)
	if err != nil {
		return
	}
	dir := filepath.Dir(c.CachePath)
	if os.MkdirAll(dir, 0o700) != nil {
		return
	}
	f, err := os.CreateTemp(dir, ".profiles-*.tmp")
	if err != nil {
		return
	}
	defer os.Remove(f.Name())
	if err := f.Chmod(0o600); err != nil {
		f.Close()
		return
	}
	if _, err := f.Write(b); err != nil {
		f.Close()
		return
	}
	if f.Close() != nil {
		return
	}
	os.Rename(f.Name(), c.CachePath)
}

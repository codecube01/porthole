// Package redact scrubs secrets and UUIDs from log lines.
package redact

import (
	"encoding/json"
	"net/url"
	"regexp"
	"sort"
	"strings"
	"sync"

	"github.com/codecube01/porthole/internal/state"
)

const minSecretLen = 4

var uuidRe = regexp.MustCompile(`(?i)\b[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}\b`)

// Redactor masks known secrets (exact strings) and any UUID.
type Redactor struct {
	mu      sync.RWMutex
	secrets []string // longest first
}

func New() *Redactor { return &Redactor{} }

// SetSecrets replaces the secret set. Strings shorter than 4 chars are ignored.
func (r *Redactor) SetSecrets(s []string) {
	seen := map[string]bool{}
	var out []string
	for _, x := range s {
		if len(x) >= minSecretLen && !seen[x] {
			seen[x] = true
			out = append(out, x)
		}
	}
	sort.Slice(out, func(i, j int) bool { return len(out[i]) > len(out[j]) })
	r.mu.Lock()
	r.secrets = out
	r.mu.Unlock()
}

// String masks secrets with "***" and UUIDs with "<uuid>".
func (r *Redactor) String(s string) string {
	if r == nil {
		return uuidRe.ReplaceAllString(s, "<uuid>")
	}
	r.mu.RLock()
	secrets := r.secrets
	r.mu.RUnlock()
	for _, sec := range secrets {
		s = strings.ReplaceAll(s, sec, "***")
	}
	return uuidRe.ReplaceAllString(s, "<uuid>")
}

var secretKeys = map[string]bool{
	"uuid": true, "password": true, "private_key": true,
	"pre_shared_key": true, "public_key": true, "short_id": true,
}

// SecretsOf collects everything that must never appear in logs.
func SecretsOf(st state.State) []string {
	var out []string
	add := func(s string) {
		if len(s) >= minSecretLen {
			out = append(out, s)
		}
	}
	walk := func(raw json.RawMessage) {
		if len(raw) == 0 {
			return
		}
		var v any
		if json.Unmarshal(raw, &v) == nil {
			collect(v, add)
		}
	}
	for _, s := range st.Sources {
		add(s.Raw)
		for _, line := range strings.Split(s.Raw, "\n") {
			add(strings.TrimSpace(line))
		}
		if s.Kind == "subscription" {
			if u, err := url.Parse(strings.TrimSpace(s.Raw)); err == nil && u.Path != "/" {
				add(u.Path)
			}
		}
		for _, n := range s.Nodes {
			walk(n.Outbound)
		}
	}
	for _, p := range st.Profiles {
		for _, n := range p.Cached {
			walk(n.Outbound)
		}
	}
	return out
}

func collect(v any, add func(string)) {
	switch x := v.(type) {
	case map[string]any:
		for k, val := range x {
			if str, ok := val.(string); ok && secretKeys[k] {
				add(str)
				continue
			}
			collect(val, add)
		}
	case []any:
		for _, e := range x {
			collect(e, add)
		}
	}
}

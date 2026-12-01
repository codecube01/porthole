package state

import (
	"fmt"

	"github.com/codecube01/porthole/internal/links"
)

// Resolve finds the node a reference points at in the current source data.
func (st State) Resolve(ref NodeRef) (links.Node, bool) {
	for _, s := range st.Sources {
		if s.ID != ref.SourceID {
			continue
		}
		hasAddr := ref.Server != "" || ref.Port != 0
		addrMatch := func(n links.Node) bool { return n.Server == ref.Server && n.Port == ref.Port }
		var byName []links.Node
		for _, n := range s.Nodes {
			if ref.Name == "" {
				if hasAddr && addrMatch(n) {
					return n, true
				}
			} else if n.Name == ref.Name {
				byName = append(byName, n)
			}
		}
		if len(byName) == 0 {
			return links.Node{}, false
		}
		if hasAddr {
			for _, n := range byName {
				if addrMatch(n) {
					return n, true
				}
			}
			if len(byName) > 1 {
				return links.Node{}, false
			}
		}
		return byName[0], true
	}
	return links.Node{}, false
}

// RefreshCache updates Cached[i] of every profile from the freshly resolved
// node; refs that no longer resolve keep their previous cache entry.
func (st *State) RefreshCache() {
	for i := range st.Profiles {
		p := &st.Profiles[i]
		cached := make([]links.Node, len(p.Nodes))
		for j, ref := range p.Nodes {
			if n, ok := st.Resolve(ref); ok {
				cached[j] = n
			} else if j < len(p.Cached) {
				cached[j] = p.Cached[j]
			}
		}
		p.Cached = cached
	}
}

// Effective returns the nodes to generate config from: fresh when the ref
// resolves, otherwise the cached version with a warning. Refs with neither are
// skipped with a warning.
func (st State) Effective(p Profile) ([]links.Node, []string) {
	var out []links.Node
	var warns []string
	for i, ref := range p.Nodes {
		if n, ok := st.Resolve(ref); ok {
			out = append(out, n)
			continue
		}
		label := ref.Name
		if label == "" {
			label = fmt.Sprintf("%s:%d", ref.Server, ref.Port)
		}
		src := st.sourceName(ref.SourceID)
		if i < len(p.Cached) && p.Cached[i].Server != "" {
			out = append(out, p.Cached[i])
			warns = append(warns, fmt.Sprintf("node %q missing from source %q", label, src))
		} else {
			warns = append(warns, fmt.Sprintf("node %q missing from source %q and not cached; skipped", label, src))
		}
	}
	return out, warns
}

func (st State) sourceName(id string) string {
	for _, s := range st.Sources {
		if s.ID == id {
			if s.Name != "" {
				return s.Name
			}
			return s.ID
		}
	}
	return id
}

// ProfilesUsingSource lists names of profiles that reference the source.
func (st State) ProfilesUsingSource(id string) []string {
	var out []string
	for _, p := range st.Profiles {
		for _, r := range p.Nodes {
			if r.SourceID == id {
				out = append(out, p.Name)
				break
			}
		}
	}
	return out
}

// Package singbox turns the persisted porthole state into a sing-box config.
package singbox

import (
	"encoding/json"
	"fmt"
	"slices"

	"github.com/codecube01/porthole/internal/state"
)

// ClashAddr is where sing-box exposes its clash_api (used for health/selection).
const ClashAddr = "127.0.0.1:9090"

// InboundTag names the mixed inbound of a profile port.
func InboundTag(profile string, port int) string { return fmt.Sprintf("in-%s-%d", profile, port) }

// NodeTag names the i-th effective node of a profile.
func NodeTag(profile string, i int) string { return fmt.Sprintf("n-%s-%d", profile, i) }

// GroupTag names the urltest group of an auto-mode profile.
func GroupTag(profile string) string { return "p-" + profile }

type obj = map[string]any

type config struct {
	Log          obj   `json:"log"`
	Inbounds     []obj `json:"inbounds,omitempty"`
	Outbounds    []obj `json:"outbounds"`
	Endpoints    []obj `json:"endpoints,omitempty"`
	Route        route `json:"route"`
	Experimental obj   `json:"experimental"`
}

type route struct {
	Rules []obj  `json:"rules,omitempty"`
	Final string `json:"final"`
}

// NodeTags maps each profile to the outbound tags of its effective nodes, in
// st.Effective order (index i is node i). A node is normally NodeTag(profile, i),
// but identical WireGuard endpoints are emitted once and shared: the second
// profile gets the first one's tag. Two endpoints with one private key look to
// the server like a single peer roaming between source ports, and both break.
func NodeTags(st state.State) map[string][]string {
	tags := map[string][]string{}
	endpoints := map[string]string{} // outbound JSON -> tag
	for _, p := range st.Profiles {
		nodes, _ := st.Effective(p)
		for i, n := range nodes {
			tag := NodeTag(p.Name, i)
			if n.IsEndpoint {
				if t, ok := endpoints[string(n.Outbound)]; ok {
					tag = t
				} else {
					endpoints[string(n.Outbound)] = tag
				}
			}
			tags[p.Name] = append(tags[p.Name], tag)
		}
	}
	return tags
}

// Generate renders a deterministic, indented sing-box config. Profiles with no
// effective nodes are skipped entirely (no inbound, no rule).
func Generate(st state.State) ([]byte, error) {
	cfg := config{
		Log:          obj{"level": "warn"},
		Outbounds:    []obj{{"type": "direct", "tag": "direct"}},
		Route:        route{Final: "direct"},
		Experimental: obj{"clash_api": obj{"external_controller": ClashAddr}},
	}
	allTags := NodeTags(st)
	emitted := map[string]bool{}
	for _, p := range st.Profiles {
		nodes, _ := st.Effective(p)
		if len(nodes) == 0 {
			continue
		}
		var nodeTags []string
		for i, n := range nodes {
			tag := allTags[p.Name][i]
			if !slices.Contains(nodeTags, tag) {
				nodeTags = append(nodeTags, tag)
			}
			if emitted[tag] {
				continue
			}
			emitted[tag] = true
			var m obj
			if err := json.Unmarshal(n.Outbound, &m); err != nil {
				return nil, fmt.Errorf("profile %q node %d: %w", p.Name, i, err)
			}
			m["tag"] = tag
			if n.IsEndpoint {
				cfg.Endpoints = append(cfg.Endpoints, m)
			} else {
				cfg.Outbounds = append(cfg.Outbounds, m)
			}
		}
		target := nodeTags[0]
		if p.Mode == "auto" {
			target = GroupTag(p.Name)
			cfg.Outbounds = append(cfg.Outbounds, obj{"type": "urltest", "tag": target, "outbounds": nodeTags})
		}
		var inTags []string
		for _, port := range p.Ports {
			tag := InboundTag(p.Name, port)
			inTags = append(inTags, tag)
			cfg.Inbounds = append(cfg.Inbounds, obj{"type": "mixed", "tag": tag, "listen": "0.0.0.0", "listen_port": port})
		}
		if len(inTags) == 0 {
			continue
		}
		cfg.Route.Rules = append(cfg.Route.Rules, obj{"inbound": inTags, "action": "route", "outbound": target})
	}
	b, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return nil, err
	}
	return append(b, '\n'), nil
}

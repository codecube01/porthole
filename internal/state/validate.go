package state

import (
	"fmt"
	"net/netip"
	"regexp"
	"strconv"
	"strings"
)

var slugRe = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,30}$`)

// PortRange is an inclusive range of proxy ports.
type PortRange struct{ From, To int }

// ParsePortRange parses "1080-1099".
func ParsePortRange(s string) (PortRange, error) {
	a, b, ok := strings.Cut(strings.TrimSpace(s), "-")
	if !ok {
		return PortRange{}, fmt.Errorf("port range %q: want FROM-TO", s)
	}
	from, e1 := strconv.Atoi(a)
	to, e2 := strconv.Atoi(b)
	if e1 != nil || e2 != nil || from < 1 || to > 65535 || from > to {
		return PortRange{}, fmt.Errorf("port range %q: want FROM-TO within 1-65535", s)
	}
	return PortRange{from, to}, nil
}

// ClashPort is the port of sing-box's internal clash_api (see singbox.ClashAddr).
const ClashPort = 9090

// Validate checks the state for consistency. Errors name the profile and field.
//
// Structural checks (names, port collisions between profiles, modes, refs) are
// global. Placement checks (published range, UI port, clash_api port) only
// apply to ports a profile did not already have in prev, so a pre-existing
// violation (e.g. after PORTHOLE_PORT_RANGE changed) never blocks unrelated
// writes; PortWarnings surfaces such profiles instead.
func Validate(st, prev State, pr PortRange, uiPort int) error {
	had := map[string]map[int]bool{}
	for _, p := range prev.Profiles {
		had[p.Name] = map[int]bool{}
		for _, port := range p.Ports {
			had[p.Name][port] = true
		}
	}
	sources := map[string]bool{}
	for _, s := range st.Sources {
		sources[s.ID] = true
	}
	names := map[string]bool{}
	ports := map[int]string{}
	for _, p := range st.Profiles {
		if !slugRe.MatchString(p.Name) {
			return fmt.Errorf("profile %q: name must match %s", p.Name, slugRe)
		}
		if names[p.Name] {
			return fmt.Errorf("profile %q: duplicate name", p.Name)
		}
		names[p.Name] = true
		if len(p.Ports) == 0 {
			return fmt.Errorf("profile %q: ports: at least one port required", p.Name)
		}
		for _, port := range p.Ports {
			if !had[p.Name][port] {
				if port == ClashPort {
					return fmt.Errorf("profile %q: ports: %d is reserved for the internal clash_api", p.Name, port)
				}
				if port < pr.From || port > pr.To {
					return fmt.Errorf("profile %q: ports: %d outside %d-%d", p.Name, port, pr.From, pr.To)
				}
				if port == uiPort {
					return fmt.Errorf("profile %q: ports: %d is the UI port", p.Name, port)
				}
			}
			if other, dup := ports[port]; dup {
				return fmt.Errorf("profile %q: ports: %d already used by profile %q", p.Name, port, other)
			}
			ports[port] = p.Name
		}
		switch p.Mode {
		case "node":
			if len(p.Nodes) != 1 {
				return fmt.Errorf("profile %q: nodes: mode node needs exactly 1 node, got %d", p.Name, len(p.Nodes))
			}
		case "auto":
			if len(p.Nodes) == 0 {
				return fmt.Errorf("profile %q: nodes: mode auto needs at least 1 node", p.Name)
			}
		default:
			return fmt.Errorf("profile %q: mode: %q is not node or auto", p.Name, p.Mode)
		}
		for _, r := range p.Nodes {
			if !sources[r.SourceID] {
				return fmt.Errorf("profile %q: nodes: source %q does not exist", p.Name, r.SourceID)
			}
		}
		for _, v := range p.ExpectedIP {
			if !validIPOrCIDR(strings.TrimSpace(v)) {
				return fmt.Errorf("profile %q: expected_ip: %q is not an IP or CIDR", p.Name, v)
			}
		}
	}
	return nil
}

// PortWarnings describes ports of a stored profile that the current
// configuration cannot serve (they were valid when saved).
func PortWarnings(p Profile, pr PortRange, uiPort int) []string {
	var out []string
	for _, port := range p.Ports {
		switch {
		case port == ClashPort:
			out = append(out, fmt.Sprintf("port %d is reserved for the internal clash_api", port))
		case port < pr.From || port > pr.To:
			out = append(out, fmt.Sprintf("port %d is outside the published range %d-%d", port, pr.From, pr.To))
		case port == uiPort:
			out = append(out, fmt.Sprintf("port %d is the UI port", port))
		}
	}
	return out
}

func validIPOrCIDR(s string) bool {
	if _, err := netip.ParseAddr(s); err == nil {
		return true
	}
	_, err := netip.ParsePrefix(s)
	return err == nil
}

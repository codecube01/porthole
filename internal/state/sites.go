package state

import (
	"errors"
	"fmt"
	"net"
	"net/url"
	"strings"

	"golang.org/x/net/idna"
	"golang.org/x/net/publicsuffix"
)

// Site binds a domain (and all its subdomains) to a profile in the PAC file.
type Site struct {
	Domain  string `json:"domain"`
	Profile string `json:"profile"`
}

// MaxSites caps the site rules.
const MaxSites = 500

// BySites is the browser binding profile for "follow the Sites rules" (the
// PAC file). It is not a valid profile slug, so it never names a profile.
const BySites = "@sites"

// NormalizeSite turns user input (a domain, a pattern like *.example.com or a
// pasted URL) into the stored form: a lower-case ASCII domain name of at least
// two labels that is not an IP address or a bare public suffix.
func NormalizeSite(raw string) (string, error) {
	s := strings.TrimSpace(raw)
	if strings.Contains(s, "://") {
		u, err := url.Parse(s)
		if err != nil {
			return "", errors.New("not a domain or URL")
		}
		s = u.Host
	} else if i := strings.IndexAny(s, "/?#"); i >= 0 {
		s = s[:i]
	}
	if strings.HasPrefix(s, "[") {
		return "", errors.New("an IP address, not a domain")
	}
	if h, _, err := net.SplitHostPort(s); err == nil {
		s = h
	}
	s = strings.TrimSuffix(strings.ToLower(s), ".")
	s = strings.TrimPrefix(s, "*.")
	s = strings.TrimPrefix(s, ".")
	if s == "" {
		return "", errors.New("empty")
	}
	if net.ParseIP(s) != nil {
		return "", errors.New("an IP address, not a domain")
	}
	a, err := idna.Lookup.ToASCII(s)
	if err != nil {
		return "", errors.New("not a valid domain name")
	}
	if err := checkDNSName(a); err != nil {
		return "", err
	}
	if !strings.Contains(a, ".") {
		return "", errors.New("needs at least two labels, like example.com")
	}
	// ICANN suffixes only (com, co.uk): private PSL entries like github.io or
	// cloudfront.net are what people want to route as a whole.
	if ps, icann := publicsuffix.PublicSuffix(a); icann && ps == a {
		return "", errors.New("a public suffix, not a site")
	}
	return a, nil
}

func checkDNSName(d string) error {
	if len(d) > 253 {
		return errors.New("longer than 253 characters")
	}
	for _, l := range strings.Split(d, ".") {
		if l == "" || len(l) > 63 {
			return errors.New("each label must be 1-63 characters")
		}
		if l[0] == '-' || l[len(l)-1] == '-' {
			return errors.New("a label may not start or end with '-'")
		}
		for i := 0; i < len(l); i++ {
			c := l[i]
			if !(c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || c == '-') {
				return errors.New("only letters, digits and '-' are allowed")
			}
		}
	}
	return nil
}

// ValidateSites checks the site rules: normalized unique domains on existing
// profiles, a default that is direct ("") or an existing profile, at most MaxSites.
func ValidateSites(st State) error {
	if len(st.Sites) > MaxSites {
		return fmt.Errorf("sites: %d rules, at most %d", len(st.Sites), MaxSites)
	}
	seen := map[string]bool{}
	for _, s := range st.Sites {
		// Stored rows are checked for what stays true across versions (a
		// lower-case DNS name); full normalization runs on input (PUT), so a
		// public suffix list or IDNA update can never make old rows block saves.
		if err := checkDNSName(s.Domain); err != nil || !strings.Contains(s.Domain, ".") {
			return fmt.Errorf("site %q: not a domain name", s.Domain)
		}
		if seen[s.Domain] {
			return fmt.Errorf("site %q: listed twice", s.Domain)
		}
		seen[s.Domain] = true
		if !st.hasProfile(s.Profile) {
			return fmt.Errorf("site %q: unknown tunnel %q", s.Domain, s.Profile)
		}
	}
	if st.SitesDefault != "" && !st.hasProfile(st.SitesDefault) {
		return fmt.Errorf("sites default: unknown tunnel %q", st.SitesDefault)
	}
	return nil
}

// PruneSites drops rules whose profile no longer exists and resets the
// default to direct if its profile is gone.
func (st *State) PruneSites() {
	out := st.Sites[:0]
	for _, s := range st.Sites {
		if st.hasProfile(s.Profile) {
			out = append(out, s)
		}
	}
	st.Sites = out
	if st.SitesDefault != "" && !st.hasProfile(st.SitesDefault) {
		st.SitesDefault = ""
	}
}

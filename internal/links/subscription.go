package links

import (
	"bytes"
	"fmt"
	"strings"
)

var linkPrefixes = []string{"vless://", "hysteria2://", "hy2://", "trojan://", "ss://", "vmess://", "tuic://"}

// DecodeSubscription returns the proxy URIs of a subscription body, which is
// either a plain list of URIs or the same list base64-encoded.
func DecodeSubscription(body []byte) ([]string, error) {
	body = stripBOM(body)
	if out := extractLinks(string(body)); len(out) > 0 {
		return out, nil
	}
	compact := strings.Join(strings.Fields(string(body)), "")
	if compact != "" {
		if dec, err := decodeBase64(compact); err == nil {
			if out := extractLinks(string(stripBOM(dec))); len(out) > 0 {
				return out, nil
			}
		}
	}
	return nil, fmt.Errorf("no links found in subscription body")
}

// stripBOM drops a leading UTF-8 byte order mark (some panels emit one).
func stripBOM(b []byte) []byte { return bytes.TrimPrefix(b, []byte("\xef\xbb\xbf")) }

func extractLinks(s string) []string {
	var out []string
	for _, line := range strings.Split(s, "\n") {
		line = strings.TrimSpace(line)
		low := strings.ToLower(line)
		for _, p := range linkPrefixes {
			if strings.HasPrefix(low, p) {
				out = append(out, line)
				break
			}
		}
	}
	return out
}

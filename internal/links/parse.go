// Package links parses proxy share links, WireGuard configs and subscription
// bodies into sing-box outbound (or endpoint) JSON.
package links

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net"
	"net/url"
	"strconv"
	"strings"
)

// Node is one parsed proxy exit.
type Node struct {
	Name       string // from the #fragment, URL-decoded; "" if absent
	Protocol   string // vless|hysteria2|trojan|shadowsocks|vmess|tuic|wireguard
	Server     string
	Port       int
	Outbound   json.RawMessage // sing-box outbound/endpoint JSON WITHOUT the "tag" field
	IsEndpoint bool            // true only for wireguard
}

type obj = map[string]any

// ParseAny parses a single link, several links (one per line) or a WireGuard
// config. It does not handle subscriptions (see DecodeSubscription).
func ParseAny(raw string) ([]Node, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, fmt.Errorf("empty input")
	}
	if strings.Contains(raw, "[Interface]") {
		n, err := ParseWireGuard(raw)
		if err != nil {
			return nil, err
		}
		return []Node{n}, nil
	}
	var nodes []Node
	for _, line := range strings.Split(raw, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		n, err := ParseLink(line)
		if err != nil {
			return nil, err
		}
		nodes = append(nodes, n)
	}
	return nodes, nil
}

// ParseLink parses one proxy URI.
func ParseLink(uri string) (Node, error) {
	uri = strings.TrimSpace(uri)
	i := strings.Index(uri, "://")
	if i < 0 {
		return Node{}, fmt.Errorf("not a proxy link: missing scheme")
	}
	scheme := strings.ToLower(uri[:i])
	switch scheme {
	case "vless":
		return parseVLESS(uri)
	case "hysteria2", "hy2":
		return parseHysteria2(uri)
	case "trojan":
		return parseTrojan(uri)
	case "ss":
		return parseShadowsocks(uri)
	case "vmess":
		return parseVMess(uri)
	case "tuic":
		return parseTUIC(uri)
	case "vpn":
		// Amnezia's packed client config; usually AmneziaWG, which sing-box lacks.
		return Node{}, fmt.Errorf("amnezia vpn:// keys are not supported")
	}
	return Node{}, fmt.Errorf("unsupported scheme %q", scheme)
}

// parseURL parses a link and extracts host and port, failing when the port is missing.
func parseURL(uri string) (*url.URL, string, int, url.Values, error) {
	u, err := url.Parse(uri)
	if err != nil {
		return nil, "", 0, nil, fmt.Errorf("bad link: %w", cleanURLErr(err))
	}
	host, port, err := hostPort(u.Hostname(), u.Port())
	if err != nil {
		return nil, "", 0, nil, err
	}
	return u, host, port, u.Query(), nil
}

// cleanURLErr drops the URL (it may contain secrets) from *url.Error.
func cleanURLErr(err error) error {
	if ue, ok := err.(*url.Error); ok {
		return ue.Err
	}
	return err
}

func hostPort(host, portStr string) (string, int, error) {
	if host == "" {
		return "", 0, fmt.Errorf("missing server host")
	}
	if portStr == "" {
		return "", 0, fmt.Errorf("missing port")
	}
	port, err := strconv.Atoi(portStr)
	if err != nil || port < 1 || port > 65535 {
		return "", 0, fmt.Errorf("invalid port %q", portStr)
	}
	return host, port, nil
}

func newNode(proto, name, host string, port int, o obj) (Node, error) {
	o["server"] = host
	o["server_port"] = port
	b, err := json.Marshal(o)
	if err != nil {
		return Node{}, err
	}
	return Node{Name: name, Protocol: proto, Server: host, Port: port, Outbound: b}, nil
}

func flag(v string) bool {
	switch strings.ToLower(v) {
	case "1", "true", "yes":
		return true
	}
	return false
}

func firstNonEmpty(vs ...string) string {
	for _, v := range vs {
		if v != "" {
			return v
		}
	}
	return ""
}

func splitList(s string) []string {
	var out []string
	for _, p := range strings.Split(s, ",") {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

// tlsFromQuery builds the sing-box tls object; sni falls back to the server host.
func tlsFromQuery(q url.Values, host string) obj {
	t := obj{"enabled": true, "server_name": firstNonEmpty(q.Get("sni"), q.Get("peer"), host)}
	if flag(firstNonEmpty(q.Get("insecure"), q.Get("allowInsecure"), q.Get("allow_insecure"))) {
		t["insecure"] = true
	}
	if alpn := splitList(q.Get("alpn")); len(alpn) > 0 {
		t["alpn"] = alpn
	}
	return t
}

// transportFrom builds a sing-box V2Ray transport; nil means plain TCP.
func transportFrom(kind, host, path, service string) (obj, error) {
	switch strings.ToLower(kind) {
	case "", "tcp", "none":
		return nil, nil
	case "ws":
		t := obj{"type": "ws"}
		if path != "" {
			t["path"] = path
		}
		if host != "" {
			t["headers"] = obj{"Host": host}
		}
		return t, nil
	case "grpc":
		t := obj{"type": "grpc"}
		if service != "" {
			t["service_name"] = service
		}
		return t, nil
	case "httpupgrade":
		t := obj{"type": "httpupgrade"}
		if path != "" {
			t["path"] = path
		}
		if host != "" {
			t["host"] = host
		}
		return t, nil
	case "http", "h2":
		t := obj{"type": "http"}
		if path != "" {
			t["path"] = path
		}
		if host != "" {
			t["host"] = splitList(host)
		}
		return t, nil
	}
	return nil, fmt.Errorf("unsupported transport %q", kind)
}

func parseVLESS(uri string) (Node, error) {
	u, host, port, q, err := parseURL(uri)
	if err != nil {
		return Node{}, err
	}
	uuid := u.User.Username()
	if uuid == "" {
		return Node{}, fmt.Errorf("missing uuid")
	}
	o := obj{"type": "vless", "uuid": uuid}
	if f := q.Get("flow"); f != "" {
		o["flow"] = f
	}
	tr, err := transportFrom(q.Get("type"), q.Get("host"), q.Get("path"), q.Get("serviceName"))
	if err != nil {
		return Node{}, err
	}
	if tr != nil {
		o["transport"] = tr
	}
	switch sec := strings.ToLower(q.Get("security")); sec {
	case "", "none":
	case "tls", "reality":
		t := tlsFromQuery(q, host)
		fp := q.Get("fp")
		if sec == "reality" {
			pbk := q.Get("pbk")
			if pbk == "" {
				return Node{}, fmt.Errorf("reality requires pbk (public key)")
			}
			t["reality"] = obj{"enabled": true, "public_key": pbk, "short_id": q.Get("sid")}
			fp = firstNonEmpty(fp, "chrome") // sing-box requires uTLS for reality
		}
		if fp != "" {
			t["utls"] = obj{"enabled": true, "fingerprint": fp}
		}
		o["tls"] = t
	default:
		return Node{}, fmt.Errorf("unsupported security %q", sec)
	}
	return newNode("vless", u.Fragment, host, port, o)
}

func parseHysteria2(uri string) (Node, error) {
	u, host, port, q, err := parseURL(uri)
	if err != nil {
		return Node{}, err
	}
	pass := u.User.Username()
	if p, ok := u.User.Password(); ok {
		pass += ":" + p
	}
	if pass == "" {
		return Node{}, fmt.Errorf("missing password")
	}
	o := obj{"type": "hysteria2", "password": pass, "tls": tlsFromQuery(q, host)}
	if ob := q.Get("obfs"); ob != "" {
		o["obfs"] = obj{"type": ob, "password": q.Get("obfs-password")}
	}
	return newNode("hysteria2", u.Fragment, host, port, o)
}

func parseTrojan(uri string) (Node, error) {
	u, host, port, q, err := parseURL(uri)
	if err != nil {
		return Node{}, err
	}
	pass := u.User.Username()
	if p, ok := u.User.Password(); ok {
		pass += ":" + p
	}
	if pass == "" {
		return Node{}, fmt.Errorf("missing password")
	}
	o := obj{"type": "trojan", "password": pass, "tls": tlsFromQuery(q, host)}
	tr, err := transportFrom(q.Get("type"), q.Get("host"), q.Get("path"), q.Get("serviceName"))
	if err != nil {
		return Node{}, err
	}
	if tr != nil {
		o["transport"] = tr
	}
	return newNode("trojan", u.Fragment, host, port, o)
}

func parseTUIC(uri string) (Node, error) {
	u, host, port, q, err := parseURL(uri)
	if err != nil {
		return Node{}, err
	}
	pass, _ := u.User.Password()
	if u.User.Username() == "" {
		return Node{}, fmt.Errorf("missing uuid")
	}
	o := obj{"type": "tuic", "uuid": u.User.Username(), "tls": tlsFromQuery(q, host)}
	if pass != "" {
		o["password"] = pass
	}
	if cc := q.Get("congestion_control"); cc != "" {
		o["congestion_control"] = cc
	}
	if m := q.Get("udp_relay_mode"); m != "" {
		o["udp_relay_mode"] = m
	}
	return newNode("tuic", u.Fragment, host, port, o)
}

func parseShadowsocks(uri string) (Node, error) {
	rest := uri[len("ss://"):]
	name := ""
	if i := strings.Index(rest, "#"); i >= 0 {
		name, _ = url.PathUnescape(rest[i+1:])
		rest = rest[:i]
	}
	var plugin, pluginOpts string
	if i := strings.Index(rest, "?"); i >= 0 {
		q, _ := url.ParseQuery(rest[i+1:])
		rest = rest[:i]
		if v := q.Get("plugin"); v != "" {
			var err error
			if plugin, pluginOpts, err = ssPlugin(v); err != nil {
				return Node{}, err
			}
		}
	}
	rest = strings.TrimSuffix(rest, "/")
	var userinfo, hostport string
	if i := strings.LastIndex(rest, "@"); i >= 0 {
		userinfo, hostport = rest[:i], rest[i+1:]
		if !strings.Contains(userinfo, ":") {
			dec, err := decodeBase64(userinfo)
			if err != nil {
				return Node{}, fmt.Errorf("shadowsocks userinfo is not valid base64")
			}
			userinfo = string(dec)
		} else if un, err := url.PathUnescape(userinfo); err == nil {
			userinfo = un
		}
	} else {
		dec, err := decodeBase64(rest)
		if err != nil {
			return Node{}, fmt.Errorf("shadowsocks link is not valid base64")
		}
		i := strings.LastIndex(string(dec), "@")
		if i < 0 {
			return Node{}, fmt.Errorf("shadowsocks link has no host")
		}
		userinfo, hostport = string(dec)[:i], string(dec)[i+1:]
	}
	method, pass, ok := strings.Cut(userinfo, ":")
	if !ok || method == "" {
		return Node{}, fmt.Errorf("shadowsocks userinfo must be method:password")
	}
	h, p, err := net.SplitHostPort(hostport)
	if err != nil {
		return Node{}, fmt.Errorf("missing port")
	}
	host, port, err := hostPort(h, p)
	if err != nil {
		return Node{}, err
	}
	o := obj{"type": "shadowsocks", "method": method, "password": pass}
	if plugin != "" {
		o["plugin"], o["plugin_opts"] = plugin, pluginOpts
	}
	return newNode("shadowsocks", name, host, port, o)
}

// ssPlugin maps a SIP002 plugin value ("name;opt=v;…") to the plugins sing-box
// runs itself; any other plugin would need an external binary, so it is refused.
func ssPlugin(v string) (name, opts string, err error) {
	name, opts, _ = strings.Cut(v, ";")
	switch name {
	case "obfs-local", "simple-obfs":
		return "obfs-local", opts, nil
	case "v2ray-plugin":
		return "v2ray-plugin", opts, nil
	}
	return "", "", fmt.Errorf("shadowsocks plugin %q is not supported (only obfs-local and v2ray-plugin)", name)
}

func parseVMess(uri string) (Node, error) {
	dec, err := decodeBase64(strings.TrimSpace(uri[len("vmess://"):]))
	if err != nil {
		return Node{}, fmt.Errorf("vmess link is not valid base64")
	}
	var j map[string]any
	if err := json.Unmarshal(dec, &j); err != nil {
		return Node{}, fmt.Errorf("vmess link is not valid JSON")
	}
	str := func(k string) string {
		switch v := j[k].(type) {
		case string:
			return v
		case float64:
			return strconv.FormatFloat(v, 'f', -1, 64)
		}
		return ""
	}
	host, port, err := hostPort(str("add"), str("port"))
	if err != nil {
		return Node{}, err
	}
	if str("id") == "" {
		return Node{}, fmt.Errorf("missing uuid")
	}
	if ht := str("type"); ht != "" && ht != "none" && (str("net") == "" || str("net") == "tcp") {
		return Node{}, fmt.Errorf("vmess header type %q is not supported", ht)
	}
	aid, _ := strconv.Atoi(str("aid"))
	o := obj{"type": "vmess", "uuid": str("id"), "alter_id": aid, "security": firstNonEmpty(str("scy"), "auto")}
	tr, err := transportFrom(str("net"), str("host"), str("path"), str("path"))
	if err != nil {
		return Node{}, err
	}
	if tr != nil {
		o["transport"] = tr
	}
	if strings.EqualFold(str("tls"), "tls") {
		t := obj{"enabled": true, "server_name": firstNonEmpty(str("sni"), host)}
		if alpn := splitList(str("alpn")); len(alpn) > 0 {
			t["alpn"] = alpn
		}
		o["tls"] = t
	}
	return newNode("vmess", str("ps"), host, port, o)
}

// decodeBase64 accepts standard/URL alphabets, with or without padding.
func decodeBase64(s string) ([]byte, error) {
	s = strings.TrimRight(strings.TrimSpace(s), "=")
	if b, err := base64.RawStdEncoding.DecodeString(s); err == nil {
		return b, nil
	}
	return base64.RawURLEncoding.DecodeString(s)
}

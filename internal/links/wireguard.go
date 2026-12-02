package links

import (
	"encoding/json"
	"fmt"
	"net"
	"strconv"
	"strings"
)

// amneziaPlain holds the AmneziaWG [Interface] keys with the values that keep
// the protocol plain WireGuard (no junk packets, no padding, standard headers).
var amneziaPlain = map[string]string{
	"jc": "0", "jmin": "0", "jmax": "0",
	"s1": "0", "s2": "0", "s3": "0", "s4": "0",
	"h1": "1", "h2": "2", "h3": "3", "h4": "4",
	"i1": "", "i2": "", "i3": "", "i4": "", "i5": "",
}

// isAmneziaWG reports whether an [Interface] turns on AmneziaWG obfuscation.
// sing-box speaks plain WireGuard only, and an AmneziaWG server drops its
// handshakes, so such a config would be accepted yet never connect.
func isAmneziaWG(iface map[string]string) bool {
	for k, plain := range amneziaPlain {
		if v, ok := iface[k]; ok && v != plain {
			return true
		}
	}
	return iface["headerprotectionkey"] != ""
}

// ParseWireGuard parses a wg-quick style config into a sing-box wireguard endpoint.
func ParseWireGuard(conf string) (Node, error) {
	var (
		iface map[string]string
		peers []map[string]string
		cur   map[string]string
	)
	for _, line := range strings.Split(conf, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || line[0] == '#' || line[0] == ';' {
			continue
		}
		switch strings.ToLower(line) {
		case "[interface]":
			iface = map[string]string{}
			cur = iface
			continue
		case "[peer]":
			cur = map[string]string{}
			peers = append(peers, cur)
			continue
		}
		k, v, ok := strings.Cut(line, "=")
		if !ok || cur == nil {
			continue
		}
		cur[strings.ToLower(strings.TrimSpace(k))] = strings.TrimSpace(v)
	}
	if iface == nil || iface["privatekey"] == "" {
		return Node{}, fmt.Errorf("wireguard config: [Interface] with PrivateKey is required")
	}
	if isAmneziaWG(iface) {
		return Node{}, fmt.Errorf("wireguard config: AmneziaWG is not supported")
	}
	addrs := splitList(iface["address"])
	if len(addrs) == 0 {
		return Node{}, fmt.Errorf("wireguard config: [Interface] Address is required")
	}
	if len(peers) == 0 {
		return Node{}, fmt.Errorf("wireguard config: at least one [Peer] is required")
	}
	var (
		outPeers []obj
		server   string
		port     int
	)
	for i, p := range peers {
		if p["publickey"] == "" {
			return Node{}, fmt.Errorf("wireguard config: [Peer] PublicKey is required")
		}
		h, ps, err := net.SplitHostPort(p["endpoint"])
		if err != nil {
			return Node{}, fmt.Errorf("wireguard config: [Peer] Endpoint host:port is required")
		}
		host, pt, err := hostPort(h, ps)
		if err != nil {
			return Node{}, fmt.Errorf("wireguard config: [Peer] Endpoint: %w", err)
		}
		if i == 0 {
			server, port = host, pt
		}
		peer := obj{"address": host, "port": pt, "public_key": p["publickey"], "allowed_ips": splitList(p["allowedips"])}
		if p["allowedips"] == "" {
			peer["allowed_ips"] = []string{"0.0.0.0/0", "::/0"}
		}
		if psk := p["presharedkey"]; psk != "" {
			peer["pre_shared_key"] = psk
		}
		outPeers = append(outPeers, peer)
	}
	o := obj{"type": "wireguard", "address": addrs, "private_key": iface["privatekey"], "peers": outPeers}
	if mtu, err := strconv.Atoi(iface["mtu"]); err == nil && mtu > 0 {
		o["mtu"] = mtu
	}
	b, err := json.Marshal(o)
	if err != nil {
		return Node{}, err
	}
	return Node{Protocol: "wireguard", Server: server, Port: port, Outbound: b, IsEndpoint: true}, nil
}

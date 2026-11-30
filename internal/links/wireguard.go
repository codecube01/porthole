package links

import (
	"encoding/json"
	"fmt"
	"net"
	"strconv"
	"strings"
)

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

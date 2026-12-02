package links

import (
	"strings"
	"testing"
)

const wgConf = `[Interface]
PrivateKey = PRIVKEY
Address = 10.0.0.2/32
DNS = 1.1.1.1

[Peer]
PublicKey = PUBKEY
PresharedKey = PSK
Endpoint = 1.2.3.4:51820
AllowedIPs = 0.0.0.0/0
PersistentKeepalive = 25
`

func TestParseWireGuard(t *testing.T) {
	n, err := ParseWireGuard(wgConf)
	if err != nil {
		t.Fatal(err)
	}
	if !n.IsEndpoint || n.Protocol != "wireguard" || n.Server != "1.2.3.4" || n.Port != 51820 {
		t.Fatalf("node = %+v", n)
	}
	sameJSON(t, n.Outbound, `{"type":"wireguard","address":["10.0.0.2/32"],"private_key":"PRIVKEY","peers":[{"address":"1.2.3.4","port":51820,"public_key":"PUBKEY","pre_shared_key":"PSK","allowed_ips":["0.0.0.0/0"]}]}`)
}

func TestParseWireGuard_Errors(t *testing.T) {
	cases := map[string]string{
		"[Interface]\nPrivateKey = K\nAddress = 10.0.0.2/32\n":                        "[Peer]",
		"[Peer]\nPublicKey = P\nEndpoint = 1.2.3.4:1\n":                               "PrivateKey",
		"[Interface]\nPrivateKey = K\nAddress = 10.0.0.2/32\n[Peer]\nPublicKey = P\n": "Endpoint",
	}
	for conf, want := range cases {
		_, err := ParseWireGuard(conf)
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("err = %v, want containing %q", err, want)
		}
	}
}

func TestParseWireGuard_AmneziaWG(t *testing.T) {
	withIface := func(extra string) string {
		return strings.Replace(wgConf, "DNS = 1.1.1.1\n", "DNS = 1.1.1.1\n"+extra, 1)
	}
	for _, extra := range []string{
		"Jc = 6\nJmin = 10\nJmax = 50\n",
		"S1 = 20\n",
		"H1 = 1\nH2 = 2\nH3 = 3\nH4 = 123456\n",
		"I1 = <r 2><b 0x85>\n",
		"HeaderProtectionKey = KEY\n",
	} {
		if _, err := ParseWireGuard(withIface(extra)); err == nil || !strings.Contains(err.Error(), "AmneziaWG is not supported") {
			t.Errorf("%q: err = %v, want AmneziaWG rejected", extra, err)
		}
	}
	// AmneziaWG keys at their plain values are just WireGuard.
	if _, err := ParseWireGuard(withIface("Jc = 0\nS1 = 0\nH1 = 1\nH2 = 2\nH3 = 3\nH4 = 4\n")); err != nil {
		t.Fatalf("plain AmneziaWG values: %v", err)
	}
}

func TestParseWireGuard_IPv6EndpointAndMultiAddress(t *testing.T) {
	n, err := ParseWireGuard("[Interface]\nPrivateKey = K\nAddress = 10.0.0.2/32, fd00::2/128\n[Peer]\nPublicKey = P\nEndpoint = [2001:db8::1]:51820\nAllowedIPs = 0.0.0.0/0, ::/0\n")
	if err != nil {
		t.Fatal(err)
	}
	if n.Server != "2001:db8::1" || n.Port != 51820 {
		t.Fatalf("node = %+v", n)
	}
	sameJSON(t, n.Outbound, `{"type":"wireguard","address":["10.0.0.2/32","fd00::2/128"],"private_key":"K","peers":[{"address":"2001:db8::1","port":51820,"public_key":"P","allowed_ips":["0.0.0.0/0","::/0"]}]}`)
}

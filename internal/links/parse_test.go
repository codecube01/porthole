package links

import (
	"encoding/base64"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

const testUUID = "11111111-2222-3333-4444-555555555555"

func sameJSON(t *testing.T, got json.RawMessage, want string) {
	t.Helper()
	var g, w map[string]any
	if err := json.Unmarshal(got, &g); err != nil {
		t.Fatalf("got is not JSON: %v: %s", err, got)
	}
	if err := json.Unmarshal([]byte(want), &w); err != nil {
		t.Fatalf("bad want JSON: %v", err)
	}
	if !reflect.DeepEqual(g, w) {
		t.Fatalf("outbound mismatch\n got: %s\nwant: %s", got, want)
	}
}

func checkNode(t *testing.T, n Node, name, proto, server string, port int) {
	t.Helper()
	if n.Name != name || n.Protocol != proto || n.Server != server || n.Port != port {
		t.Fatalf("node = {%q %q %q %d}, want {%q %q %q %d}", n.Name, n.Protocol, n.Server, n.Port, name, proto, server, port)
	}
	if n.IsEndpoint {
		t.Fatalf("IsEndpoint must be false")
	}
}

func TestParseLink_VLESSReality(t *testing.T) {
	n, err := ParseLink("vless://" + testUUID + "@example.com:443?type=tcp&security=reality&sni=www.example.com&fp=chrome&pbk=PUBKEY&sid=0123abcd&flow=xtls-rprx-vision&spx=%2F#kz%20node")
	if err != nil {
		t.Fatal(err)
	}
	checkNode(t, n, "kz node", "vless", "example.com", 443)
	sameJSON(t, n.Outbound, `{"type":"vless","server":"example.com","server_port":443,"uuid":"`+testUUID+`","flow":"xtls-rprx-vision","tls":{"enabled":true,"server_name":"www.example.com","utls":{"enabled":true,"fingerprint":"chrome"},"reality":{"enabled":true,"public_key":"PUBKEY","short_id":"0123abcd"}}}`)
}

func TestParseLink_VLESSWebsocketTLS(t *testing.T) {
	n, err := ParseLink("vless://" + testUUID + "@example.com:443?type=ws&path=%2Fws&host=cdn.example.com&security=tls")
	if err != nil {
		t.Fatal(err)
	}
	checkNode(t, n, "", "vless", "example.com", 443)
	sameJSON(t, n.Outbound, `{"type":"vless","server":"example.com","server_port":443,"uuid":"`+testUUID+`","transport":{"type":"ws","path":"/ws","headers":{"Host":"cdn.example.com"}},"tls":{"enabled":true,"server_name":"example.com"}}`)

	n, err = ParseLink("vless://" + testUUID + "@example.com:443?type=ws&path=%2Fws&security=tls&sni=sni.example.com")
	if err != nil {
		t.Fatal(err)
	}
	sameJSON(t, n.Outbound, `{"type":"vless","server":"example.com","server_port":443,"uuid":"`+testUUID+`","transport":{"type":"ws","path":"/ws"},"tls":{"enabled":true,"server_name":"sni.example.com"}}`)
}

func TestParseLink_VLESSGrpc(t *testing.T) {
	n, err := ParseLink("vless://" + testUUID + "@example.com:443?type=grpc&serviceName=svc")
	if err != nil {
		t.Fatal(err)
	}
	sameJSON(t, n.Outbound, `{"type":"vless","server":"example.com","server_port":443,"uuid":"`+testUUID+`","transport":{"type":"grpc","service_name":"svc"}}`)
}

func TestParseLink_Hysteria2(t *testing.T) {
	want := `{"type":"hysteria2","server":"example.org","server_port":8443,"password":"pass","obfs":{"type":"salamander","password":"op"},"tls":{"enabled":true,"server_name":"example.org","insecure":true}}`
	for _, scheme := range []string{"hy2", "hysteria2"} {
		n, err := ParseLink(scheme + "://pass@example.org:8443?sni=example.org&obfs=salamander&obfs-password=op&insecure=1#hy")
		if err != nil {
			t.Fatal(err)
		}
		checkNode(t, n, "hy", "hysteria2", "example.org", 8443)
		sameJSON(t, n.Outbound, want)
	}
}

func TestParseLink_Trojan(t *testing.T) {
	n, err := ParseLink("trojan://secret@example.com:443?sni=front.example.com&allowInsecure=1#tj")
	if err != nil {
		t.Fatal(err)
	}
	checkNode(t, n, "tj", "trojan", "example.com", 443)
	sameJSON(t, n.Outbound, `{"type":"trojan","server":"example.com","server_port":443,"password":"secret","tls":{"enabled":true,"server_name":"front.example.com","insecure":true}}`)
}

func TestParseLink_Shadowsocks(t *testing.T) {
	b64 := base64.RawURLEncoding.EncodeToString
	want := `{"type":"shadowsocks","server":"example.com","server_port":8388,"method":"aes-256-gcm","password":"pw"}`
	for name, uri := range map[string]string{
		"userinfo": "ss://" + b64([]byte("aes-256-gcm:pw")) + "@example.com:8388#n",
		"whole":    "ss://" + b64([]byte("aes-256-gcm:pw@example.com:8388")) + "#n",
		"plain":    "ss://aes-256-gcm:pw@example.com:8388#n",
	} {
		t.Run(name, func(t *testing.T) {
			n, err := ParseLink(uri)
			if err != nil {
				t.Fatal(err)
			}
			checkNode(t, n, "n", "shadowsocks", "example.com", 8388)
			sameJSON(t, n.Outbound, want)
		})
	}
}

func TestParseLink_VMess(t *testing.T) {
	j := `{"v":"2","ps":"vm node","add":"example.com","port":"443","id":"` + testUUID + `","aid":"0","net":"ws","host":"cdn.example.com","path":"/vm","tls":"tls","sni":"sni.example.com"}`
	n, err := ParseLink("vmess://" + base64.StdEncoding.EncodeToString([]byte(j)))
	if err != nil {
		t.Fatal(err)
	}
	checkNode(t, n, "vm node", "vmess", "example.com", 443)
	sameJSON(t, n.Outbound, `{"type":"vmess","server":"example.com","server_port":443,"uuid":"`+testUUID+`","alter_id":0,"security":"auto","transport":{"type":"ws","path":"/vm","headers":{"Host":"cdn.example.com"}},"tls":{"enabled":true,"server_name":"sni.example.com"}}`)

	// numeric port, plain tcp, no tls
	j = `{"add":"example.com","port":8080,"id":"` + testUUID + `","aid":2,"net":"tcp","ps":"p"}`
	n, err = ParseLink("vmess://" + base64.RawStdEncoding.EncodeToString([]byte(j)))
	if err != nil {
		t.Fatal(err)
	}
	sameJSON(t, n.Outbound, `{"type":"vmess","server":"example.com","server_port":8080,"uuid":"`+testUUID+`","alter_id":2,"security":"auto"}`)
}

func TestParseLink_TUIC(t *testing.T) {
	n, err := ParseLink("tuic://" + testUUID + ":pw@example.com:443?congestion_control=bbr&alpn=h3&sni=example.com#tu")
	if err != nil {
		t.Fatal(err)
	}
	checkNode(t, n, "tu", "tuic", "example.com", 443)
	sameJSON(t, n.Outbound, `{"type":"tuic","server":"example.com","server_port":443,"uuid":"`+testUUID+`","password":"pw","congestion_control":"bbr","tls":{"enabled":true,"server_name":"example.com","alpn":["h3"]}}`)
}

func TestParseLink_Errors(t *testing.T) {
	cases := []struct{ uri, want string }{
		{"vless://" + testUUID + "@example.com", "port"},
		{"foo://x", `unsupported scheme "foo"`},
		{"vpn://AAAIc3jav", "amnezia vpn:// keys are not supported"},
		{"vless://" + testUUID + "@example.com:443?security=reality", "pbk"},
		{"vless://" + testUUID + "@example.com:443?type=kcp", `transport "kcp"`},
	}
	for _, c := range cases {
		_, err := ParseLink(c.uri)
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("ParseLink(%q) err = %v, want containing %q", c.uri, err, c.want)
		}
	}
}

func TestParseAny(t *testing.T) {
	ns, err := ParseAny("  vless://" + testUUID + "@example.com:443?security=none#x \n")
	if err != nil || len(ns) != 1 || ns[0].Name != "x" {
		t.Fatalf("link: %v %v", ns, err)
	}
	ns, err = ParseAny("[Interface]\nPrivateKey = K\nAddress = 10.0.0.2/32\n[Peer]\nPublicKey = P\nEndpoint = 1.2.3.4:51820\nAllowedIPs = 0.0.0.0/0\n")
	if err != nil || len(ns) != 1 || !ns[0].IsEndpoint {
		t.Fatalf("wg: %v %v", ns, err)
	}
	if _, err = ParseAny("garbage"); err == nil {
		t.Fatal("want error for garbage")
	}
}

// TestOutboundsPassSingBoxCheck feeds every generated outbound to `sing-box check`
// (available in the dev image); skipped when the binary is missing.
func TestOutboundsPassSingBoxCheck(t *testing.T) {
	bin, err := exec.LookPath("sing-box")
	if err != nil {
		t.Skip("sing-box not installed")
	}
	b64 := base64.StdEncoding.EncodeToString
	uris := []string{
		"vless://" + testUUID + "@example.com:443?security=reality&sni=www.example.com&fp=chrome&pbk=" + strings.Repeat("A", 43) + "&sid=0123abcd&flow=xtls-rprx-vision",
		"vless://" + testUUID + "@example.com:443?type=ws&path=%2Fws&host=cdn.example.com&security=tls",
		"vless://" + testUUID + "@example.com:443?type=grpc&serviceName=svc&security=tls",
		"hy2://pass@example.org:8443?sni=example.org&obfs=salamander&obfs-password=op&insecure=1",
		"trojan://secret@example.com:443?sni=front.example.com",
		"ss://" + b64([]byte("aes-256-gcm:pw")) + "@example.com:8388",
		"vmess://" + b64([]byte(`{"add":"example.com","port":"443","id":"`+testUUID+`","aid":"0","net":"ws","path":"/vm","tls":"tls"}`)),
		"tuic://" + testUUID + ":pw@example.com:443?congestion_control=bbr&alpn=h3",
	}
	for _, uri := range uris {
		n, err := ParseLink(uri)
		if err != nil {
			t.Fatalf("%s: %v", uri, err)
		}
		checkSingBox(t, bin, `{"outbounds":[`+withTag(t, n)+`]}`)
	}
	// WireGuard keys must be valid base64 of 32 bytes for sing-box.
	key := b64(make([]byte, 32))
	wg, err := ParseWireGuard("[Interface]\nPrivateKey = " + key + "\nAddress = 10.0.0.2/32\n[Peer]\nPublicKey = " + key + "\nEndpoint = 1.2.3.4:51820\nAllowedIPs = 0.0.0.0/0\n")
	if err != nil {
		t.Fatal(err)
	}
	checkSingBox(t, bin, `{"endpoints":[`+withTag(t, wg)+`]}`)
}

func withTag(t *testing.T, n Node) string {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal(n.Outbound, &m); err != nil {
		t.Fatal(err)
	}
	m["tag"] = "x"
	b, _ := json.Marshal(m)
	return string(b)
}

func checkSingBox(t *testing.T, bin, cfg string) {
	t.Helper()
	f := filepath.Join(t.TempDir(), "c.json")
	if err := os.WriteFile(f, []byte(cfg), 0o600); err != nil {
		t.Fatal(err)
	}
	if out, err := exec.Command(bin, "check", "-c", f).CombinedOutput(); err != nil {
		t.Fatalf("sing-box check failed: %v\n%s\ncfg: %s", err, out, cfg)
	}
}

// SIP002 plugins: the ones sing-box runs itself are kept, others are refused
// instead of turning into a node that never connects.
func TestParseLink_ShadowsocksPlugin(t *testing.T) {
	b64 := base64.RawURLEncoding.EncodeToString
	ui := b64([]byte("aes-256-gcm:pw"))
	n, err := ParseLink("ss://" + ui + "@example.com:8388/?plugin=obfs-local%3Bobfs%3Dhttp%3Bobfs-host%3Dcdn.example.com#n")
	if err != nil {
		t.Fatal(err)
	}
	sameJSON(t, n.Outbound, `{"type":"shadowsocks","server":"example.com","server_port":8388,"method":"aes-256-gcm","password":"pw","plugin":"obfs-local","plugin_opts":"obfs=http;obfs-host=cdn.example.com"}`)
	n, err = ParseLink("ss://" + ui + "@example.com:8388?plugin=simple-obfs%3Bobfs%3Dtls#n")
	if err != nil {
		t.Fatal(err)
	}
	sameJSON(t, n.Outbound, `{"type":"shadowsocks","server":"example.com","server_port":8388,"method":"aes-256-gcm","password":"pw","plugin":"obfs-local","plugin_opts":"obfs=tls"}`)
	n, err = ParseLink("ss://" + ui + "@example.com:8388?plugin=v2ray-plugin%3Bmode%3Dwebsocket#n")
	if err != nil {
		t.Fatal(err)
	}
	sameJSON(t, n.Outbound, `{"type":"shadowsocks","server":"example.com","server_port":8388,"method":"aes-256-gcm","password":"pw","plugin":"v2ray-plugin","plugin_opts":"mode=websocket"}`)
	if _, err := ParseLink("ss://" + ui + "@example.com:8388?plugin=kcptun%3Bkey%3Dx#n"); err == nil || !strings.Contains(err.Error(), "kcptun") {
		t.Fatalf("unsupported plugin: %v", err)
	}
	// a query without a plugin changes nothing
	n, err = ParseLink("ss://" + ui + "@example.com:8388?group=x#n")
	if err != nil {
		t.Fatal(err)
	}
	sameJSON(t, n.Outbound, `{"type":"shadowsocks","server":"example.com","server_port":8388,"method":"aes-256-gcm","password":"pw"}`)
}

// The VMess "type" header (HTTP camouflage over tcp) has no sing-box
// equivalent: refuse it rather than build a node that never connects.
func TestParseLink_VMessHeaderTypeRefused(t *testing.T) {
	j := `{"add":"example.com","port":"80","id":"` + testUUID + `","net":"tcp","type":"http","host":"x.example.com"}`
	if _, err := ParseLink("vmess://" + base64.StdEncoding.EncodeToString([]byte(j))); err == nil || !strings.Contains(err.Error(), "header type") {
		t.Fatalf("want refusal, got %v", err)
	}
	j = `{"add":"example.com","port":"80","id":"` + testUUID + `","net":"tcp","type":"none"}`
	if _, err := ParseLink("vmess://" + base64.StdEncoding.EncodeToString([]byte(j))); err != nil {
		t.Fatalf("type none: %v", err)
	}
}

package singbox

import (
	"encoding/json"
	"flag"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/codecube01/porthole/internal/links"
	"github.com/codecube01/porthole/internal/state"
)

var update = flag.Bool("update", false, "rewrite golden files")

const (
	testUUID = "11111111-2222-3333-4444-555555555555"
	wgPriv   = "g5IAIwWxy5gtWPACt6vByeSRYsJtuNRAYE/7nHBbAdU="
	wgPub    = "qCjhOnm0Gi6R0tPldcNN9XOBXVIAmTjEI9d4lpNZtn8=" // throwaway pair, generated for these tests
)

func mustNode(t *testing.T, raw string) links.Node {
	t.Helper()
	ns, err := links.ParseAny(raw)
	if err != nil || len(ns) != 1 {
		t.Fatalf("parse %q: %v %v", raw, ns, err)
	}
	return ns[0]
}

func fixtures(t *testing.T) map[string]state.State {
	vless := mustNode(t, "vless://"+testUUID+"@example.com:443?type=tcp&security=reality&sni=www.example.com&fp=chrome&pbk="+strings.TrimSuffix(wgPub, "=")+"&sid=0123abcd&flow=xtls-rprx-vision#vless-node")
	hy2 := mustNode(t, "hy2://secret@example.org:8443?sni=example.org#hy2-node")
	wg := mustNode(t, "[Interface]\nPrivateKey = "+wgPriv+"\nAddress = 10.0.0.2/32\n\n[Peer]\nPublicKey = "+wgPub+"\nEndpoint = example.net:51820\nAllowedIPs = 0.0.0.0/0\n")
	src := state.Source{ID: "s1", Kind: "link", Nodes: []links.Node{vless, hy2, wg}}
	ref := func(n links.Node) state.NodeRef {
		return state.NodeRef{SourceID: "s1", Name: n.Name, Server: n.Server, Port: n.Port}
	}
	st := func(ps ...state.Profile) state.State {
		return state.State{Version: 1, Sources: []state.Source{src}, Profiles: ps}
	}
	return map[string]state.State{
		"empty":       {Version: 1},
		"single_node": st(state.Profile{Name: "office", Ports: []int{1080, 1081}, Mode: "node", Nodes: []state.NodeRef{ref(vless)}}),
		"auto_two_nodes": st(state.Profile{Name: "auto", Ports: []int{1082}, Mode: "auto",
			Nodes: []state.NodeRef{ref(vless), ref(hy2)}}),
		"wireguard_endpoint": st(state.Profile{Name: "wg", Ports: []int{1083}, Mode: "node", Nodes: []state.NodeRef{ref(wg)}}),
		// Two tunnels on one WireGuard config share a single endpoint: two
		// endpoints with one private key look like one peer roaming between
		// source ports to the server, and both tunnels break.
		"shared_wireguard": st(
			state.Profile{Name: "wga", Ports: []int{1086}, Mode: "node", Nodes: []state.NodeRef{ref(wg)}},
			state.Profile{Name: "wgb", Ports: []int{1087}, Mode: "auto", Nodes: []state.NodeRef{ref(hy2), ref(wg)}},
		),
		"two_profiles": st(
			state.Profile{Name: "office", Ports: []int{1080, 1081}, Mode: "node", Nodes: []state.NodeRef{ref(vless)}},
			state.Profile{Name: "mix", Ports: []int{1084}, Mode: "auto", Nodes: []state.NodeRef{ref(hy2), ref(wg)}},
			state.Profile{Name: "nonodes", Ports: []int{1085}, Mode: "node"},
		),
	}
}

func TestGenerate_Tags(t *testing.T) {
	if InboundTag("office", 1080) != "in-office-1080" || NodeTag("office", 2) != "n-office-2" || GroupTag("office") != "p-office" {
		t.Fatal("tag format")
	}
}

func TestGenerate_SharedWireGuardEndpoint(t *testing.T) {
	st := fixtures(t)["shared_wireguard"]
	b, err := Generate(st)
	if err != nil {
		t.Fatal(err)
	}
	var cfg struct {
		Endpoints []map[string]any `json:"endpoints"`
		Outbounds []map[string]any `json:"outbounds"`
		Route     struct {
			Rules []map[string]any `json:"rules"`
		} `json:"route"`
	}
	if err := json.Unmarshal(b, &cfg); err != nil {
		t.Fatal(err)
	}
	if len(cfg.Endpoints) != 1 {
		t.Fatalf("endpoints = %d, want 1 shared:\n%s", len(cfg.Endpoints), b)
	}
	shared := cfg.Endpoints[0]["tag"]
	if shared != "n-wga-0" {
		t.Fatalf("shared endpoint tag = %v", shared)
	}
	if out := cfg.Route.Rules[0]["outbound"]; out != shared {
		t.Fatalf("wga routes to %v", out)
	}
	var group map[string]any
	for _, o := range cfg.Outbounds {
		if o["tag"] == "p-wgb" {
			group = o
		}
	}
	if got := group["outbounds"]; len(got.([]any)) != 2 || got.([]any)[1] != shared {
		t.Fatalf("wgb group = %v", got)
	}
	tags := NodeTags(st)
	if got := tags["wgb"]; len(got) != 2 || got[0] != "n-wgb-0" || got[1] != shared {
		t.Fatalf("NodeTags[wgb] = %v", got)
	}
}

func TestGenerate_Golden(t *testing.T) {
	for name, st := range fixtures(t) {
		t.Run(name, func(t *testing.T) {
			got, err := Generate(st)
			if err != nil {
				t.Fatal(err)
			}
			again, _ := Generate(st)
			if string(got) != string(again) {
				t.Fatal("not deterministic")
			}
			if !json.Valid(got) {
				t.Fatal("invalid json")
			}
			path := filepath.Join("testdata", name+".golden.json")
			if *update {
				if err := os.WriteFile(path, got, 0o644); err != nil {
					t.Fatal(err)
				}
			}
			want, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			if string(got) != string(want) {
				t.Fatalf("differs from %s (run with -update)\n%s", path, got)
			}
		})
	}
}

func TestGenerate_SingBoxCheck(t *testing.T) {
	bin, err := exec.LookPath("sing-box")
	if err != nil {
		t.Skip("sing-box not in PATH")
	}
	files, _ := filepath.Glob("testdata/*.golden.json")
	if len(files) < 5 {
		t.Fatalf("goldens: %v", files)
	}
	for _, f := range files {
		t.Run(filepath.Base(f), func(t *testing.T) {
			out, err := exec.Command(bin, "check", "-c", f).CombinedOutput()
			if err != nil {
				t.Fatalf("sing-box check: %v\n%s", err, out)
			}
		})
	}
}

package redact

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/codecube01/porthole/internal/links"
	"github.com/codecube01/porthole/internal/state"
)

const uuid1 = "11111111-2222-3333-4444-555555555555"

func TestRedact(t *testing.T) {
	r := New()
	r.SetSecrets([]string{"p4ss"})
	got := r.String("auth p4ss for " + uuid1 + " ok")
	if got != "auth *** for <uuid> ok" {
		t.Fatalf("got %q", got)
	}
	r.SetSecrets(nil)
	got = r.String("auth p4ss for " + uuid1)
	if got != "auth p4ss for <uuid>" {
		t.Fatalf("got %q", got)
	}
}

func TestRedact_LongestFirstAndShortIgnored(t *testing.T) {
	r := New()
	r.SetSecrets([]string{"abcd", "abcdef", "xy", ""})
	if got := r.String("abcdef xy"); got != "*** xy" {
		t.Fatalf("got %q", got)
	}
}

func TestSecretsOf(t *testing.T) {
	ob := json.RawMessage(`{"type":"vless","uuid":"` + uuid1 + `","tls":{"reality":{"public_key":"PUBKEY1","short_id":"abcd1234"}},"password":"pw12345","private_key":"PRIV","server":"example.com","x":"ab"}`)
	st := state.State{
		Sources: []state.Source{
			{ID: "a", Kind: "subscription", Raw: "https://example.com/sub/tok3nTOKEN?x=1", Nodes: []links.Node{{Outbound: ob}}},
			{ID: "b", Kind: "link", Raw: "vless://secret-link"},
		},
		Profiles: []state.Profile{{Cached: []links.Node{{Outbound: json.RawMessage(`{"pre_shared_key":"PSK12345"}`)}}}},
	}
	set := map[string]bool{}
	for _, s := range SecretsOf(st) {
		set[s] = true
	}
	for _, want := range []string{"https://example.com/sub/tok3nTOKEN?x=1", "vless://secret-link", uuid1, "PUBKEY1", "abcd1234", "pw12345", "PRIV", "PSK12345", "/sub/tok3nTOKEN"} {
		if !set[want] {
			t.Errorf("missing %q in %v", want, set)
		}
	}
	for s := range set {
		if len(s) < 4 || s == "example.com" {
			t.Errorf("unexpected %q", s)
		}
	}
	r := New()
	r.SetSecrets(SecretsOf(st))
	if out := r.String("GET /sub/tok3nTOKEN pw12345"); strings.Contains(out, "tok3n") || strings.Contains(out, "pw1") {
		t.Fatalf("leak %q", out)
	}
}

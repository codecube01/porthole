package subs

import (
	"context"
	"encoding/base64"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/codecube01/porthole/internal/links"
	"github.com/codecube01/porthole/internal/state"
)

const (
	l1 = "vless://11111111-2222-3333-4444-555555555555@a.example.com:443?security=tls&sni=a.example.com#A"
	l2 = "vless://11111111-2222-3333-4444-555555555555@b.example.com:443?security=tls&sni=b.example.com#B"
)

func fetchOf(body string, err error) Fetcher {
	return func(context.Context, string) ([]byte, error) { return []byte(body), err }
}

var now = time.Date(2026, 11, 27, 12, 0, 0, 0, time.UTC)

func TestRefresh_UpdatesNodes(t *testing.T) {
	src := &state.Source{Kind: "subscription", Raw: "https://sub.example.com/x"}
	body := base64.StdEncoding.EncodeToString([]byte(l1 + "\n" + l2))
	Refresh(context.Background(), src, fetchOf(body, nil), now)
	if len(src.Nodes) != 2 || src.LastError != "" || !src.UpdatedAt.Equal(now) {
		t.Fatalf("%+v", src)
	}
}

func TestRefresh_GarbageKeepsNodes(t *testing.T) {
	old := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	for name, f := range map[string]Fetcher{
		"html":  fetchOf("<html>blocked</html>", nil),
		"empty": fetchOf("", nil),
		"err":   fetchOf("", errors.New(`Get "https://sub.example.com/secret-token": dial tcp: refused`)),
	} {
		src := &state.Source{Kind: "subscription", Raw: "https://sub.example.com/secret-token",
			Nodes: []links.Node{{Name: "old"}}, UpdatedAt: old}
		Refresh(context.Background(), src, f, now)
		if len(src.Nodes) != 1 || src.Nodes[0].Name != "old" || src.LastError == "" || !src.UpdatedAt.Equal(old) {
			t.Errorf("%s: %+v", name, src)
		}
		if strings.Contains(src.LastError, "secret-token") || strings.Contains(src.LastError, "sub.example.com") {
			t.Errorf("%s: URL leaked: %q", name, src.LastError)
		}
	}
}

func TestRefresh_SkipsUnparsable(t *testing.T) {
	src := &state.Source{Kind: "subscription"}
	Refresh(context.Background(), src, fetchOf("vless://broken\n"+l1, nil), now)
	if len(src.Nodes) != 1 || !strings.Contains(src.LastError, "1 link skipped") || !src.UpdatedAt.Equal(now) {
		t.Fatalf("%+v", src)
	}
	src = &state.Source{Kind: "subscription"}
	Refresh(context.Background(), src, fetchOf("vless://broken\ntrojan://\n"+l1, nil), now)
	if !strings.Contains(src.LastError, "2 links skipped") {
		t.Fatalf("%q", src.LastError)
	}
}

func TestRefresh_AllUnparsableIsFailure(t *testing.T) {
	src := &state.Source{Kind: "subscription", Nodes: []links.Node{{Name: "old"}}}
	Refresh(context.Background(), src, fetchOf("vless://broken", nil), now)
	if len(src.Nodes) != 1 || src.LastError == "" || !src.UpdatedAt.IsZero() {
		t.Fatalf("%+v", src)
	}
}

func TestRefresh_NonSubscriptionNoop(t *testing.T) {
	src := &state.Source{Kind: "link", Raw: l1}
	Refresh(context.Background(), src, fetchOf(l2, nil), now)
	if len(src.Nodes) != 0 || src.LastError != "" || !src.UpdatedAt.IsZero() {
		t.Fatalf("%+v", src)
	}
}

func TestDue(t *testing.T) {
	s := state.Source{Kind: "subscription", RefreshHours: 12, UpdatedAt: now.Add(-13 * time.Hour)}
	if !Due(s, now) {
		t.Error("stale")
	}
	s.UpdatedAt = now.Add(-1 * time.Hour)
	if Due(s, now) {
		t.Error("fresh")
	}
	s.Kind = "link"
	s.UpdatedAt = time.Time{}
	if Due(s, now) {
		t.Error("link")
	}
	s = state.Source{Kind: "subscription"}
	if !Due(s, now) {
		t.Error("never updated")
	}
}

func TestRefresh_FetchErrorMessage(t *testing.T) {
	src := &state.Source{Kind: "subscription"}
	Refresh(context.Background(), src, fetchOf("", &FetchError{"HTTP 403"}), now)
	if src.LastError != "fetch failed: HTTP 403" {
		t.Fatalf("%q", src.LastError)
	}
}

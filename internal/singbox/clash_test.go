package singbox

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestClash_Now(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/proxies/p-work" {
			http.NotFound(w, r)
			return
		}
		w.Write([]byte(`{"now":"n-office-0","type":"URLTest"}`))
	}))
	defer srv.Close()
	c := Clash{Base: srv.URL}
	got, err := c.Now("p-work")
	if err != nil || got != "n-office-0" {
		t.Fatalf("got %q %v", got, err)
	}
	if _, err := c.Now("missing"); err == nil {
		t.Fatal("want error for 404")
	}
}

const connectionsJSON = `{"connections":[
 {"id":"a","metadata":{"type":"mixed/in-office-1080","network":"tcp","host":"www.example.com","destinationIP":"203.0.113.10","destinationPort":"443","sourceIP":"172.20.0.1","sourcePort":"61250","processPath":""},"chains":["p-office","n-office-0"],"rule":"final","upload":95466,"download":13898,"start":"2026-11-30T10:47:14Z"},
 {"id":"b","metadata":{"type":"mixed/in-other-1081","network":"udp","host":"","destinationIP":"1.1.1.1","destinationPort":53,"sourceIP":"172.20.0.1","sourcePort":"5353"},"chains":[],"upload":1,"download":2,"start":"2026-11-30T10:48:00Z"}
],"uploadTotal":95467,"downloadTotal":13900}`

func TestClash_Connections(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/connections" {
			http.NotFound(w, r)
			return
		}
		w.Write([]byte(connectionsJSON))
	}))
	defer srv.Close()
	got, err := Clash{Base: srv.URL}.Connections(context.Background())
	if err != nil || len(got) != 2 {
		t.Fatalf("got %v %v", got, err)
	}
	want0 := Conn{Inbound: "in-office-1080", Host: "www.example.com", Port: "443", Network: "tcp", Upload: 95466, Download: 13898,
		Start: time.Date(2026, 11, 30, 10, 47, 14, 0, time.UTC), Chain: "n-office-0"}
	if got[0] != want0 {
		t.Errorf("conn 0 = %+v", got[0])
	}
	// empty host falls back to the IP; numeric ports and empty chains are tolerated
	if got[1].Host != "1.1.1.1" || got[1].Port != "53" || got[1].Chain != "" || got[1].Inbound != "in-other-1081" {
		t.Errorf("conn 1 = %+v", got[1])
	}
}

func TestClash_ConnectionsError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { http.Error(w, "x", 500) }))
	defer srv.Close()
	if _, err := (Clash{Base: srv.URL}).Connections(context.Background()); err == nil {
		t.Fatal("want error")
	}
}

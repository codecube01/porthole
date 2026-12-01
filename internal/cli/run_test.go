package cli

import (
	"bytes"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestRunUsage(t *testing.T) {
	for _, args := range [][]string{{}, {"bogus"}, {"env"}, {"hook"}, {"hook", "fish"}, {"export"}, {"ip"}} {
		var out, errb bytes.Buffer
		if code := Run(args, nil, &out, &errb); code != 2 {
			t.Errorf("%v: code %d", args, code)
		}
		if !strings.Contains(errb.String(), "usage") && !strings.Contains(errb.String(), "Usage") {
			t.Errorf("%v: stderr %q", args, errb.String())
		}
	}
}

func TestRunStatusDown(t *testing.T) {
	var out, errb bytes.Buffer
	code := Run([]string{"status"}, map[string]string{"PORTHOLE_URL": "http://127.0.0.1:1"}, &out, &errb)
	if code != 1 || !strings.Contains(errb.String()+out.String(), "portholed is not running at http://127.0.0.1:1") {
		t.Errorf("code %d out %q err %q", code, out.String(), errb.String())
	}
}

func TestRunStatusAndEnv(t *testing.T) {
	env := map[string]string{"PORTHOLE_URL": fakeAPI(t), "XDG_CACHE_HOME": t.TempDir()}
	var out, errb bytes.Buffer
	if code := Run([]string{"status"}, env, &out, &errb); code != 0 || !strings.Contains(out.String(), "office") || !strings.Contains(out.String(), "1.2.3.4") {
		t.Errorf("status: %d %q %q", code, out.String(), errb.String())
	}
	out.Reset()
	if code := Run([]string{"env", "office"}, env, &out, &errb); code != 0 || !strings.Contains(out.String(), "export http_proxy='http://127.0.0.1:1080'") {
		t.Errorf("env: %d %q", code, out.String())
	}
	out.Reset()
	if code := Run([]string{"env", "office", "--format", "json"}, env, &out, &errb); code != 0 || !strings.Contains(out.String(), `"http_proxy"`) {
		t.Errorf("env json: %d %q", code, out.String())
	}
	if code := Run([]string{"env", "zzz"}, env, &out, &errb); code != 1 {
		t.Errorf("env unknown: %d", code)
	}
}

func TestRunStatusServerError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { http.Error(w, "boom", 500) }))
	defer srv.Close()
	var out, errb bytes.Buffer
	code := Run([]string{"status"}, map[string]string{"PORTHOLE_URL": srv.URL}, &out, &errb)
	if code != 1 || strings.Contains(errb.String(), "not running") || !strings.Contains(errb.String(), "500") {
		t.Errorf("code %d err %q", code, errb.String())
	}
}

func TestRunIP(t *testing.T) {
	body, status := "203.0.113.7\n", 200
	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(status)
		fmt.Fprint(w, body)
	}))
	defer proxy.Close()
	port := proxy.Listener.Addr().(*net.TCPAddr).Port
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprintf(w, `[{"name":"office","ports":[%d]}]`, port)
	}))
	defer api.Close()
	old := ipURL
	ipURL = "http://ip.example.test/"
	defer func() { ipURL = old }()
	env := map[string]string{"PORTHOLE_URL": api.URL, "XDG_CACHE_HOME": t.TempDir()}

	var out, errb bytes.Buffer
	if code := Run([]string{"ip", "office"}, env, &out, &errb); code != 0 || strings.TrimSpace(out.String()) != "203.0.113.7" {
		t.Errorf("ok: %d %q %q", code, out.String(), errb.String())
	}
	status = 502
	errb.Reset()
	if code := Run([]string{"ip", "office"}, env, &out, &errb); code != 1 || !strings.Contains(errb.String(), "502") {
		t.Errorf("502: %d %q", code, errb.String())
	}
	status, body = 200, "<html>blocked</html>"
	errb.Reset()
	if code := Run([]string{"ip", "office"}, env, &out, &errb); code != 1 || !strings.Contains(errb.String(), "non-IP") {
		t.Errorf("html: %d %q", code, errb.String())
	}
}

func TestRunVersion(t *testing.T) {
	for _, args := range [][]string{{"version"}, {"--version"}} {
		var out, errb bytes.Buffer
		if code := Run(args, nil, &out, &errb); code != 0 || out.String() != "porthole dev\n" {
			t.Errorf("%v: code %d out %q err %q", args, code, out.String(), errb.String())
		}
	}
}

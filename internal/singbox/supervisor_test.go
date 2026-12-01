package singbox

import (
	"context"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/codecube01/porthole/internal/redact"
)

func needSingbox(t *testing.T) string {
	t.Helper()
	bin, err := exec.LookPath("sing-box")
	if err != nil {
		t.Skip("sing-box not in PATH")
	}
	return bin
}

func newSup(t *testing.T, bin string) *Supervisor {
	return &Supervisor{Bin: bin, ConfigPath: filepath.Join(t.TempDir(), "sub", "config.json"), Redact: redact.New()}
}

func freePort(t *testing.T) int {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	return l.Addr().(*net.TCPAddr).Port
}

func miniCfg(p int) []byte {
	return []byte(fmt.Sprintf(`{"log":{"level":"warn"},"inbounds":[{"type":"mixed","tag":"in","listen":"127.0.0.1","listen_port":%d}],"outbounds":[{"type":"direct","tag":"direct"}]}`, p))
}

func listening(p int) bool {
	c, err := net.DialTimeout("tcp", fmt.Sprintf("127.0.0.1:%d", p), 200*time.Millisecond)
	if err != nil {
		return false
	}
	c.Close()
	return true
}

func waitFor(t *testing.T, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatalf("timeout waiting for %s", what)
}

func TestSupervisor_CheckRejectsBad(t *testing.T) {
	s := newSup(t, needSingbox(t))
	if err := s.Check([]byte(`{"inbounds":[{"type":"nope"}]}`)); err == nil {
		t.Fatal("want error")
	}
	if err := s.Apply([]byte(`{"inbounds":[{"type":"nope"}]}`)); err == nil {
		t.Fatal("want apply error")
	}
	if _, err := os.Stat(s.ConfigPath); !os.IsNotExist(err) {
		t.Fatalf("config must not exist: %v", err)
	}
	if s.Running() {
		t.Fatal("must not run")
	}
}

func TestSupervisor_ApplyStartsAndReloads(t *testing.T) {
	s := newSup(t, needSingbox(t))
	defer s.Stop()
	p1, p2 := freePort(t), freePort(t)
	if err := s.Apply(miniCfg(p1)); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "first port", func() bool { return listening(p1) })
	if !s.Running() {
		t.Fatal("not running")
	}
	s.mu.Lock()
	s.cur.started = time.Now().Add(-time.Minute) // old enough: exercise SIGHUP, not restart
	pid := s.cur.cmd.Process.Pid
	s.mu.Unlock()
	if err := s.Apply(miniCfg(p2)); err != nil {
		t.Fatal(err)
	}
	s.mu.Lock()
	if s.cur == nil || s.cur.cmd.Process.Pid != pid {
		t.Error("expected same process after SIGHUP reload")
	}
	s.mu.Unlock()
	waitFor(t, "new port", func() bool { return listening(p2) })
	waitFor(t, "old port closed", func() bool { return !listening(p1) })
	if !s.Running() {
		t.Fatal("not running after reload")
	}
	s.Stop()
	if s.Running() {
		t.Fatal("running after Stop")
	}
}

func TestSupervisor_RunRestartsOnCrash(t *testing.T) {
	s := newSup(t, needSingbox(t))
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { s.Run(ctx); close(done) }()
	defer func() { cancel(); <-done }()
	p := freePort(t)
	if err := s.Apply(miniCfg(p)); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "listen", func() bool { return listening(p) })
	s.mu.Lock()
	pid := s.cur.cmd.Process.Pid
	s.cur.cmd.Process.Kill()
	s.mu.Unlock()
	waitFor(t, "restart", func() bool {
		s.mu.Lock()
		defer s.mu.Unlock()
		return s.cur != nil && s.cur.cmd.Process.Pid != pid && listening(p)
	})
}

func TestSupervisor_LogsRedactedAndRing(t *testing.T) {
	s := &Supervisor{Redact: redact.New()}
	s.Redact.SetSecrets([]string{"p4ssword"})
	s.Logf("login p4ssword %s", "11111111-2222-3333-4444-555555555555")
	l := s.Logs()
	if len(l) != 1 || l[0] != "portholed: login *** <uuid>" {
		t.Fatalf("%q", l)
	}
	for i := 0; i < 600; i++ {
		s.Logf("line %d", i)
	}
	l = s.Logs()
	if len(l) != 500 || !strings.HasSuffix(l[499], "line 599") {
		t.Fatalf("ring: %d %q", len(l), l[len(l)-1])
	}
	s.addLine("\x1b[31mERROR\x1b[0m reality verification failed")
	if !s.RealityHint() {
		t.Fatal("hint")
	}
	if got := s.Logs(); strings.Contains(got[len(got)-1], "\x1b") {
		t.Fatal("ansi kept")
	}
}

func TestSupervisor_ApplyRightAfterApply(t *testing.T) {
	s := newSup(t, needSingbox(t))
	defer s.Stop()
	p1, p2 := freePort(t), freePort(t)
	if err := s.Apply(miniCfg(p1)); err != nil {
		t.Fatal(err)
	}
	if err := s.Apply(miniCfg(p2)); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "second port", func() bool { return listening(p2) })
	waitFor(t, "first port closed", func() bool { return !listening(p1) })
	if !s.Running() {
		t.Fatal("not running")
	}
}

func TestSupervisor_StopThenApplyAndApplyThenStop(t *testing.T) {
	s := newSup(t, needSingbox(t))
	defer s.Stop()
	p1, p2 := freePort(t), freePort(t)
	if err := s.Apply(miniCfg(p1)); err != nil {
		t.Fatal(err)
	}
	s.Stop()
	if err := s.Apply(miniCfg(p2)); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "port after Stop+Apply", func() bool { return listening(p2) })
	if !s.Running() {
		t.Fatal("not running")
	}
	s.Stop()
	if s.Running() {
		t.Fatal("running after Apply+Stop")
	}
}

func TestSupervisor_ConcurrentStopApply(t *testing.T) {
	s := newSup(t, needSingbox(t))
	defer s.Stop()
	p1, p2 := freePort(t), freePort(t)
	if err := s.Apply(miniCfg(p1)); err != nil {
		t.Fatal(err)
	}
	errc := make(chan error, 1)
	go func() { errc <- s.Apply(miniCfg(p2)) }()
	s.Stop()
	if err := <-errc; err != nil {
		t.Fatal(err)
	}
	// Ops are serialised: either Apply won (running on p2) or Stop won (not running).
	if s.Running() {
		waitFor(t, "applied port", func() bool { return listening(p2) })
	} else if listening(p1) || listening(p2) {
		t.Fatal("not running but a port is open")
	}
}

// A config that passes `sing-box check` but cannot start (its port is taken)
// must not leave sing-box crash-looping: the previous config comes back.
func TestSupervisor_RollsBackAConfigThatFailsToStart(t *testing.T) {
	s := newSup(t, needSingbox(t))
	rolled := make(chan struct{}, 1)
	s.OnRollback = func() { rolled <- struct{}{} }
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { s.Run(ctx); close(done) }()
	defer func() { cancel(); <-done }()

	p1 := freePort(t)
	if err := s.Apply(miniCfg(p1)); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "first port", func() bool { return listening(p1) })
	s.mu.Lock()
	s.cur.started = time.Now().Add(-time.Minute) // old enough for a SIGHUP reload
	s.mu.Unlock()

	busy, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer busy.Close()
	p2 := busy.Addr().(*net.TCPAddr).Port
	if err := s.Apply(miniCfg(p2)); err != nil {
		t.Fatalf("check passes, so Apply succeeds: %v", err)
	}
	select {
	case <-rolled:
	case <-time.After(10 * time.Second):
		t.Fatal("no rollback")
	}
	waitFor(t, "previous config back", func() bool { return listening(p1) })
	got, _ := os.ReadFile(s.ConfigPath)
	if string(got) != string(miniCfg(p1)) {
		t.Fatalf("installed config = %s", got)
	}
	if !strings.Contains(strings.Join(s.Logs(), "\n"), "rolled back") {
		t.Fatalf("no log line: %v", s.Logs())
	}
}

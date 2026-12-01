package singbox

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/codecube01/porthole/internal/redact"
)

// RealityPatterns in sing-box output hint that a REALITY handshake is failing.
var RealityPatterns = []string{"REALITY: received real certificate", "reality verification failed"}

const (
	ringSize     = 500
	hintLines    = 100
	backoffMin   = time.Second
	backoffMax   = 30 * time.Second
	healthyAfter = 60 * time.Second
	stopGrace    = 5 * time.Second
	checkTimeout = 30 * time.Second
	youngProcess = 2 * time.Second // younger processes are restarted, not SIGHUPed
	// rollbackWindow: an exit this soon after Apply means the new config passed
	// `sing-box check` but could not start (a port taken outside porthole, …).
	rollbackWindow = 10 * time.Second
)

var ansiRe = regexp.MustCompile(`\x1b\[[0-9;?]*[ -/]*[@-~]`)

type proc struct {
	cmd     *exec.Cmd
	started time.Time
	done    chan struct{} // closed after Wait returns
}

// Supervisor owns the sing-box process: validates and installs configs,
// starts/reloads the process, restarts it on crash and keeps a redacted log ring.
type Supervisor struct {
	Bin, ConfigPath string
	Redact          *redact.Redactor
	// OnRollback is called after a config that failed to start was replaced by
	// the previous one, so the caller stops assuming the new one runs.
	OnRollback func()

	opMu    sync.Mutex // serialises Apply and Stop
	mu      sync.Mutex
	cur     *proc
	stopped bool      // Stop was called; no auto restart until next Apply
	applied time.Time // when Apply last installed a config (zero after a rollback)
	logs    []string
	exited  chan time.Duration // uptime of a process that exited on its own
	once    sync.Once
}

func (s *Supervisor) init() {
	s.once.Do(func() { s.exited = make(chan time.Duration, 8) })
}

func (s *Supervisor) addLine(line string) {
	line = ansiRe.ReplaceAllString(strings.TrimRight(line, "\r\n"), "")
	if strings.TrimSpace(line) == "" {
		return
	}
	line = s.Redact.String(line)
	s.mu.Lock()
	s.logs = append(s.logs, line)
	if len(s.logs) > ringSize {
		s.logs = append([]string(nil), s.logs[len(s.logs)-ringSize:]...)
	}
	s.mu.Unlock()
}

// Logf appends a redacted portholed line to the ring.
func (s *Supervisor) Logf(format string, args ...any) {
	s.addLine("portholed: " + fmt.Sprintf(format, args...))
}

// Logs returns a copy of the log ring.
func (s *Supervisor) Logs() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]string(nil), s.logs...)
}

// RealityHint reports whether the last 100 lines mention a REALITY failure.
func (s *Supervisor) RealityHint() bool {
	l := s.Logs()
	if len(l) > hintLines {
		l = l[len(l)-hintLines:]
	}
	for _, line := range l {
		for _, p := range RealityPatterns {
			if strings.Contains(line, p) {
				return true
			}
		}
	}
	return false
}

// Running reports whether the sing-box process is alive.
func (s *Supervisor) Running() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.cur != nil
}

// lineWriter splits process output into lines for the ring.
type lineWriter struct {
	s   *Supervisor
	buf []byte
}

func (w *lineWriter) Write(p []byte) (int, error) {
	w.buf = append(w.buf, p...)
	for {
		i := bytes.IndexByte(w.buf, '\n')
		if i < 0 {
			break
		}
		w.s.addLine(string(w.buf[:i]))
		w.buf = w.buf[i+1:]
	}
	return len(p), nil
}

func (w *lineWriter) flush() {
	if len(w.buf) > 0 {
		w.s.addLine(string(w.buf))
		w.buf = nil
	}
}

func (s *Supervisor) checkFile(path string) error {
	ctx, cancel := context.WithTimeout(context.Background(), checkTimeout)
	defer cancel()
	out, err := exec.CommandContext(ctx, s.Bin, "check", "-c", path).CombinedOutput()
	if err != nil {
		msg := strings.TrimSpace(ansiRe.ReplaceAllString(string(out), ""))
		if msg == "" {
			msg = err.Error()
		}
		return &CheckError{Msg: s.Redact.String(msg)}
	}
	return nil
}

// CheckError is `sing-box check` rejecting a config (redacted output): the
// config is wrong, nothing was installed.
type CheckError struct{ Msg string }

func (e *CheckError) Error() string { return e.Msg }

func (s *Supervisor) writeTmp(cfg []byte) (string, error) {
	dir := filepath.Dir(s.ConfigPath)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	f, err := os.CreateTemp(dir, ".config-*.json")
	if err != nil {
		return "", err
	}
	if _, err := f.Write(cfg); err != nil {
		f.Close()
		os.Remove(f.Name())
		return "", err
	}
	if err := f.Close(); err != nil {
		os.Remove(f.Name())
		return "", err
	}
	return f.Name(), nil
}

// Check validates cfg with `sing-box check`; ConfigPath is untouched.
func (s *Supervisor) Check(cfg []byte) error {
	tmp, err := s.writeTmp(cfg)
	if err != nil {
		return err
	}
	defer os.Remove(tmp)
	return s.checkFile(tmp)
}

// Apply validates cfg, installs it atomically, then reloads (SIGHUP) or starts.
// A process younger than 2s (it may not have installed its signal handlers yet)
// is restarted instead of signalled. Callers must SetSecrets on Redact before
// Apply so that check errors and logs are already scrubbed.
func (s *Supervisor) Apply(cfg []byte) error {
	s.init()
	s.opMu.Lock()
	defer s.opMu.Unlock()
	tmp, err := s.writeTmp(cfg)
	if err != nil {
		return err
	}
	if err := s.checkFile(tmp); err != nil {
		os.Remove(tmp)
		return err
	}
	// the running config is kept as .prev until the new one proves it starts
	prev := s.prevPath()
	hadPrev := os.Rename(s.ConfigPath, prev) == nil
	if err := os.Rename(tmp, s.ConfigPath); err != nil {
		os.Remove(tmp)
		if hadPrev {
			os.Rename(prev, s.ConfigPath)
		}
		return err
	}
	if !hadPrev {
		os.Remove(prev)
	}
	s.mu.Lock()
	s.applied = time.Now()
	c := s.cur
	if c == nil {
		s.stopped = false
		err = s.startLocked()
		s.mu.Unlock()
		if err == nil {
			s.Logf("config applied, sing-box started")
		}
		return err
	}
	if time.Since(c.started) < youngProcess {
		s.stopped = true // the exit below is intentional, not a crash
		s.mu.Unlock()
		s.terminate(c)
		s.mu.Lock()
		s.stopped = false
		err = s.startLocked()
		s.mu.Unlock()
		if err == nil {
			s.Logf("config applied, sing-box restarted")
		}
		return err
	}
	s.stopped = false
	err = c.cmd.Process.Signal(syscall.SIGHUP)
	s.mu.Unlock()
	if errors.Is(err, os.ErrProcessDone) {
		<-c.done // reaper is finishing; then start with the installed file
		s.mu.Lock()
		s.stopped = false
		err = s.startLocked()
		s.mu.Unlock()
		if err == nil {
			s.Logf("config applied, sing-box started")
		}
		return err
	}
	if err != nil {
		return fmt.Errorf("reload: %w", err)
	}
	s.Logf("config applied, reload requested")
	return nil
}

func (s *Supervisor) prevPath() string { return s.ConfigPath + ".prev" }

// rollbackLocked puts the previous config back when the process died right
// after an Apply. It reports whether it did; s.mu must be held.
func (s *Supervisor) rollbackLocked() bool {
	if s.applied.IsZero() || time.Since(s.applied) > rollbackWindow {
		return false
	}
	s.applied = time.Time{}
	if err := os.Rename(s.prevPath(), s.ConfigPath); err != nil {
		return false // first config ever, or nothing kept: plain restart
	}
	return true
}

// startLocked launches the process; s.mu must be held.
func (s *Supervisor) startLocked() error {
	s.init()
	if s.cur != nil {
		return nil
	}
	cmd := exec.Command(s.Bin, "run", "-c", s.ConfigPath)
	w := &lineWriter{s: s}
	cmd.Stdout, cmd.Stderr = w, w
	cmd.WaitDelay = 5 * time.Second
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("start sing-box: %w", err)
	}
	p := &proc{cmd: cmd, started: time.Now(), done: make(chan struct{})}
	s.cur = p
	go func() {
		cmd.Wait()
		w.flush()
		s.mu.Lock()
		if s.cur == p {
			s.cur = nil
		}
		stopped := s.stopped
		s.mu.Unlock()
		close(p.done)
		if !stopped {
			select {
			case s.exited <- time.Since(p.started):
			default:
			}
		}
	}()
	return nil
}

// terminate stops p (SIGTERM, then Kill after a grace period) and waits for it.
func (s *Supervisor) terminate(p *proc) {
	p.cmd.Process.Signal(syscall.SIGTERM)
	select {
	case <-p.done:
	case <-time.After(stopGrace):
		p.cmd.Process.Kill()
		<-p.done
	}
}

// Stop terminates the process and suppresses restarts until the next Apply.
func (s *Supervisor) Stop() {
	s.opMu.Lock()
	defer s.opMu.Unlock()
	s.mu.Lock()
	s.stopped = true
	p := s.cur
	s.mu.Unlock()
	if p != nil {
		s.terminate(p)
	}
}

// Run keeps the process alive: restarts it after an unexpected exit with
// backoff 1s..30s (reset after 60s of healthy uptime). Blocks until ctx ends.
func (s *Supervisor) Run(ctx context.Context) {
	s.init()
	backoff := backoffMin
	for {
		select {
		case <-ctx.Done():
			s.Stop()
			return
		case up := <-s.exited:
			if up >= healthyAfter {
				backoff = backoffMin
			}
			s.mu.Lock()
			rolled := s.rollbackLocked()
			s.mu.Unlock()
			if rolled {
				s.Logf("the new config failed to start; rolled back to the previous one")
				if s.OnRollback != nil {
					s.OnRollback()
				}
				backoff = backoffMin
			}
			s.Logf("sing-box exited unexpectedly, restart in %s", backoff)
			select {
			case <-ctx.Done():
				s.Stop()
				return
			case <-time.After(backoff):
			}
			if backoff *= 2; backoff > backoffMax {
				backoff = backoffMax
			}
			s.mu.Lock()
			var err error
			if !s.stopped {
				err = s.startLocked()
			}
			s.mu.Unlock()
			if err != nil {
				s.Logf("restart failed: %v", err)
				select {
				case s.exited <- 0:
				default:
				}
			}
		}
	}
}

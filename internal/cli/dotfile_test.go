package cli

import (
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

func TestFindDotfile(t *testing.T) {
	root := t.TempDir()
	deep := filepath.Join(root, "a", "b")
	if err := os.MkdirAll(deep, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, ".porthole"), []byte("# comment\n\n  profile   =   office-1  # tail\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	path, profile, ok, err := FindDotfile(deep)
	if err != nil || !ok || profile != "office-1" || path != filepath.Join(root, ".porthole") {
		t.Fatalf("got %q %q %v %v", path, profile, ok, err)
	}
}

func TestFindDotfileQuoted(t *testing.T) {
	root := t.TempDir()
	for _, body := range []string{"profile = \"office\"\n", "profile = 'office'  # tail\n", "profile=\"office\""} {
		os.WriteFile(filepath.Join(root, ".porthole"), []byte(body), 0o644)
		if _, profile, ok, err := FindDotfile(root); err != nil || !ok || profile != "office" {
			t.Errorf("%q: got %q %v %v", body, profile, ok, err)
		}
	}
	for _, body := range []string{"profile = \"office'\n", "profile = \"\"office\"\"\n", "profile = \"\n"} {
		os.WriteFile(filepath.Join(root, ".porthole"), []byte(body), 0o644)
		if _, _, _, err := FindDotfile(root); err == nil {
			t.Errorf("%q: want error", body)
		}
	}
}

func TestFindDotfileBadSlug(t *testing.T) {
	root := t.TempDir()
	for _, body := range []string{"profile = Bad Slug\n", "profile =\n", "nothing here\n", "profile = ../x\n"} {
		os.WriteFile(filepath.Join(root, ".porthole"), []byte(body), 0o644)
		if _, _, _, err := FindDotfile(root); err == nil {
			t.Errorf("%q: want error", body)
		}
	}
}

func TestFindDotfileNone(t *testing.T) {
	_, _, ok, err := FindDotfile(t.TempDir())
	if err != nil || ok {
		t.Fatalf("ok=%v err=%v", ok, err)
	}
}

func TestFindDotfileNotRegular(t *testing.T) {
	root := t.TempDir()
	fifo := filepath.Join(root, ".porthole")
	if err := syscall.Mkfifo(fifo, 0o644); err != nil {
		t.Skip(err)
	}
	done := make(chan error, 1)
	go func() { _, _, _, err := FindDotfile(root); done <- err }()
	select {
	case err := <-done:
		if err == nil {
			t.Error("fifo: want error")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("FindDotfile blocked on a FIFO")
	}
	os.Remove(fifo)
	if err := os.Symlink("/dev/zero", fifo); err != nil {
		t.Fatal(err)
	}
	if _, _, _, err := FindDotfile(root); err == nil {
		t.Error("device symlink: want error")
	}
}

func TestDotfileTunnelAndLegacyProfile(t *testing.T) {
	for body, want := range map[string]string{
		"tunnel = office\n":             "office",
		"profile = office\n":            "office",
		"# x\n  tunnel='a-1' # y\n":     "a-1",
		"\uFEFFtunnel = office\n":       "office",
		"\uFEFF# c\nprofile = office\n": "office",
	} {
		d := t.TempDir()
		os.WriteFile(filepath.Join(d, ".porthole"), []byte(body), 0o644)
		_, got, ok, err := FindDotfile(d)
		if err != nil || !ok || got != want {
			t.Errorf("%q: %q %v %v", body, got, ok, err)
		}
	}
	d := t.TempDir()
	os.WriteFile(filepath.Join(d, ".porthole"), []byte("tunnels = office\n"), 0o644)
	if _, _, _, err := FindDotfile(d); err == nil || !strings.Contains(err.Error(), "tunnel = <name>") {
		t.Errorf("bad key: %v", err)
	}
}

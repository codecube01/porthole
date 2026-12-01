package snippets

import (
	"testing"

	"github.com/codecube01/porthole/internal/state"
)

func TestLaunchCommand(t *testing.T) {
	cases := []struct {
		name, browser, os, profile string
		port                       int
		prefs                      state.LaunchPrefs
		want                       string
	}{
		{"mac default", "chrome", "mac", "office", 1080, state.LaunchPrefs{},
			`open -na "Google Chrome" --args --user-data-dir="$HOME/.porthole/browsers/office-chrome" --proxy-server="socks5://127.0.0.1:1080"`},
		{"mac extra and dir", "chrome", "mac", "office", 1080,
			state.LaunchPrefs{UserDataDir: "/x/y", ExtraArgs: "--remote-debugging-port=9222"},
			`open -na "Google Chrome" --args --user-data-dir="/x/y" --proxy-server="socks5://127.0.0.1:1080" --remote-debugging-port=9222`},
		{"linux default", "chrome", "linux", "office", 1080, state.LaunchPrefs{},
			`google-chrome --user-data-dir="$HOME/.porthole/browsers/office-chrome" --proxy-server="socks5://127.0.0.1:1080"`},
		{"brave mac", "brave", "mac", "p", 1081, state.LaunchPrefs{},
			`open -na "Brave Browser" --args --user-data-dir="$HOME/.porthole/browsers/p-brave" --proxy-server="socks5://127.0.0.1:1081"`},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, err := LaunchCommand(c.browser, c.os, c.profile, c.port, c.prefs)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if got != c.want {
				t.Errorf("got\n%s\nwant\n%s", got, c.want)
			}
		})
	}
}

func TestLaunchCommandErrors(t *testing.T) {
	cases := []struct{ name, browser, os string }{
		{"linux without binary", "arc", "linux"},
		{"comet linux without binary", "comet", "linux"},
		{"unknown browser", "opera", "mac"},
		{"unknown os", "chrome", "windows"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got, err := LaunchCommand(c.browser, c.os, "office", 1080, state.LaunchPrefs{}); err == nil {
				t.Errorf("expected error, got %q", got)
			}
		})
	}
}

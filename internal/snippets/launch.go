package snippets

import (
	"fmt"
	"strconv"

	"github.com/codecube01/porthole/internal/state"
)

// Browser is a Chromium-family browser known to the launch snippets.
// MacApp is the application name for `open -na`; LinuxBin is the executable
// (empty when the browser has no Linux build we know of).
type Browser struct{ ID, Title, MacApp, LinuxBin string }

// Browsers lists the supported browsers in display order.
var Browsers = []Browser{
	{"chrome", "Google Chrome", "Google Chrome", "google-chrome"},
	{"comet", "Comet", "Comet", ""},
	{"chromium", "Chromium", "Chromium", "chromium"},
	{"brave", "Brave", "Brave Browser", "brave-browser"},
	{"arc", "Arc", "Arc", ""},
}

// LaunchCommand returns a shell command that starts a separate instance of
// browserID with its own user-data-dir, routed through the profile's SOCKS
// port. osName is "mac" or "linux". The default user-data-dir is
// $HOME/.porthole/browsers/<profile>-<browserID>, left unexpanded for the
// shell; prefs.UserDataDir replaces it verbatim and prefs.ExtraArgs is
// appended at the end.
func LaunchCommand(browserID, osName, profile string, port int, prefs state.LaunchPrefs) (string, error) {
	b, ok := findBrowser(browserID)
	if !ok {
		return "", fmt.Errorf("unknown browser %q", browserID)
	}
	dir := prefs.UserDataDir
	if dir == "" {
		dir = "$HOME/.porthole/browsers/" + profile + "-" + browserID
	}
	args := fmt.Sprintf(`--user-data-dir="%s" --proxy-server="socks5://127.0.0.1:%s"`, dir, strconv.Itoa(port))

	var cmd string
	switch osName {
	case "mac":
		cmd = fmt.Sprintf(`open -na "%s" --args %s`, b.MacApp, args)
	case "linux":
		if b.LinuxBin == "" {
			return "", fmt.Errorf("browser %q has no linux binary", browserID)
		}
		cmd = b.LinuxBin + " " + args
	default:
		return "", fmt.Errorf("unknown os %q", osName)
	}
	if prefs.ExtraArgs != "" {
		cmd += " " + prefs.ExtraArgs
	}
	return cmd, nil
}

func findBrowser(id string) (Browser, bool) {
	for _, b := range Browsers {
		if b.ID == id {
			return b, true
		}
	}
	return Browser{}, false
}

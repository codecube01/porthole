// Package version holds the build version shared by portholed and the CLI.
package version

import (
	"runtime/debug"
	"strings"
)

// Version is set at build time: -ldflags "-X github.com/codecube01/porthole/internal/version.Version=v0.1.0".
var Version = "dev"

// String returns the version without the tag's "v" prefix. Without ldflags it
// falls back to the module version recorded by `go install …@vX.Y.Z`.
func String() string {
	module := ""
	if info, ok := debug.ReadBuildInfo(); ok {
		module = info.Main.Version
	}
	return resolve(Version, module)
}

func resolve(ldflag, module string) string {
	v := ldflag
	if v == "dev" && module != "" && module != "(devel)" {
		v = module
	}
	return strings.TrimPrefix(v, "v")
}

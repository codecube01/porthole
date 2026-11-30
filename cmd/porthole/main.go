// Command porthole is the host CLI: per-directory proxy env hook for the shell.
package main

import (
	"os"

	"porthole/internal/cli"
)

func main() {
	os.Exit(cli.Run(os.Args[1:], cli.EnvMap(), os.Stdout, os.Stderr))
}

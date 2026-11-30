// Package web embeds the built single-page UI.
package web

import (
	"embed"
	"io/fs"
)

//go:embed all:dist
var dist embed.FS

// DistFS is the UI build output (web/dist) rooted at its top.
var DistFS fs.FS

func init() {
	sub, err := fs.Sub(dist, "dist")
	if err != nil {
		panic(err)
	}
	DistFS = sub
}

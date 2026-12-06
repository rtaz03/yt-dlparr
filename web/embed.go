// Package web embeds the built single-page UI so the server binary can
// serve it without files on disk.
//
// The UI is built into web/dist by the web toolchain. The directory holds a
// .gitkeep so the embed compiles on a clean clone before any build has run.
package web

import (
	"embed"
	"io/fs"
)

// Dist holds web/dist, including dotfiles such as .gitkeep.
//
//go:embed all:dist
var Dist embed.FS

// FS returns the built UI rooted at web/dist, so index.html is at the root.
//
// fs.Sub can only fail on an invalid path, and "dist" is a constant valid
// path, so a failure is a programming error and FS panics rather than
// returning an error every caller would have to ignore.
func FS() fs.FS {
	sub, err := fs.Sub(Dist, "dist")
	if err != nil {
		panic("web: fs.Sub(Dist, \"dist\"): " + err.Error())
	}
	return sub
}

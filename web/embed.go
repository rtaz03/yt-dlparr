package web

import (
	"embed"
	"io/fs"
)

//go:embed all:dist
var Dist embed.FS

func FS() fs.FS {
	sub, err := fs.Sub(Dist, "dist")
	if err != nil {
		panic("web: fs.Sub(Dist, \"dist\"): " + err.Error())
	}
	return sub
}

// Package web carries the built admin panel inside the binary.
package web

import (
	"embed"
	"io/fs"
)

// all: keeps .gitkeep, so the package builds before the panel does.
//
//go:embed all:dist
var files embed.FS

// Dist is the output of "npm --prefix web run build".
func Dist() fs.FS {
	dist, err := fs.Sub(files, "dist")
	if err != nil {
		panic(err) // the path is fixed at compile time
	}
	return dist
}

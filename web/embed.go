// Package web embarque l'interface construite dans le binaire.
package web

import (
	"embed"
	"io/fs"
)

//go:embed all:build
var build embed.FS

func Files() fs.FS {
	f, err := fs.Sub(build, "build")
	if err != nil {
		panic(err)
	}
	return f
}

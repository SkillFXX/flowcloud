// Package web embarque l'interface construite dans le binaire.
package web

import (
	"embed"
	"io/fs"
)

//go:embed all:build
var build embed.FS

//go:embed src/locales/*.json
var locales embed.FS

// Locales donne les fichiers de traduction (le serveur y lit quelques noms, comme celui du dossier WebDAV).
func Locales() fs.FS {
	f, err := fs.Sub(locales, "src/locales")
	if err != nil {
		panic(err)
	}
	return f
}

func Files() fs.FS {
	f, err := fs.Sub(build, "build")
	if err != nil {
		panic(err)
	}
	return f
}

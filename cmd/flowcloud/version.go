package main

import "runtime/debug"

// revision est le commit installé. L'image Docker le fixe à la construction ; une compilation
// dans le dépôt le trouve toute seule. Vide : pas de vérification des mises à jour.
var revision string

// released est la date de ce commit (RFC 3339), fixée de la même façon.
var released string

func installed() (commit, date string) {
	if revision != "" {
		return revision, released
	}
	if info, ok := debug.ReadBuildInfo(); ok {
		for _, s := range info.Settings {
			switch s.Key {
			case "vcs.revision":
				commit = s.Value
			case "vcs.time":
				date = s.Value
			}
		}
	}
	return commit, date
}

package main

import "runtime/debug"

// revision est le commit installé. L'image Docker le fixe à la construction ; une compilation
// dans le dépôt le trouve toute seule. Vide : pas de vérification des mises à jour.
var revision string

func installed() string {
	if revision != "" {
		return revision
	}
	if info, ok := debug.ReadBuildInfo(); ok {
		for _, s := range info.Settings {
			if s.Key == "vcs.revision" {
				return s.Value
			}
		}
	}
	return ""
}

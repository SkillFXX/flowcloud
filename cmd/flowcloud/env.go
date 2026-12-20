package main

import (
	"os"
	"strings"
)

// loadEnv lit un fichier .env (CLE=valeur) sans écraser l'environnement existant.
func loadEnv(file string) {
	b, err := os.ReadFile(file)
	if err != nil {
		return
	}
	for _, line := range strings.Split(string(b), "\n") {
		k, v, ok := strings.Cut(strings.TrimSpace(line), "=")
		if _, set := os.LookupEnv(k); ok && !set && !strings.HasPrefix(k, "#") {
			os.Setenv(k, v)
		}
	}
}

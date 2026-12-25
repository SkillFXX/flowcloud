package main

import (
	"os"
	"slices"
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

// installedServices dit ce qui est installé avec FlowCloud, et où le joindre. Dans Docker, FLOWCLOUD_SERVICES reprend
// COMPOSE_PROFILES ; TIKA_URL et ONLYOFFICE_INTERNAL_URL ne servent qu'à désigner un service installé ailleurs.
func installedServices() (services []string, tika, officeInternal string) {
	list, docker := os.LookupEnv("FLOWCLOUD_SERVICES")
	services = strings.FieldsFunc(list, func(r rune) bool { return r == ',' || r == ' ' })
	tika, officeInternal = os.Getenv("TIKA_URL"), os.Getenv("ONLYOFFICE_INTERNAL_URL")
	switch {
	case tika == "off":
		tika = ""
	case tika == "" && slices.Contains(services, "tika"):
		tika = "http://tika:9998"
	case tika == "" && !docker:
		tika = "http://127.0.0.1:9998" // développement
	}
	if officeInternal == "" && slices.Contains(services, "onlyoffice") {
		officeInternal = "http://onlyoffice"
	}
	return services, tika, officeInternal
}

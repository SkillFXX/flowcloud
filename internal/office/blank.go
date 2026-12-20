package office

import (
	"embed"
	"strings"
)

//go:embed templates
var templates embed.FS

// Blank renvoie un document vide pour les extensions que l'on sait créer.
func Blank(ext string) ([]byte, bool) {
	b, err := templates.ReadFile("templates/blank." + strings.ToLower(ext))
	return b, err == nil
}

package api

import (
	"strings"
	"testing"
)

// Le module Dessins : actif par défaut, coupé à chaud, et un dessin est un fichier comme un autre.
func TestDrawModule(t *testing.T) {
	newClient, _ := setupTest(t)
	alice := newClient()
	alice.want(204, "POST", "/api/setup", map[string]any{"email": "alice@test.fr", "password": "test-password-123"})
	if out := alice.want(200, "GET", "/api/status", nil); !strings.Contains(out, `"draw":true`) {
		t.Errorf("statut : %s", out)
	}
	// Création vide, puis enregistrement du JSON par l'éditeur de texte.
	alice.want(201, "POST", "/api/spaces/1/documents", map[string]any{"path": "plan.excalidraw"})
	scene := `{"type":"excalidraw","version":2,"elements":[],"appState":{},"files":{}}`
	alice.want(204, "PUT", "/api/spaces/1/text?path=plan.excalidraw", scene)
	settings := map[string]any{"workers": 1, "threads": 1, "documents": 1, "languages": "fra", "content": true, "draw": false}
	alice.want(204, "PUT", "/api/settings", settings)
	if out := alice.want(200, "GET", "/api/status", nil); !strings.Contains(out, `"draw":false`) {
		t.Errorf("statut après coupure : %s", out)
	}
	// Désactiver ne supprime rien.
	if out := alice.want(200, "GET", "/api/spaces/1/content?path=plan.excalidraw", nil); out != scene {
		t.Errorf("contenu : %s", out)
	}
	delete(settings, "draw") // absent : inchangé
	alice.want(204, "PUT", "/api/settings", settings)
	if out := alice.want(200, "GET", "/api/status", nil); !strings.Contains(out, `"draw":false`) {
		t.Errorf("statut inchangé : %s", out)
	}
}

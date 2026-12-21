package api

import (
	"context"
	"strings"
	"testing"
)

var baseSettings = map[string]any{"workers": 1, "threads": 1, "documents": 1, "languages": "fra", "content": true}

func with(extra map[string]any) map[string]any {
	out := map[string]any{}
	for k, v := range baseSettings {
		out[k] = v
	}
	for k, v := range extra {
		out[k] = v
	}
	return out
}

// L'administrateur désactive la photothèque : plus d'espace de photos ni de galeries ; réactivable.
func TestModulePhotos(t *testing.T) {
	newClient, _ := setupTest(t)
	admin := newClient()
	admin.want(204, "POST", "/api/setup", map[string]any{"email": "admin@test.fr", "password": "test-password-123"})
	if out := admin.want(200, "GET", "/api/spaces", nil); !strings.Contains(out, `"photos"`) {
		t.Fatalf("espaces : %s", out)
	}
	admin.want(204, "PUT", "/api/settings", with(map[string]any{"photos": false}))
	if out := admin.want(200, "GET", "/api/settings", nil); !strings.Contains(out, `"photos":false`) {
		t.Errorf("réglages : %s", out)
	}
	if out := admin.want(200, "GET", "/api/status", nil); !strings.Contains(out, `"photos":false`) {
		t.Errorf("statut : %s", out)
	}
	if out := admin.want(200, "GET", "/api/spaces", nil); strings.Contains(out, `"photos"`) || !strings.Contains(out, `"files"`) {
		t.Errorf("espaces : %s", out)
	}
	admin.want(404, "POST", "/api/galleries", map[string]any{"name": "Vacances"})
	admin.want(404, "GET", "/api/spaces/2/timeline", nil)
	admin.want(201, "POST", "/api/users", map[string]any{"email": "bob@test.fr", "password": "test-password-123"})
	// Une mise à jour sans « photos » ne touche pas au choix.
	admin.want(204, "PUT", "/api/settings", with(nil))
	if out := admin.want(200, "GET", "/api/spaces", nil); strings.Contains(out, `"photos"`) {
		t.Errorf("espaces : %s", out)
	}
	admin.want(204, "PUT", "/api/settings", with(map[string]any{"photos": true}))
	if out := admin.want(200, "GET", "/api/spaces", nil); !strings.Contains(out, `"photos"`) {
		t.Errorf("espaces : %s", out)
	}
}

// Un service absent ou qui ne répond pas : le module est indisponible, sans erreur.
func TestModuleUnavailable(t *testing.T) {
	state := stateUnconfigured
	newClient, _ := setupTest(t, func(s *Server) { s.ContentState = func(context.Context) string { return state } })
	admin := newClient()
	admin.want(204, "POST", "/api/setup", map[string]any{"email": "admin@test.fr", "password": "test-password-123"})
	admin.want(201, "POST", "/api/spaces/1/documents", map[string]any{"path": "rapport.docx"})
	if out := admin.want(200, "GET", "/api/status", nil); !strings.Contains(out, `"content":false`) || !strings.Contains(out, `"office":false`) {
		t.Errorf("statut : %s", out)
	}
	if out := admin.want(200, "GET", "/api/settings", nil); !strings.Contains(out, `"content":"unconfigured"`) || !strings.Contains(out, `"office":"unconfigured"`) {
		t.Errorf("modules : %s", out)
	}
	if out := admin.want(200, "GET", "/api/search/status", nil); !strings.Contains(out, `"pending":0`) || !strings.Contains(out, `"down":false`) {
		t.Errorf("recherche : %s", out)
	}
	state = stateDown
	if out := admin.want(200, "GET", "/api/status", nil); !strings.Contains(out, `"content":true`) {
		t.Errorf("statut : %s", out)
	}
	if out := admin.want(200, "GET", "/api/search/status", nil); !strings.Contains(out, `"down":true`) {
		t.Errorf("recherche : %s", out)
	}
	// Désactivé par l'administrateur : plus de recherche dans le contenu, même si le service répond.
	state = stateOK
	admin.want(204, "PUT", "/api/settings", with(map[string]any{"content": false}))
	if out := admin.want(200, "GET", "/api/status", nil); !strings.Contains(out, `"content":false`) {
		t.Errorf("statut : %s", out)
	}
}

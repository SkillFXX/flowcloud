package api

import (
	"context"
	"strings"
	"testing"

	"flowcloud/internal/office"
)

var baseSettings = map[string]any{"documents": 1, "languages": "fra", "content": true}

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

// Réglages : réservés à l'administrateur, valeurs vérifiées.
func TestSettings(t *testing.T) {
	newClient, _ := setupTest(t)
	admin, bob := newClient(), newClient()
	const pw = "test-password-123"
	admin.want(204, "POST", "/api/setup", map[string]any{"email": "admin@test.fr", "password": pw})
	admin.want(201, "POST", "/api/users", map[string]any{"email": "bob@test.fr", "password": pw})
	bob.want(204, "POST", "/api/login", map[string]any{"email": "bob@test.fr", "password": pw})
	bob.want(403, "GET", "/api/settings", nil)
	bob.want(403, "PUT", "/api/settings", with(nil))
	admin.want(400, "PUT", "/api/settings", with(map[string]any{"documents": 0}))
	admin.want(400, "PUT", "/api/settings", with(map[string]any{"languages": "fra+xyz"}))
	admin.want(204, "PUT", "/api/settings", with(map[string]any{"documents": 2, "languages": "fra+deu", "ocr": false}))
	if out := admin.want(200, "GET", "/api/settings", nil); !strings.Contains(out, `"documents":2`) || !strings.Contains(out, `"fra+deu"`) || !strings.Contains(out, `"ocr":false`) {
		t.Errorf("réglages : %s", out)
	}
}

// Un service absent ou qui ne répond pas : le module est indisponible, sans erreur.
func TestModuleUnavailable(t *testing.T) {
	state := stateMissing
	newClient, _ := setupTest(t, func(s *Server) { s.ContentState = func(context.Context) string { return state } })
	admin := newClient()
	admin.want(204, "POST", "/api/setup", map[string]any{"email": "admin@test.fr", "password": "test-password-123"})
	admin.want(201, "POST", "/api/spaces/1/documents", map[string]any{"path": "rapport.docx"})
	if out := admin.want(200, "GET", "/api/status", nil); !strings.Contains(out, `"content":false`) || !strings.Contains(out, `"office":false`) {
		t.Errorf("statut : %s", out)
	}
	if out := admin.want(200, "GET", "/api/settings", nil); !strings.Contains(out, `"content":"missing"`) || !strings.Contains(out, `"office":"missing"`) {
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

// L'adresse d'OnlyOffice se règle dans l'administration ; celle du .env des anciennes versions est reprise une fois.
func TestOfficeAddress(t *testing.T) {
	var server *Server
	newClient, _ := setupTest(t, func(s *Server) {
		server = s
		s.Services = []string{"onlyoffice"}
		s.Office = office.Config{Secret: "secret", PublicURL: "http://flowcloud.invalid"}
	})
	admin := newClient()
	admin.want(204, "POST", "/api/setup", map[string]any{"email": "admin@test.fr", "password": "test-password-123"})
	get := func() string { return admin.want(200, "GET", "/api/settings", nil) }
	if out := get(); !strings.Contains(out, `"office":"unconfigured"`) || !strings.Contains(out, `"services":["onlyoffice"]`) {
		t.Errorf("installé, sans adresse : %s", out)
	}
	server.Office.URL = "http://ancien.test"
	for range 2 {
		if err := server.ImportOfficeURL(t.Context()); err != nil {
			t.Fatal(err)
		}
		server.forgetChoices()
		if out := get(); !strings.Contains(out, `"officeURL":"http://ancien.test"`) {
			t.Errorf("adresse reprise : %s", out)
		}
	}
	admin.want(400, "PUT", "/api/settings", with(map[string]any{"officeURL": "javascript:alert(1)"}))
	admin.want(204, "PUT", "/api/settings", with(map[string]any{"officeURL": " https://bureau.test "}))
	if err := server.ImportOfficeURL(t.Context()); err != nil {
		t.Fatal(err)
	}
	server.forgetChoices()
	if out := get(); !strings.Contains(out, `"officeURL":"https://bureau.test"`) {
		t.Errorf("adresse réglée : %s", out)
	}
}

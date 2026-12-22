package api

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestTurnstile(t *testing.T) {
	// Faux Cloudflare : seul le jeton « bon » réussit, avec la bonne clé secrète.
	cf := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r.ParseForm()
		ok := r.PostForm.Get("response") == "bon" && r.PostForm.Get("secret") == "cle-secrete"
		w.Write([]byte(map[bool]string{true: `{"success":true}`, false: `{"success":false}`}[ok]))
	}))
	defer cf.Close()
	newClient, _ := setupTest(t, func(s *Server) { s.TurnstileURL = cf.URL })
	admin, anon := newClient(), newClient()
	const pw = "test-password-123"
	admin.want(204, "POST", "/api/setup", map[string]any{"email": "admin@test.fr", "password": pw})
	login := func(token string) int {
		code, _ := anon.do("POST", "/api/login", map[string]any{"email": "admin@test.fr", "password": pw, "turnstile": token})
		return code
	}
	if login("") != 204 {
		t.Fatal("sans Turnstile, la connexion doit passer")
	}
	settings := map[string]any{"workers": 1, "threads": 1, "documents": 1, "languages": "fra", "content": true,
		"turnstile": true, "turnstileSite": "site-public", "turnstileSecret": "cle-secrete"}
	admin.want(204, "PUT", "/api/settings", settings)
	// La clé secrète ne ressort jamais.
	out := admin.want(200, "GET", "/api/settings", nil)
	if strings.Contains(out, "cle-secrete") || !strings.Contains(out, `"turnstileSecretSet":true`) {
		t.Errorf("réglages : %s", out)
	}
	if out := anon.want(200, "GET", "/api/status", nil); !strings.Contains(out, `"turnstile":"site-public"`) || strings.Contains(out, "cle-secrete") {
		t.Errorf("statut : %s", out)
	}
	if got := login(""); got != 400 {
		t.Errorf("sans jeton : %d", got)
	}
	if got := login("mauvais"); got != 400 {
		t.Errorf("mauvais jeton : %d", got)
	}
	if got := login("bon"); got != 204 {
		t.Errorf("bon jeton : %d", got)
	}
	// Mettre à jour sans renvoyer la clé la garde.
	delete(settings, "turnstileSecret")
	admin.want(204, "PUT", "/api/settings", settings)
	if got := login("bon"); got != 204 {
		t.Errorf("clé conservée : %d", got)
	}
	// Clés incomplètes : la vérification n'est pas appliquée (sinon plus personne n'entrerait).
	settings["turnstileSite"] = ""
	admin.want(204, "PUT", "/api/settings", settings)
	if out := anon.want(200, "GET", "/api/status", nil); strings.Contains(out, `"turnstile"`) {
		t.Errorf("statut sans clé : %s", out)
	}
	if got := login(""); got != 204 {
		t.Errorf("clé de site vide : %d", got)
	}
	// Secours : la variable d'environnement coupe la vérification.
	settings["turnstileSite"] = "site-public"
	admin.want(204, "PUT", "/api/settings", settings)
	t.Setenv("FLOWCLOUD_TURNSTILE", "off")
	if got := login(""); got != 204 {
		t.Errorf("désactivation d'urgence : %d", got)
	}
}

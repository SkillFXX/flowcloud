package api

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
)

func TestAISummary(t *testing.T) {
	var asked atomic.Int32
	var sent atomic.Value
	model := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer cle-ia" {
			http.Error(w, "clé", http.StatusUnauthorized)
			return
		}
		switch r.URL.Path {
		case "/v1/models":
			w.Write([]byte(`{"data":[{"id":"models/gemini-x"},{"id":"llama3"}]}`))
		case "/v1/chat/completions":
			asked.Add(1)
			b, _ := io.ReadAll(r.Body)
			sent.Store(string(b))
			w.Write([]byte(`{"choices":[{"message":{"role":"assistant","content":"  Un résumé court.  "}}]}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer model.Close()
	newClient, data := setupTest(t)
	alice, bob := newClient(), newClient()
	const pw = "test-password-123"
	alice.want(204, "POST", "/api/setup", map[string]any{"email": "alice@test.fr", "password": pw})
	alice.want(201, "POST", "/api/users", map[string]any{"email": "bob@test.fr", "password": pw})
	bob.want(204, "POST", "/api/login", map[string]any{"email": "bob@test.fr", "password": pw})
	root := filepath.Join(data, "files", "alice")
	os.WriteFile(filepath.Join(root, "rapport.txt"), []byte("Le chantier avance. Livraison prévue en mars."), 0o640)
	os.WriteFile(filepath.Join(root, "binaire.bin"), []byte{0, 1, 2, 3}, 0o640)

	// Désactivée : introuvable.
	alice.want(404, "POST", "/api/spaces/1/summary?path=rapport.txt", nil)
	settings := map[string]any{"workers": 1, "threads": 1, "documents": 1, "languages": "fra", "content": true,
		"ai": true, "aiProvider": "custom", "aiURL": model.URL + "/v1", "aiModel": "llama3", "aiKey": "cle-ia"}
	alice.want(400, "PUT", "/api/settings", with2(settings, "aiURL", "ftp://x"))
	alice.want(400, "PUT", "/api/settings", with2(settings, "aiProvider", "inconnu"))
	alice.want(204, "PUT", "/api/settings", settings)
	out := alice.want(200, "GET", "/api/settings", nil)
	if strings.Contains(out, "cle-ia") || !strings.Contains(out, `"aiKeySet":true`) || !strings.Contains(out, `"ai":"ok"`) {
		t.Errorf("réglages : %s", out)
	}
	if out := alice.want(200, "GET", "/api/status", nil); !strings.Contains(out, `"ai":true`) {
		t.Errorf("statut : %s", out)
	}
	var models []string
	json.Unmarshal([]byte(alice.want(200, "GET", "/api/ai/models", nil)), &models)
	if len(models) != 2 || models[0] != "gemini-x" {
		t.Errorf("modèles : %v", models)
	}
	bob.want(403, "GET", "/api/ai/models", nil)

	out = alice.want(200, "POST", "/api/spaces/1/summary?path=rapport.txt", nil)
	if !strings.Contains(out, `"summary":"Un résumé court."`) {
		t.Errorf("résumé : %s", out)
	}
	if body, _ := sent.Load().(string); !strings.Contains(body, "Livraison prévue en mars") || !strings.Contains(body, `"model":"llama3"`) {
		t.Errorf("requête au modèle : %s", body)
	}
	// Pas de fichier illisible, ni celui d'un autre.
	alice.want(422, "POST", "/api/spaces/1/summary?path=binaire.bin", nil)
	bob.want(404, "POST", "/api/spaces/1/summary?path=rapport.txt", nil)
	if asked.Load() != 1 {
		t.Errorf("appels au modèle : %d", asked.Load())
	}
	if got := upstreamReason([]byte(`[{"error":{"message":"models/x is not\n found"}}]`)); got != " : models/x is not found" {
		t.Errorf("motif : %q", got)
	}
	// Service injoignable : indisponible, pas d'erreur ailleurs.
	model.Close()
	settings["aiURL"] = "http://127.0.0.1:1/v1"
	alice.want(204, "PUT", "/api/settings", settings)
	if out := alice.want(200, "GET", "/api/status", nil); !strings.Contains(out, `"ai":false`) {
		t.Errorf("statut : %s", out)
	}
}

func with2(m map[string]any, k string, v any) map[string]any {
	out := map[string]any{}
	for a, b := range m {
		out[a] = b
	}
	out[k] = v
	return out
}

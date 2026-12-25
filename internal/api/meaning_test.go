package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"flowcloud/internal/index"
)

func TestSplitText(t *testing.T) {
	long := strings.Repeat("été mot ", 1000)
	got := splitText(long)
	if len(got) < 7 || got[1].start >= chunkRunes || len(splitText("  \n ")) != 0 || len(splitText(strings.Repeat("a", 500_000))) != maxChunks {
		t.Errorf("découpage : %d passages", len(got))
	}
	r := []rune(long)
	if !strings.HasPrefix(string(r[got[1].start:]), got[1].text[:20]) && !strings.HasPrefix(strings.TrimSpace(string(r[got[1].start:])), got[1].text[:20]) {
		t.Error("la position ne correspond pas au passage")
	}
}

func TestSearchMeaning(t *testing.T) {
	// Faux modèle : une dimension par thème, plus une constante.
	themes := [][]string{{"chaudière", "chauffage", "radiateur"}, {"vacances", "plage", "voyage"}}
	refuse := 0
	model := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/embeddings" {
			w.Write([]byte(`{"data":[]}`))
			return
		}
		if refuse != 0 {
			w.WriteHeader(refuse)
			return
		}
		var in struct{ Input []string }
		json.NewDecoder(r.Body).Decode(&in)
		type vector struct {
			Index     int       `json:"index"`
			Embedding []float64 `json:"embedding"`
		}
		out := []vector{}
		for i, text := range in.Input {
			if strings.Contains(text, "INDIGESTE") {
				w.WriteHeader(400)
				return
			}
			v := []float64{0, 0, 0.1}
			for d, words := range themes {
				for _, word := range words {
					v[d] += float64(strings.Count(strings.ToLower(text), word))
				}
			}
			out = append(out, vector{i, v})
		}
		json.NewEncoder(w).Encode(map[string]any{"data": out})
	}))
	defer model.Close()
	tika := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f, _, _ := r.FormFile("file")
		b := make([]byte, 100_000)
		n, _ := f.Read(b)
		w.Write(b[:n])
	}))
	defer tika.Close()
	var server *Server
	newClient, data := setupTest(t, func(s *Server) { server = s })
	alice, bob := newClient(), newClient()
	const pw = "test-password-123"
	alice.want(204, "POST", "/api/setup", map[string]any{"email": "alice@test.fr", "password": pw})
	alice.want(201, "POST", "/api/users", map[string]any{"email": "bob@test.fr", "password": pw})
	bob.want(204, "POST", "/api/login", map[string]any{"email": "bob@test.fr", "password": pw})
	root := filepath.Join(data, "files", "alice")
	os.MkdirAll(filepath.Join(root, "Maison"), 0o750)
	os.WriteFile(filepath.Join(root, "Maison", "entretien.txt"), []byte("Révision annuelle de la chaudière"), 0o640)
	os.WriteFile(filepath.Join(root, "ete.txt"), []byte("Une semaine à la plage"), 0o640)
	os.WriteFile(filepath.Join(root, "bizarre.txt"), []byte("INDIGESTE"), 0o640)
	os.WriteFile(filepath.Join(root, "guide.pdf"), []byte(`<body><div class="page">Sommaire</div><div class="page">`+strings.Repeat("rien ", 240)+`</div><div class="page">Purger un radiateur</div></body>`), 0o640)

	ctx := context.Background()
	x := index.New(server.DB, server.Store, tika.URL)
	prepare := func() {
		t.Helper()
		if err := x.Scan(ctx); err != nil {
			t.Fatal(err)
		}
		for more := true; more; {
			var err error
			if more, err = x.ExtractNext(ctx); err != nil {
				t.Fatal(err)
			}
		}
		for more := true; more; {
			var err error
			if more, err = server.embedNext(ctx); err != nil {
				t.Fatal(err)
			}
		}
	}
	find := func(c client, q string) (names []string, first result) {
		t.Helper()
		var out []result
		json.Unmarshal([]byte(c.want(200, "GET", "/api/search?mode=meaning&q="+url.QueryEscape(q), nil)), &out)
		for _, r := range out {
			names = append(names, r.Space+":"+r.Path)
		}
		if len(out) > 0 {
			first = out[0]
		}
		return
	}
	alice.want(404, "GET", "/api/search?mode=meaning&q=chauffage", nil)
	alice.want(204, "PUT", "/api/settings", with(map[string]any{"ai": true, "aiProvider": "custom", "aiURL": model.URL + "/v1", "aiSearch": true, "aiEmbedModel": "m1"}))
	if out := alice.want(200, "GET", "/api/status", nil); !strings.Contains(out, `"meaning":true`) {
		t.Errorf("statut : %s", out)
	}
	prepare()
	// « chauffage » n'est écrit dans aucun document. Un document que le modèle refuse ne bloque pas les autres.
	names, first := find(alice, "problème de chauffage")
	if len(names) != 2 || !strings.Contains(strings.Join(names, " "), "1:Maison/entretien.txt") || !strings.Contains(strings.Join(names, " "), "1:guide.pdf") {
		t.Errorf("chauffage : %v %+v", names, first)
	}
	var all []result
	json.Unmarshal([]byte(alice.want(200, "GET", "/api/search?mode=meaning&type=document&q=radiateur", nil)), &all)
	for _, r := range all {
		if r.Name == "guide.pdf" && r.Page != 3 && r.Page != 2 {
			t.Errorf("page : %d", r.Page)
		}
	}
	// Chacun ne trouve que ce qu'il peut lire.
	if names, _ := find(bob, "chauffage"); len(names) != 0 {
		t.Errorf("bob : %v", names)
	}
	alice.want(201, "POST", "/api/spaces/1/shares", map[string]any{"path": "Maison", "username": "bob"})
	if names, _ := find(bob, "chauffage"); len(names) != 1 || names[0] != "p1:entretien.txt" {
		t.Errorf("bob, après partage : %v", names)
	}
	// Déplacé : les vecteurs suivent. Modifié : ils sont refaits.
	alice.want(204, "POST", "/api/spaces/1/move", map[string]any{"from": "ete.txt", "to": "Maison/ete.txt"})
	refuse = 500
	if err := x.Scan(ctx); err != nil {
		t.Fatal(err)
	}
	if more, err := server.embedNext(ctx); more || err != nil {
		t.Errorf("un déplacement ne doit rien recalculer : %v %v", more, err)
	}
	alice.want(502, "GET", "/api/search?mode=meaning&q=plage", nil)
	alice.want(204, "PUT", "/api/spaces/1/text?path=Maison/ete.txt", "Facture du chauffage")
	x.Scan(ctx)
	x.ExtractNext(ctx)
	if _, err := server.embedNext(ctx); err == nil {
		t.Error("une panne doit être signalée, pas marquée comme faite")
	}
	refuse = 0
	prepare()
	if names, _ := find(alice, "chauffage"); !strings.Contains(strings.Join(names, " "), "Maison/ete.txt") {
		t.Errorf("après modification : %v", names)
	}
}

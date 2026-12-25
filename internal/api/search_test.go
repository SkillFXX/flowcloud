package api

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"flowcloud/internal/index"
)

func TestSearch(t *testing.T) {
	// Faux service d'extraction : renvoie le contenu du fichier et compte les analyses.
	var calls atomic.Int32
	tika := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		f, _, err := r.FormFile("file")
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		io.Copy(w, f)
	}))
	defer tika.Close()
	var x *index.Indexer
	newClient, data := setupTest(t, func(s *Server) { x = index.New(s.DB, s.Store, tika.URL) })
	alice, bob := newClient(), newClient()
	const pw = "test-password-123"
	alice.want(204, "POST", "/api/setup", map[string]any{"email": "alice@test.fr", "password": pw})
	alice.want(201, "POST", "/api/users", map[string]any{"email": "bob@test.fr", "password": pw})
	bob.want(204, "POST", "/api/login", map[string]any{"email": "bob@test.fr", "password": pw})

	root := filepath.Join(data, "files", "alice")
	os.MkdirAll(filepath.Join(root, "Partage"), 0o750)
	os.WriteFile(filepath.Join(root, "Partage", "facture_edf.txt"), []byte("Montant à régler pour l'électricité"), 0o640)
	os.WriteFile(filepath.Join(root, "prive.txt"), []byte("Mon électricité secrète"), 0o640)

	scan := func() {
		t.Helper()
		ctx := context.Background()
		if err := x.Scan(ctx); err != nil {
			t.Fatal(err)
		}
		for {
			more, err := x.ExtractNext(ctx)
			if err != nil {
				t.Fatal(err)
			}
			if !more {
				return
			}
		}
	}
	find := func(c client, q string) []result {
		t.Helper()
		var out []result
		if err := json.Unmarshal([]byte(c.want(200, "GET", "/api/search?q="+url.QueryEscape(q), nil)), &out); err != nil {
			t.Fatal(err)
		}
		return out
	}
	scan()
	if calls.Load() != 2 {
		t.Errorf("analyses : %d", calls.Load())
	}
	// PDF : la page qui répond le mieux, pour qui a accès au fichier.
	os.WriteFile(filepath.Join(root, "p.pdf"), []byte(`<body><div class="page">Sommaire : chaudière</div><div class="page">Contrat de la chaudière</div></body>`), 0o640)
	scan()
	for q, page := range map[string]string{"contrat+chaudiere": "2", "sommaire": "1", "contrat+sommaire": "", "absent": "0", "%22contrat+de%22": "2"} {
		out := alice.want(200, "GET", "/api/spaces/1/page?path=p.pdf&q="+q, nil)
		if page != "" && strings.TrimSpace(out) != `{"page":`+page+`}` {
			t.Errorf("page pour %s : %s", q, out)
		}
	}
	bob.want(404, "GET", "/api/spaces/1/page?path=p.pdf&q=contrat", nil)
	os.Remove(filepath.Join(root, "p.pdf"))
	scan()
	calls.Add(-1)

	// Sans accents, au pluriel, et par morceau de nom.
	if got := find(alice, "electricites"); len(got) != 2 || !strings.Contains(got[0].Snippet, "\x01") {
		t.Errorf("recherche dans le contenu : %+v", got)
	}
	// « Contenu » seul ignore les noms ; et pas d'extrait quand seul le nom répond.
	for query, want := range map[string]int{"q=facture&fields=content": 0, "q=electricite&fields=content": 2} {
		var out []result
		json.Unmarshal([]byte(alice.want(200, "GET", "/api/search?"+query, nil)), &out)
		if len(out) != want {
			t.Errorf("%s : %+v", query, out)
		}
	}
	if got := find(alice, "factu"); len(got) != 1 || got[0].Snippet != "" {
		t.Errorf("extrait sans mot trouvé : %+v", got)
	}
	// Un début de mot suffit, dans le contenu aussi.
	if got := find(alice, "électri"); len(got) != 2 {
		t.Errorf("début de mot : %+v", got)
	}
	if got := find(alice, "factu"); len(got) != 1 || got[0].Path != "Partage/facture_edf.txt" {
		t.Errorf("recherche par nom : %+v", got)
	}
	if got := find(alice, "%_"); len(got) != 0 {
		t.Errorf("les jokers doivent être neutralisés : %+v", got)
	}
	if got := find(bob, "électricité"); len(got) != 0 {
		t.Errorf("bob ne doit rien voir : %+v", got)
	}

	// Un partage ne donne que son contenu, avec un chemin relatif au dossier partagé.
	alice.want(201, "POST", "/api/spaces/1/shares", map[string]any{"path": "Partage", "username": "bob"})
	got := find(bob, "électricité")
	if len(got) != 1 || got[0].Path != "facture_edf.txt" || !strings.HasPrefix(got[0].Space, "p") {
		t.Fatalf("recherche dans un partage : %+v", got)
	}
	bob.want(200, "GET", "/api/spaces/"+got[0].Space+"/content?path="+url.QueryEscape(got[0].Path), nil)

	// Limitée à un dossier : lui et ses sous-dossiers seulement ; dans un partage, relatif au partage.
	scoped := func(c client, q, in, inPath string) []result {
		t.Helper()
		var out []result
		json.Unmarshal([]byte(c.want(200, "GET", "/api/search?q="+url.QueryEscape(q)+"&in="+in+"&inpath="+url.QueryEscape(inPath), nil)), &out)
		return out
	}
	os.MkdirAll(filepath.Join(root, "Partage", "Sous"), 0o750)
	os.WriteFile(filepath.Join(root, "Partage", "Sous", "autre.txt"), []byte("Une autre électricité"), 0o640)
	scan()
	if got := scoped(alice, "électricité", "1", "Partage"); len(got) != 2 {
		t.Errorf("dans Partage : %+v", got)
	}
	if got := scoped(alice, "électricité", "1", "Partage/Sous"); len(got) != 1 || got[0].Path != "Partage/Sous/autre.txt" {
		t.Errorf("dans Partage/Sous : %+v", got)
	}
	if got := scoped(alice, "électricité", "1", ""); len(got) != 3 {
		t.Errorf("dans tout l'espace : %+v", got)
	}
	if got := scoped(bob, "électricité", got[0].Space, "Sous"); len(got) != 1 || got[0].Path != "Sous/autre.txt" {
		t.Errorf("dans le sous-dossier d'un partage : %+v", got)
	}
	if got := scoped(bob, "électricité", "1", ""); len(got) != 0 {
		t.Errorf("l'espace d'un autre : %+v", got)
	}

	// Renommé hors de l'application : retrouvé sans nouvelle analyse.
	os.Rename(filepath.Join(root, "prive.txt"), filepath.Join(root, "renomme.txt"))
	if got := find(alice, "secrète"); len(got) != 0 {
		t.Errorf("un résultat périmé ne doit pas sortir : %+v", got)
	}
	scan()
	if got := find(alice, "secrète"); len(got) != 1 || got[0].Name != "renomme.txt" || calls.Load() != 3 {
		t.Errorf("après renommage : %+v, analyses %d", got, calls.Load())
	}
	// Modifié : analysé de nouveau. Supprimé : disparaît.
	os.WriteFile(filepath.Join(root, "renomme.txt"), []byte("Recette de crêpes"), 0o640)
	scan()
	if len(find(alice, "secrète")) != 0 || len(find(alice, "crepes")) != 1 {
		t.Error("le contenu modifié n'a pas été réindexé")
	}
	alice.want(204, "DELETE", "/api/spaces/1/files?path=renomme.txt", nil)
	scan()
	if got := find(alice, "crêpes"); len(got) != 0 {
		t.Errorf("fichier à la corbeille encore trouvé : %+v", got)
	}

	// Un espace dont le dossier a disparu (disque non monté) garde son index.
	os.Rename(root, root+".ailleurs")
	if err := x.Scan(context.Background()); err == nil {
		t.Error("une racine absente doit être signalée")
	}
	os.Rename(root+".ailleurs", root)
	before := calls.Load()
	scan()
	if calls.Load() != before || len(find(alice, "electricite")) != 2 {
		t.Error("l'index a été perdu")
	}
}

package api

import (
	"encoding/json"
	"image"
	"image/png"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"flowcloud/internal/index"
	"flowcloud/internal/office"
)

func TestOffice(t *testing.T) {
	const secret = "secret-de-test"
	// Faux Document Server : sert la version « modifiée ».
	ds := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write([]byte("modifié")) }))
	defer ds.Close()
	newClient, data := setupTest(t, func(s *Server) {
		s.Office = office.Config{URL: ds.URL, Secret: secret, PublicURL: "http://flowcloud.invalid"}
	})
	alice, anon := newClient(), newClient()
	const pw = "test-password-123"

	alice.want(204, "POST", "/api/setup", map[string]any{"email": "alice@test.fr", "password": pw})
	// Le formulaire de premier compte ne sert qu'une fois.
	anon.want(403, "POST", "/api/setup", map[string]any{"email": "pirate@test.fr", "password": pw})

	file := filepath.Join(data, "files", "alice", "a.docx")
	os.WriteFile(file, []byte("original"), 0o640)
	alice.want(201, "POST", "/api/spaces/1/shares", map[string]any{"path": "a.docx"})

	type editorConfig struct {
		Config struct {
			Token    string
			Document struct {
				Key, URL    string
				Permissions struct{ Edit bool }
			}
		}
	}
	open := func() editorConfig {
		t.Helper()
		var c editorConfig
		if err := json.Unmarshal([]byte(alice.want(200, "GET", "/api/spaces/1/editor?path=a.docx", nil)), &c); err != nil {
			t.Fatal(err)
		}
		return c
	}
	first := open()
	key := first.Config.Document.Key
	if !first.Config.Document.Permissions.Edit || open().Config.Document.Key != key {
		t.Fatal("deux ouvertures doivent partager la même clé modifiable")
	}
	fileURL, _ := url.Parse(first.Config.Document.URL)
	if out := anon.want(200, "GET", fileURL.RequestURI(), nil); out != "original" {
		t.Errorf("fichier servi : %q", out)
	}
	anon.want(403, "GET", "/api/onlyoffice/file?t="+url.QueryEscape(first.Config.Token), nil)

	cbURL := "/api/onlyoffice/callback?key=" + key
	send := func(sec string, body map[string]any) int {
		token, _ := office.Sign(sec, body)
		code, _ := anon.do("POST", cbURL, map[string]any{"token": token})
		return code
	}
	save := map[string]any{"status": 6, "key": key, "url": ds.URL + "/out"}
	if code := send("mauvais", save); code != 403 {
		t.Errorf("mauvaise signature : %d", code)
	}
	anon.want(403, "POST", cbURL, save)                                        // non signé
	anon.want(403, "POST", cbURL, map[string]any{"token": first.Config.Token}) // jeton de l'éditeur rejoué
	if code := send(secret, map[string]any{"status": 6, "key": key, "url": "http://example.invalid/x"}); code == 200 {
		t.Error("une autre adresse que le Document Server doit être refusée")
	}
	if b, _ := os.ReadFile(file); string(b) != "original" {
		t.Fatalf("modifié par une requête refusée : %q", b)
	}

	// Un auteur qui n'a plus le droit de modifier ne peut plus enregistrer.
	save["users"] = []string{"999"}
	if code := send(secret, save); code != 403 {
		t.Errorf("auteur sans droit : %d", code)
	}
	save["users"] = []string{"1"}

	// Enregistrement intermédiaire puis final ; le partage survit au remplacement du fichier.
	for _, status := range []int{6, 2} {
		save["status"] = status
		if code := send(secret, save); code != 200 {
			t.Fatalf("callback %d : %d", status, code)
		}
	}
	if b, _ := os.ReadFile(file); string(b) != "modifié" {
		t.Errorf("contenu enregistré : %q", b)
	}
	if out := alice.want(200, "GET", "/api/spaces/1/shares?path=a.docx", nil); !strings.Contains(out, `"state":"active"`) {
		t.Errorf("partage rompu par l'enregistrement : %s", out)
	}

	// Renommé pendant l'édition : on enregistre au nouveau nom.
	key = open().Config.Document.Key
	cbURL = "/api/onlyoffice/callback?key=" + key
	alice.want(204, "POST", "/api/spaces/1/move", map[string]any{"from": "a.docx", "to": "b.docx"})
	os.WriteFile(filepath.Join(data, "files", "alice", "b.docx"), []byte("avant"), 0o640)
	if code := send(secret, map[string]any{"status": 2, "key": key, "url": ds.URL}); code != 200 {
		t.Fatalf("callback après renommage : %d", code)
	}
	if _, err := os.Stat(file); err == nil {
		t.Error("l'ancien nom ne doit pas réapparaître")
	}

	// Supprimé pendant l'édition : le travail est récupéré à côté.
	var c editorConfig
	json.Unmarshal([]byte(alice.want(200, "GET", "/api/spaces/1/editor?path=b.docx", nil)), &c)
	key = c.Config.Document.Key
	cbURL = "/api/onlyoffice/callback?key=" + key
	alice.want(204, "DELETE", "/api/spaces/1/files?path=b.docx", nil)
	if code := send(secret, map[string]any{"status": 2, "key": key, "url": ds.URL}); code != 200 {
		t.Fatalf("callback après suppression : %d", code)
	}
	if b, _ := os.ReadFile(filepath.Join(data, "files", "alice", "b (récupéré).docx")); string(b) != "modifié" {
		t.Errorf("travail perdu : %q", b)
	}
}

func TestOfficeThumb(t *testing.T) {
	const secret = "secret-de-test"
	var anon client
	reply := `{"error":-4}`
	var calls int
	var ds *httptest.Server
	ds = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/converter": // ancienne version
			http.NotFound(w, r)
		case "/ConvertService.ashx":
			calls++
			var in struct{ Token, URL, Filetype string }
			json.NewDecoder(r.Body).Decode(&in)
			var signed struct{ URL string }
			if office.Verify(secret, in.Token, &signed) != nil || signed.URL != in.URL || in.Filetype != "docx" {
				t.Errorf("demande de conversion : %+v", in)
			}
			var header struct{ Payload struct{ URL string } }
			if office.Verify(secret, strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer "), &header) != nil || header.Payload.URL != in.URL {
				t.Error("jeton absent de l'en-tête")
			}
			u, _ := url.Parse(in.URL)
			if out := anon.want(200, "GET", u.RequestURI(), nil); out != "contenu" {
				t.Errorf("document lu par OnlyOffice : %q", out)
			}
			w.Write([]byte(reply))
		case "/page.png":
			png.Encode(w, image.NewRGBA(image.Rect(0, 0, 40, 60)))
		}
	}))
	defer ds.Close()
	var server *Server
	newClient, data := setupTest(t, func(s *Server) {
		server = s
		s.Office = office.Config{URL: ds.URL, Secret: secret, PublicURL: "http://flowcloud.invalid"}
	})
	alice := newClient()
	anon = newClient()
	alice.want(204, "POST", "/api/setup", map[string]any{"email": "alice@test.fr", "password": "test-password-123"})
	root := filepath.Join(data, "files", "alice")
	os.WriteFile(filepath.Join(root, "a.docx"), []byte("contenu"), 0o640)
	os.WriteFile(filepath.Join(root, "b.docx"), []byte("contenu"), 0o640)

	// Une panne ne condamne pas la vignette ; ensuite elle vient du cache.
	alice.want(404, "GET", "/api/spaces/1/thumb?path=a.docx", nil)
	reply = `{"endConvert":true,"fileUrl":"` + ds.URL + `/page.png"}`
	alice.want(200, "GET", "/api/spaces/1/thumb?path=a.docx", nil)
	alice.want(200, "GET", "/api/spaces/1/thumb?path=a.docx", nil)
	if calls != 2 {
		t.Errorf("conversions : %d", calls)
	}
	// Un document illisible n'est pas redemandé.
	reply = `{"error":-3}`
	alice.want(404, "GET", "/api/spaces/1/thumb?path=b.docx", nil)
	alice.want(404, "GET", "/api/spaces/1/thumb?path=b.docx", nil)
	if calls != 3 {
		t.Errorf("conversions : %d", calls)
	}

	// Préparées à l'avance, sauf un document à peine enregistré ; plus rien à convertir à l'affichage.
	prepare := func(failed map[string]time.Time) error {
		if err := index.New(server.DB, server.Store, "").Scan(t.Context()); err != nil {
			t.Fatal(err)
		}
		return server.prepareThumbs(t.Context(), failed)
	}
	old := time.Now().Add(-time.Minute)
	add := func(names ...string) {
		for _, name := range names {
			os.WriteFile(filepath.Join(root, name), []byte("contenu"), 0o640)
			os.Chtimes(filepath.Join(root, name), old, old)
		}
	}
	reply = `{"endConvert":true,"fileUrl":"` + ds.URL + `/page.png"}`
	add("c.DOCX")
	os.WriteFile(filepath.Join(root, "frais.docx"), []byte("contenu"), 0o640)
	if err := prepare(map[string]time.Time{}); err != nil || calls != 4 {
		t.Errorf("préparation : %v, conversions : %d", err, calls)
	}
	alice.want(200, "GET", "/api/spaces/1/thumb?path=c.DOCX", nil)
	if calls != 4 {
		t.Errorf("vignette préparée mais refaite : %d", calls)
	}
	// En panne, on s'arrête après trois échecs.
	reply = `{"error":-8}`
	add("d.docx", "e.docx", "f.docx", "g.docx")
	if err := prepare(map[string]time.Time{}); err == nil || calls != 7 {
		t.Errorf("panne : %v, conversions : %d", err, calls)
	}
}

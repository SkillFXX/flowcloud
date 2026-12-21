package api

import (
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
)

func TestWebDAV(t *testing.T) {
	newClient, data := setupTest(t, func(s *Server) {
		s.Locales = fstest.MapFS{"fr.json": {Data: []byte(`{"webdav.shared_folder": "Partagés avec moi"}`)},
			"en.json": {Data: []byte(`{"webdav.shared_folder": "Shared with me"}`)}}
	})
	alice, bob := newClient(), newClient()
	const pw = "test-password-123"
	alice.want(204, "POST", "/api/setup", map[string]any{"email": "alice@test.fr", "password": pw})
	alice.want(201, "POST", "/api/users", map[string]any{"email": "bob@test.fr", "password": pw})
	bob.want(204, "POST", "/api/login", map[string]any{"email": "bob@test.fr", "password": pw})

	dav := func(who, pass, method, p string, body string, headers ...string) (int, string) {
		t.Helper()
		req, _ := http.NewRequest(method, alice.base+p, strings.NewReader(body))
		if who != "" {
			req.SetBasicAuth(who, pass)
		}
		for i := 0; i < len(headers); i += 2 {
			req.Header.Set(headers[i], headers[i+1])
		}
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		out, _ := io.ReadAll(res.Body)
		return res.StatusCode, string(out)
	}
	want := func(code int, who, method, p, body string, headers ...string) string {
		t.Helper()
		got, out := dav(who, pw, method, p, body, headers...)
		if got != code {
			t.Errorf("%s %s (%s) : %d, attendu %d (%.200s)", method, p, who, got, code, out)
		}
		return out
	}
	a, b := "alice@test.fr", "bob@test.fr"

	// Désactivé par défaut.
	want(404, a, "PROPFIND", "/dav/", "")
	settings := map[string]any{"workers": 1, "threads": 1, "documents": 1, "languages": "fra", "content": true, "webdav": true}
	alice.want(204, "PUT", "/api/settings", settings)

	if got, _ := dav("", "", "PROPFIND", "/dav/", ""); got != 401 {
		t.Errorf("sans identifiants : %d", got)
	}
	if got, _ := dav(a, "mauvais", "PROPFIND", "/dav/", ""); got != 401 {
		t.Errorf("mauvais mot de passe : %d", got)
	}
	// Les cookies de session ne donnent pas accès : seule l'authentification de la requête compte.
	if got, _ := alice.do("PROPFIND", "/dav/", ""); got != 401 {
		t.Errorf("cookie : %d", got)
	}

	root := filepath.Join(data, "files", "alice")
	want(201, a, "PUT", "/dav/note.txt", "bonjour")
	if got, _ := os.ReadFile(filepath.Join(root, "note.txt")); string(got) != "bonjour" {
		t.Errorf("fichier sur le disque : %q", got)
	}
	if out := want(200, a, "GET", "/dav/note.txt", ""); out != "bonjour" {
		t.Errorf("lecture : %q", out)
	}
	want(201, a, "MKCOL", "/dav/Dossier", "")
	want(201, a, "PUT", "/dav/Dossier/a.txt", "contenu A")
	// Un dossier absent : conflit, pas de création en cascade.
	want(409, a, "PUT", "/dav/Absent/x.txt", "x")
	if out := want(207, a, "PROPFIND", "/dav/", "", "Depth", "1"); !strings.Contains(out, "note.txt") || !strings.Contains(out, "Dossier") {
		t.Errorf("liste : %s", out)
	}
	// Remplacement : l'historique garde la trace, le contenu change.
	want(201, a, "PUT", "/dav/note.txt", "bonjour tout le monde")
	if out := want(200, a, "GET", "/dav/note.txt", ""); out != "bonjour tout le monde" {
		t.Errorf("remplacement : %q", out)
	}
	dest := alice.base + "/dav/Dossier/renomme.txt"
	want(201, a, "MOVE", "/dav/note.txt", "", "Destination", dest)
	if _, err := os.Stat(filepath.Join(root, "Dossier", "renomme.txt")); err != nil {
		t.Errorf("déplacement : %v", err)
	}
	want(201, a, "COPY", "/dav/Dossier/renomme.txt", "", "Destination", alice.base+"/dav/copie.txt")
	if got, _ := os.ReadFile(filepath.Join(root, "copie.txt")); string(got) != "bonjour tout le monde" {
		t.Errorf("copie : %q", got)
	}
	// Supprimer met à la corbeille.
	want(204, a, "DELETE", "/dav/copie.txt", "")
	if _, err := os.Stat(filepath.Join(root, "copie.txt")); err == nil {
		t.Error("le fichier est encore là")
	}
	if out := alice.want(200, "GET", "/api/spaces/1/trash", nil); !strings.Contains(out, "copie.txt") {
		t.Errorf("corbeille : %s", out)
	}
	// Racine et dossier des partages sont fixes.
	want(403, a, "DELETE", "/dav/", "")
	want(403, a, "MKCOL", "/dav/"+url.PathEscape(davShared), "")

	// Partages reçus.
	alice.want(201, "POST", "/api/spaces/1/shares", map[string]any{"path": "Dossier", "username": "bob"})
	shared := "/dav/" + url.PathEscape(davShared)
	if out := want(207, b, "PROPFIND", shared+"/", "", "Depth", "1"); !strings.Contains(out, "Dossier") {
		t.Errorf("partages : %s", out)
	}
	if out := want(200, b, "GET", shared+"/Dossier/a.txt", ""); out != "contenu A" {
		t.Errorf("lecture d'un partage : %q", out)
	}
	// Lecture seule : aucune écriture, aucun retrait.
	want(403, b, "PUT", shared+"/Dossier/b.txt", "x")
	want(403, b, "DELETE", shared+"/Dossier/a.txt", "")
	want(403, b, "DELETE", shared+"/Dossier", "")
	want(403, b, "PUT", shared+"/nouveau.txt", "x")
	// Chacun ne voit que ses fichiers.
	if out := want(207, b, "PROPFIND", "/dav/", "", "Depth", "1"); strings.Contains(out, "copie") || strings.Contains(out, "Dossier/a.txt") {
		t.Errorf("fichiers d'un autre : %s", out)
	}
	if _, err := os.Stat(filepath.Join(data, "files", "bob", "x.txt")); err == nil {
		t.Error("écriture refusée mais fichier créé")
	}
	// Le dossier des partages suit la langue du compte.
	bob.want(204, "PUT", "/api/account/preferences", map[string]any{"theme": "auto", "language": "en"})
	if out := want(207, b, "PROPFIND", "/dav/", "", "Depth", "1"); !strings.Contains(out, "Shared%20with%20me") {
		t.Errorf("dossier des partages en anglais : %s", out)
	}
	want(200, b, "GET", "/dav/Shared%20with%20me/Dossier/a.txt", "")
	bob.want(204, "PUT", "/api/account/preferences", map[string]any{"theme": "auto", "language": "fr"})
	// Modification autorisée : le fichier est remplacé et le partage suit.
	var id int64
	list := alice.want(200, "GET", "/api/spaces/1/shares?path=Dossier", nil)
	fmt.Sscanf(list[strings.Index(list, `"id":`)+5:], "%d", &id)
	alice.want(204, "PUT", fmt.Sprintf("/api/shares/%d", id), map[string]any{"canWrite": true})
	want(201, b, "PUT", shared+"/Dossier/a.txt", "modifié par bob")
	if got, _ := os.ReadFile(filepath.Join(root, "Dossier", "a.txt")); string(got) != "modifié par bob" {
		t.Errorf("modification d'un partage : %q", got)
	}
	want(201, b, "PUT", shared+"/Dossier/b.txt", "neuf")

	// Quota : refus annoncé avant l'envoi.
	alice.want(204, "PUT", "/api/users/2/profile", map[string]any{"name": "Bob", "quota": 100})
	want(507, b, "PUT", "/dav/gros.bin", strings.Repeat("x", 500))
	want(201, b, "PUT", "/dav/petit.bin", strings.Repeat("x", 50))

	// Désactiver coupe l'accès.
	settings["webdav"] = false
	alice.want(204, "PUT", "/api/settings", settings)
	want(404, a, "PROPFIND", "/dav/", "")
}

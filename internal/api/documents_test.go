package api

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func names(t *testing.T, archive string) []string {
	t.Helper()
	z, err := zip.NewReader(bytes.NewReader([]byte(archive)), int64(len(archive)))
	if err != nil {
		t.Fatal(err)
	}
	out := []string{}
	for _, f := range z.File {
		out = append(out, f.Name)
	}
	slices.Sort(out)
	return out
}

func TestDocumentsAndZip(t *testing.T) {
	newClient, data := setupTest(t)
	alice, anon := newClient(), newClient()
	alice.want(204, "POST", "/api/setup", map[string]any{"email": "alice@test.fr", "password": "test-password-123"})
	root := filepath.Join(data, "files", "alice")
	os.MkdirAll(filepath.Join(root, "Été", "vide"), 0o750)
	os.WriteFile(filepath.Join(root, "Été", "note.txt"), []byte("bonjour"), 0o640)
	os.WriteFile(filepath.Join(root, "secret.txt"), []byte("secret"), 0o640)
	os.Symlink(filepath.Join(root, "secret.txt"), filepath.Join(root, "Été", "lien"))

	for _, ext := range []string{"docx", "xlsx", "pptx"} {
		var out struct{ Name string }
		body := map[string]any{"path": "Été/Nouveau." + ext}
		json.Unmarshal([]byte(alice.want(201, "POST", "/api/spaces/1/documents", body)), &out)
		if out.Name != "Nouveau."+ext {
			t.Errorf("nom : %q", out.Name)
		}
		json.Unmarshal([]byte(alice.want(201, "POST", "/api/spaces/1/documents", body)), &out)
		if out.Name != "Nouveau (2)."+ext {
			t.Errorf("un document existant ne doit pas être écrasé : %q", out.Name)
		}
		os.Remove(filepath.Join(root, "Été", out.Name))
	}
	alice.want(201, "POST", "/api/spaces/1/documents", map[string]any{"path": "x.exe"}) // tout format : fichier vide
	alice.want(400, "POST", "/api/spaces/1/documents", map[string]any{"path": "../x.docx"})
	alice.want(404, "POST", "/api/spaces/1/documents", map[string]any{"path": "absent/x.docx"})

	want := []string{"Été/Nouveau.docx", "Été/Nouveau.pptx", "Été/Nouveau.xlsx", "Été/note.txt", "Été/vide/"}
	got := names(t, alice.want(200, "GET", "/api/spaces/1/content?path=%C3%89t%C3%A9&download=1", nil))
	if !slices.Equal(got, want) {
		t.Errorf("zip : %v, attendu %v", got, want)
	}

	// Par un lien public : seulement le dossier partagé.
	alice.want(201, "POST", "/api/spaces/1/shares", map[string]any{"path": "Été"})
	var shares []struct{ Token string }
	json.Unmarshal([]byte(alice.want(200, "GET", "/api/shares", nil)), &shares)
	pub := "/api/public/" + shares[0].Token + "/content?download=1"
	for _, n := range names(t, anon.want(200, "GET", pub, nil)) {
		if !strings.HasPrefix(n, "Été/") || strings.Contains(n, "lien") {
			t.Errorf("fichier inattendu : %s", n)
		}
	}
	anon.want(400, "GET", pub+"&path=..", nil)
}

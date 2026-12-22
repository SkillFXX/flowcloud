package api

import (
	"encoding/base64"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// Envoyer un fichier du même nom : « nom (2) » par défaut, remplacement si demandé (partages conservés).
func TestUploadReplace(t *testing.T) {
	newClient, data := setupTest(t)
	alice := newClient()
	alice.want(204, "POST", "/api/setup", map[string]any{"email": "alice@test.fr", "password": "test-password-123"})
	root := filepath.Join(data, "files", "alice")
	os.WriteFile(filepath.Join(root, "a.txt"), []byte("ancien"), 0o640)
	alice.want(201, "POST", "/api/spaces/1/shares", map[string]any{"path": "a.txt", "password": "sesame1"})

	send := func(content string, replace bool) {
		t.Helper()
		meta := "filename " + base64.StdEncoding.EncodeToString([]byte("a.txt"))
		if replace {
			meta += ",replace " + base64.StdEncoding.EncodeToString([]byte("1"))
		}
		code, location := alice.do("POST", "/api/spaces/1/uploads", nil, "Upload-Length", strconv.Itoa(len(content)), "Upload-Metadata", meta)
		if code != 201 {
			t.Fatalf("envoi : %d %s", code, location)
		}
		if code, out := alice.do("PATCH", strings.TrimSpace(location), content, "Upload-Offset", "0"); code != 204 {
			t.Fatalf("envoi : %d %s", code, out)
		}
	}
	send("deux", false)
	if got, _ := os.ReadFile(filepath.Join(root, "a (2).txt")); string(got) != "deux" {
		t.Errorf("garder les deux : %q", got)
	}
	if got, _ := os.ReadFile(filepath.Join(root, "a.txt")); string(got) != "ancien" {
		t.Errorf("l'ancien a changé : %q", got)
	}
	send("nouveau", true)
	if got, _ := os.ReadFile(filepath.Join(root, "a.txt")); string(got) != "nouveau" {
		t.Errorf("remplacement : %q", got)
	}
	if found, _ := filepath.Glob(filepath.Join(root, "a (3)*")); len(found) != 0 {
		t.Errorf("copie en trop : %v", found)
	}
	// Le partage suit le nouveau fichier.
	if out := alice.want(200, "GET", "/api/spaces/1/shares?path=a.txt", nil); !strings.Contains(out, `"state":"active"`) {
		t.Errorf("partage : %s", out)
	}
}

// Un fichier vide de n'importe quel format se crée, sans jamais en écraser un autre.
func TestCreateAnyFile(t *testing.T) {
	newClient, data := setupTest(t)
	alice := newClient()
	alice.want(204, "POST", "/api/setup", map[string]any{"email": "alice@test.fr", "password": "test-password-123"})
	root := filepath.Join(data, "files", "alice")
	alice.want(201, "POST", "/api/spaces/1/documents", map[string]any{"path": "notes.md"})
	alice.want(201, "POST", "/api/spaces/1/documents", map[string]any{"path": "Makefile"})
	if info, err := os.Stat(filepath.Join(root, "notes.md")); err != nil || info.Size() != 0 {
		t.Errorf("notes.md : %v", err)
	}
	if out := alice.want(201, "POST", "/api/spaces/1/documents", map[string]any{"path": "notes.md"}); !strings.Contains(out, "notes (2).md") {
		t.Errorf("sans écraser : %s", out)
	}
	if info, err := os.Stat(filepath.Join(root, "x.DOCX")); err == nil {
		t.Errorf("fichier inattendu %v", info)
	}
	alice.want(201, "POST", "/api/spaces/1/documents", map[string]any{"path": "x.DOCX"})
	if info, err := os.Stat(filepath.Join(root, "x.DOCX")); err != nil || info.Size() == 0 {
		t.Errorf("x.DOCX doit recevoir le modèle bureautique : %v", err)
	}
}

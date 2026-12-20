package api

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

func TestCopy(t *testing.T) {
	newClient, data := setupTest(t)
	admin, bob := newClient(), newClient()
	const pw = "test-password-123"
	admin.want(204, "POST", "/api/setup", map[string]any{"email": "admin@test.fr", "password": pw})
	admin.want(201, "POST", "/api/users", map[string]any{"email": "bob@test.fr", "password": pw})
	bob.want(204, "POST", "/api/login", map[string]any{"email": "bob@test.fr", "password": pw})
	root := filepath.Join(data, "files", "admin")
	os.MkdirAll(filepath.Join(root, "Dossier", "sous"), 0o750)
	os.MkdirAll(filepath.Join(root, "Cible"), 0o750)
	os.WriteFile(filepath.Join(root, "a.txt"), []byte("A"), 0o640)
	os.WriteFile(filepath.Join(root, "Dossier", "sous", "b.txt"), []byte("B"), 0o640)
	os.Symlink("/etc/passwd", filepath.Join(root, "Dossier", "lien"))
	read := func(p string) string {
		b, _ := os.ReadFile(filepath.Join(root, p))
		return string(b)
	}

	admin.want(201, "POST", "/api/spaces/1/copy", map[string]any{"from": "a.txt", "to": "Cible"})
	admin.want(201, "POST", "/api/spaces/1/copy", map[string]any{"from": "a.txt", "to": "Cible"})
	admin.want(201, "POST", "/api/spaces/1/copy", map[string]any{"from": "a.txt", "to": ""})
	if read("Cible/a.txt") != "A" || read("Cible/a (2).txt") != "A" || read("a (2).txt") != "A" {
		t.Error("copies de fichier manquantes")
	}
	admin.want(201, "POST", "/api/spaces/1/copy", map[string]any{"from": "Dossier", "to": "Cible"})
	if read("Cible/Dossier/sous/b.txt") != "B" {
		t.Error("copie de dossier manquante")
	}
	if _, err := os.Lstat(filepath.Join(root, "Cible", "Dossier", "lien")); err == nil {
		t.Error("le lien symbolique ne doit pas être copié")
	}
	admin.want(400, "POST", "/api/spaces/1/copy", map[string]any{"from": "Dossier", "to": "Dossier/sous"})
	admin.want(400, "POST", "/api/spaces/1/copy", map[string]any{"from": "Dossier", "to": "Dossier"})
	admin.want(400, "POST", "/api/spaces/1/copy", map[string]any{"from": "", "to": "Cible"})
	admin.want(404, "POST", "/api/spaces/1/copy", map[string]any{"from": "absent", "to": "Cible"})
	admin.want(404, "POST", "/api/spaces/1/copy", map[string]any{"from": "a.txt", "to": "a.txt"})
	admin.want(400, "POST", "/api/spaces/1/copy", map[string]any{"from": "../x", "to": "Cible"})
	bob.want(404, "POST", "/api/spaces/1/copy", map[string]any{"from": "a.txt", "to": ""})

	// Depuis un partage vers ses propres fichiers ; vers un partage en lecture seule : refusé.
	admin.want(201, "POST", "/api/spaces/1/shares", map[string]any{"path": "Dossier", "username": "bob"})
	var shares []struct{ ID int64 }
	json.Unmarshal([]byte(admin.want(200, "GET", "/api/spaces/1/shares?path=Dossier", nil)), &shares)
	share := fmt.Sprintf("p%d", shares[0].ID)
	var spaces []struct {
		ID   int64
		Kind string
	}
	json.Unmarshal([]byte(bob.want(200, "GET", "/api/spaces", nil)), &spaces)
	own := fmt.Sprintf("/api/spaces/%d/copy", spaces[0].ID)
	bob.want(201, "POST", own, map[string]any{"space": share, "from": "sous", "to": ""})
	bob.want(201, "POST", own, map[string]any{"space": share, "from": "", "to": ""}) // le dossier partagé lui-même
	if b, _ := os.ReadFile(filepath.Join(data, "files", "bob", "sous", "b.txt")); string(b) != "B" {
		t.Error("copie depuis le partage manquante")
	}
	bob.want(403, "POST", "/api/spaces/"+share+"/copy", map[string]any{"from": "a.txt", "to": ""})
	bob.want(404, "POST", own, map[string]any{"space": "1", "from": "a.txt", "to": ""}) // l'espace d'un autre
}

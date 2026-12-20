package api

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

func TestSaveTextRenameGroupStorage(t *testing.T) {
	newClient, data := setupTest(t)
	admin, bob := newClient(), newClient()
	const pw = "test-password-123"
	admin.want(204, "POST", "/api/setup", map[string]any{"email": "admin@test.fr", "password": pw})
	admin.want(201, "POST", "/api/users", map[string]any{"email": "bob@test.fr", "password": pw})
	bob.want(204, "POST", "/api/login", map[string]any{"email": "bob@test.fr", "password": pw})

	full := filepath.Join(data, "files", "admin", "note.md")
	os.WriteFile(full, []byte("avant"), 0o640)
	admin.want(204, "PUT", "/api/spaces/1/text?path=note.md", "après")
	if b, _ := os.ReadFile(full); string(b) != "après" {
		t.Errorf("contenu : %q", b)
	}
	admin.want(404, "PUT", "/api/spaces/1/text?path=absent.md", "x")
	admin.want(400, "PUT", "/api/spaces/1/text?path=..", "x")
	bob.want(404, "PUT", "/api/spaces/1/text?path=note.md", "piraté")

	// Partagé en lecture : pas d'enregistrement ; en modification : oui, et le partage suit.
	admin.want(201, "POST", "/api/spaces/1/shares", map[string]any{"path": "note.md", "username": "bob"})
	var shares []struct{ ID int64 }
	json.Unmarshal([]byte(admin.want(200, "GET", "/api/spaces/1/shares?path=note.md", nil)), &shares)
	if len(shares) != 1 {
		t.Fatalf("partages : %v", shares)
	}
	via := fmt.Sprintf("/api/spaces/p%d/text?path=", shares[0].ID)
	bob.want(403, "PUT", via, "non")
	admin.want(204, "PUT", fmt.Sprintf("/api/shares/%d", shares[0].ID), map[string]any{"canWrite": true})
	bob.want(204, "PUT", via, "par bob")
	if b, _ := os.ReadFile(full); string(b) != "par bob" {
		t.Errorf("contenu : %q", b)
	}
	bob.want(200, "GET", "/api/shared-with-me", nil) // le partage a suivi le nouvel inode

	// Groupes : renommage.
	admin.want(201, "POST", "/api/groups", map[string]any{"name": "Asso"})
	admin.want(201, "POST", "/api/groups", map[string]any{"name": "Famille"})
	bob.want(403, "PUT", "/api/groups/1", map[string]any{"name": "X"})
	admin.want(204, "PUT", "/api/groups/1", map[string]any{"name": "Association"})
	admin.want(409, "PUT", "/api/groups/1", map[string]any{"name": "Famille"})
	admin.want(404, "PUT", "/api/groups/99", map[string]any{"name": "Z"})
	admin.want(400, "PUT", "/api/groups/1", map[string]any{"name": " "})

	// Stockage : ce que la personne occupe, pas le disque entier.
	os.WriteFile(filepath.Join(data, "files", "admin", "gros.bin"), make([]byte, 3<<20), 0o640)
	var disk struct{ Used, Total uint64 }
	json.Unmarshal([]byte(bob.want(200, "GET", "/api/storage", nil)), &disk)
	if disk.Used != 0 || disk.Total == 0 {
		t.Errorf("stockage de bob : %+v", disk)
	}
}

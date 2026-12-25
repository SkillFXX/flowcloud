package api

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

func TestVersions(t *testing.T) {
	var server *Server
	newClient, data := setupTest(t, func(s *Server) { server = s })
	alice, bob := newClient(), newClient()
	const pw = "test-password-123"
	alice.want(204, "POST", "/api/setup", map[string]any{"email": "alice@test.fr", "password": pw})
	alice.want(201, "POST", "/api/users", map[string]any{"email": "bob@test.fr", "password": pw})
	bob.want(204, "POST", "/api/login", map[string]any{"email": "bob@test.fr", "password": pw})
	ctx := context.Background()
	exec := func(q string) {
		t.Helper()
		if _, err := server.DB.Exec(ctx, q); err != nil {
			t.Fatal(err)
		}
	}
	list := func(p string) (out []version) {
		t.Helper()
		json.Unmarshal([]byte(alice.want(200, "GET", "/api/spaces/1/versions?path="+p, nil)), &out)
		return
	}
	root := filepath.Join(data, "files", "alice")
	os.WriteFile(filepath.Join(root, "n.txt"), []byte("un"), 0o640)

	// L'éditeur enregistre souvent : une seule version par séance, celle d'avant.
	for _, v := range []string{"deux", "trois", "quatre"} {
		alice.want(204, "PUT", "/api/spaces/1/text?path=n.txt", v)
	}
	got := list("n.txt")
	if len(got) != 1 || got[0].User != "alice" || got[0].Size != 2 {
		t.Fatalf("versions : %+v", got)
	}
	one := fmt.Sprintf("/api/spaces/1/versions/%d", got[0].ID)
	if out := alice.want(200, "GET", one+"?path=n.txt", nil); out != "un" {
		t.Errorf("contenu : %q", out)
	}
	alice.want(404, "GET", one+"?path=autre.txt", nil)
	bob.want(404, "GET", one+"?path=n.txt", nil)

	// Restaurer garde aussi ce qui était en place.
	alice.want(204, "POST", one+"/restore?path=n.txt", nil)
	if b, _ := os.ReadFile(filepath.Join(root, "n.txt")); string(b) != "un" {
		t.Errorf("restauré : %q", b)
	}
	if got = list("n.txt"); len(got) != 2 || got[0].Size != 6 {
		t.Errorf("après restauration : %+v", got)
	}
	// Le destinataire d'un partage ne voit pas les anciens contenus.
	alice.want(201, "POST", "/api/spaces/1/shares", map[string]any{"path": "n.txt", "username": "bob", "canWrite": true})
	bob.want(403, "GET", "/api/spaces/p1/versions?path=", nil)

	// Les versions suivent un déplacement, la corbeille et la restauration.
	alice.want(201, "POST", "/api/spaces/1/folders", map[string]any{"path": "d"})
	alice.want(204, "POST", "/api/spaces/1/move", map[string]any{"from": "n.txt", "to": "d/n.txt"})
	alice.want(204, "POST", "/api/spaces/1/move", map[string]any{"from": "d", "to": "e"})
	alice.want(204, "DELETE", "/api/spaces/1/files?path=e", nil)
	if n := len(list("e/n.txt")); n != 0 {
		t.Errorf("à la corbeille : %d versions", n)
	}
	alice.want(204, "POST", "/api/spaces/1/trash/1/restore", nil)
	if n := len(list("e/n.txt")); n != 2 {
		t.Errorf("après restauration : %d versions", n)
	}

	// Ménage : rien avant l'heure, puis versions et corbeille s'en vont avec leurs fichiers.
	alice.want(204, "DELETE", "/api/spaces/1/files?path=e", nil)
	exec(`UPDATE trash SET deleted_at = now() - interval '90 days'`)
	if err := server.cleanOnce(ctx); err != nil {
		t.Fatal(err)
	}
	if out := alice.want(200, "GET", "/api/spaces/1/trash", nil); out == "[]\n" || len(server.Store.Versions()) != 2 {
		t.Errorf("la corbeille d'avant ce réglage doit avoir un délai : %s", out)
	}
	exec(`UPDATE settings SET trash_since = now() - interval '31 days'`)
	os.WriteFile(server.Store.VersionFile(999), []byte("orphelin"), 0o640)
	if err := server.cleanOnce(ctx); err != nil {
		t.Fatal(err)
	}
	if out := alice.want(200, "GET", "/api/spaces/1/trash", nil); out != "[]\n" && out != "[]" || len(server.Store.Versions()) != 0 {
		t.Errorf("après ménage : %s, %v", out, server.Store.Versions())
	}

	// Un quota atteint reprend la place des vieilles versions, pas plus.
	os.WriteFile(filepath.Join(root, "q.txt"), make([]byte, 600), 0o640)
	alice.want(204, "PUT", "/api/spaces/1/text?path=q.txt", "petit")
	if len(list("q.txt")) != 1 {
		t.Fatal("version attendue")
	}
	exec(`UPDATE users SET quota = 1000 WHERE id = 1`)
	if err := server.checkQuota(ctx, 1, 2000); err != errQuota || len(list("q.txt")) != 1 {
		t.Errorf("trop gros : %v", err)
	}
	if err := server.checkQuota(ctx, 1, 900); err != nil || len(list("q.txt")) != 0 {
		t.Errorf("place reprise : %v", err)
	}
	// Désactivées : plus rien n'est gardé.
	alice.want(204, "PUT", "/api/settings", with(map[string]any{"versionDays": 0}))
	alice.want(204, "PUT", "/api/spaces/1/text?path=q.txt", "autre")
	if len(list("q.txt")) != 0 {
		t.Error("versions désactivées")
	}
}

package api

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"flowcloud/internal/index"
)

// Les photothèques des anciennes versions rejoignent « Mes fichiers » : fichiers, accès et corbeille.
func TestMoveLibraries(t *testing.T) {
	var server *Server
	newClient, data := setupTest(t, func(s *Server) { server = s })
	alice, bob := newClient(), newClient()
	const pw = "test-password-123"
	alice.want(204, "POST", "/api/setup", map[string]any{"email": "alice@test.fr", "password": pw})
	alice.want(201, "POST", "/api/users", map[string]any{"email": "bob@test.fr", "password": pw})
	bob.want(204, "POST", "/api/login", map[string]any{"email": "bob@test.fr", "password": pw})
	alice.want(201, "POST", "/api/spaces/1/folders", map[string]any{"path": "Photos"}) // nom déjà pris

	ctx := context.Background()
	exec := func(q string) {
		t.Helper()
		if _, err := server.DB.Exec(ctx, q); err != nil {
			t.Fatal(err)
		}
	}
	// L'état laissé par la version précédente. 10 : photos d'alice ; 11 : sa galerie ; 12 : photos de
	// bob, vides ; 13 : galerie de bob, dont le dossier manque.
	exec(`DROP TABLE IF EXISTS media, albums, gallery_shares;
		ALTER TABLE spaces ADD COLUMN IF NOT EXISTS gallery boolean NOT NULL DEFAULT false;
		CREATE TABLE media (space_id bigint);
		CREATE TABLE albums (id bigint);
		CREATE TABLE gallery_shares (space_id bigint, user_id bigint, group_id bigint, can_write boolean);
		INSERT INTO spaces (id, kind, name, dir, owner_id, gallery) VALUES
			(10, 'photos', 'Mes photos', 'alice', 1, false), (11, 'photos', 'Été', 'Galerie - Vacances', 1, true),
			(12, 'photos', 'Mes photos', 'bob', 2, false), (13, 'photos', 'Perdue', 'Galerie - Perdue', 2, true);
		INSERT INTO media VALUES (10), (11), (13);
		INSERT INTO gallery_shares VALUES (11, 2, NULL, true);
		INSERT INTO trash (id, space_id, original_path, is_dir, size) VALUES (50, 10, '2024/01/jetee.jpg', false, 1)`)
	write := func(p string) {
		t.Helper()
		full := filepath.Join(data, p)
		if err := os.MkdirAll(filepath.Dir(full), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(p), 0o640); err != nil {
			t.Fatal(err)
		}
	}
	write("photos/alice/2024/01/a.jpg")
	write("photos/Galerie - Vacances/2024/07/b.jpg")
	write(".flowcloud/trash/50/jetee.jpg")
	os.MkdirAll(filepath.Join(data, "photos", "bob", "2024"), 0o750)

	x := index.New(server.DB, server.Store, "")
	// Un dossier manquant (disque non monté) bloque bob, sans rien lui retirer, mais pas alice.
	if err := x.MoveLibraries(ctx); err == nil {
		t.Fatal("dossier manquant : erreur attendue")
	}
	content := func(c client, space, p, want string) {
		t.Helper()
		if out := c.want(200, "GET", "/api/spaces/"+space+"/content?path="+p, nil); out != want {
			t.Errorf("%s : %q", p, out)
		}
	}
	content(alice, "1", "Photos%20(2)/2024/01/a.jpg", "photos/alice/2024/01/a.jpg")
	content(alice, "1", "Photos%20(2)/%C3%89t%C3%A9/2024/07/b.jpg", "photos/Galerie - Vacances/2024/07/b.jpg")
	// La galerie partagée est devenue un partage, et rien de plus.
	content(bob, "p1", "2024/07/b.jpg", "photos/Galerie - Vacances/2024/07/b.jpg")
	bob.want(201, "POST", "/api/spaces/p1/folders", map[string]any{"path": "ajout"})
	bob.want(404, "GET", "/api/spaces/p2/files", nil)
	if out := bob.want(200, "GET", "/api/spaces", nil); strings.Count(out, `"id"`) != 1 {
		t.Errorf("espaces de bob : %s", out)
	}
	// La corbeille suit.
	alice.want(204, "POST", "/api/spaces/1/trash/50/restore", nil)
	content(alice, "1", "Photos%20(2)/2024/01/jetee.jpg", ".flowcloud/trash/50/jetee.jpg")
	// Pas d'OCR sur les photos reprises, même après un rescan.
	if err := x.Scan(ctx); err != nil {
		t.Fatal(err)
	}
	var status string
	if err := server.DB.QueryRow(ctx, `SELECT status FROM index_files WHERE path = 'Photos (2)/2024/01/a.jpg'`).Scan(&status); err != nil || status != "skipped" {
		t.Errorf("index : %q %v", status, err)
	}
	var left int
	server.DB.QueryRow(ctx, `SELECT count(*) FROM spaces WHERE kind = 'photos'`).Scan(&left)
	if left != 2 {
		t.Errorf("%d photothèques restantes, 2 attendues", left)
	}

	// Le disque est revenu : la reprise se termine et les anciennes tables disparaissent.
	write("photos/Galerie - Perdue/c.jpg")
	if err := x.MoveLibraries(ctx); err != nil {
		t.Fatal(err)
	}
	content(bob, "2", "Photos/Perdue/c.jpg", "photos/Galerie - Perdue/c.jpg")
	if _, err := os.Stat(filepath.Join(data, "photos")); !os.IsNotExist(err) {
		t.Errorf("ancien dossier photos : %v", err)
	}
	var tables int
	server.DB.QueryRow(ctx, `SELECT count(*) FROM pg_tables WHERE tablename IN ('media', 'albums', 'gallery_shares')`).Scan(&tables)
	if tables != 0 {
		t.Errorf("%d anciennes tables", tables)
	}
	if err := x.MoveLibraries(ctx); err != nil { // sans effet ensuite
		t.Fatal(err)
	}
}

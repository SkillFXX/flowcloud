package api

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"flowcloud/internal/index"
)

func TestMarksAndUsage(t *testing.T) {
	var server *Server
	newClient, data := setupTest(t, func(s *Server) { server = s })
	alice, bob := newClient(), newClient()
	const pw = "test-password-123"
	alice.want(204, "POST", "/api/setup", map[string]any{"email": "alice@test.fr", "password": pw})
	alice.want(201, "POST", "/api/users", map[string]any{"email": "bob@test.fr", "password": pw})
	bob.want(204, "POST", "/api/login", map[string]any{"email": "bob@test.fr", "password": pw})
	root := filepath.Join(data, "files", "alice")
	os.MkdirAll(filepath.Join(root, "d"), 0o750)
	big := bytes.Repeat([]byte("abcdefgh"), 40_000)
	other := bytes.Clone(big)
	other[len(other)/2] = 'X' // même taille, même début et même fin
	os.WriteFile(filepath.Join(root, "d", "a.txt"), big, 0o640)
	os.WriteFile(filepath.Join(root, "copie.txt"), big, 0o640)
	os.WriteFile(filepath.Join(root, "autre.txt"), other, 0o640)
	names := func(c client, url string) string {
		t.Helper()
		var list []fileItem
		json.Unmarshal([]byte(c.want(200, "GET", url, nil)), &list)
		out := []string{}
		for _, it := range list {
			out = append(out, it.Space+":"+it.Path)
		}
		return strings.Join(out, " ")
	}
	star := map[string]any{"path": "d/a.txt", "starred": true}

	// Ouvrir met dans les récents, sans en faire un favori ; bob n'y a pas accès.
	alice.want(204, "PUT", "/api/spaces/1/mark", map[string]any{"path": "d/a.txt"})
	bob.want(404, "PUT", "/api/spaces/1/mark", star)
	alice.want(404, "PUT", "/api/spaces/1/mark", map[string]any{"path": "absent"})
	if r, f := names(alice, "/api/recent"), names(alice, "/api/favorites"); r != "1:d/a.txt" || f != "" {
		t.Errorf("récents %q, favoris %q", r, f)
	}
	// Favori d'un fichier reçu par un partage : vu par bob à travers son partage.
	alice.want(201, "POST", "/api/spaces/1/shares", map[string]any{"path": "d", "username": "bob"})
	bob.want(204, "PUT", "/api/spaces/p1/mark", map[string]any{"path": "a.txt", "starred": true})
	alice.want(204, "PUT", "/api/spaces/1/mark", star)
	if out := alice.want(200, "GET", "/api/spaces/1/files?path=d", nil); !strings.Contains(out, `"starred":true`) {
		t.Errorf("liste : %s", out)
	}
	// Les favoris suivent les déplacements et la corbeille.
	alice.want(204, "POST", "/api/spaces/1/move", map[string]any{"from": "d", "to": "e"})
	if a, b := names(alice, "/api/favorites"), names(bob, "/api/favorites"); a != "1:e/a.txt" || b != "p1:a.txt" {
		t.Errorf("après déplacement : %q %q", a, b)
	}
	alice.want(204, "DELETE", "/api/spaces/1/files?path=e", nil)
	if a, b := names(alice, "/api/favorites"), names(bob, "/api/favorites"); a != "" || b != "" {
		t.Errorf("à la corbeille : %q %q", a, b)
	}
	alice.want(204, "POST", "/api/spaces/1/trash/1/restore", nil)
	if a := names(alice, "/api/favorites"); a != "1:e/a.txt" {
		t.Errorf("restauré : %q", a)
	}
	// Partage retiré : bob ne voit plus rien.
	alice.want(204, "DELETE", "/api/shares/1", nil)
	if b := names(bob, "/api/favorites"); b != "" {
		t.Errorf("partage retiré : %q", b)
	}
	alice.want(204, "PUT", "/api/spaces/1/mark", map[string]any{"path": "e/a.txt", "starred": false})
	if a, r := names(alice, "/api/favorites"), names(alice, "/api/recent"); a != "" || r != "1:e/a.txt" {
		t.Errorf("favori retiré : %q, récents %q", a, r)
	}

	// Espace occupé et doublons.
	if err := index.New(server.DB, server.Store, "").Scan(context.Background()); err != nil {
		t.Fatal(err)
	}
	if out := alice.want(200, "GET", "/api/storage/details", nil); !strings.Contains(out, `{"type":"document","size":960000,"count":3}`) || !strings.Contains(out, "copie.txt") {
		t.Errorf("détails : %s", out)
	}
	if out := bob.want(200, "GET", "/api/storage/details", nil); strings.Contains(out, "copie.txt") {
		t.Errorf("bob voit les fichiers d'alice : %s", out)
	}
	var dup struct {
		Searched, Failed bool
		Groups           [][]fileItem
	}
	search := func() {
		alice.want(202, "POST", "/api/storage/duplicates", nil)
		for range 100 {
			json.Unmarshal([]byte(alice.want(200, "GET", "/api/storage/duplicates", nil)), &dup)
			if dup.Searched {
				return
			}
			time.Sleep(20 * time.Millisecond)
		}
	}
	search()
	if dup.Failed || len(dup.Groups) != 1 || len(dup.Groups[0]) != 2 || dup.Groups[0][0].Name == "autre.txt" || dup.Groups[0][1].Name == "autre.txt" {
		t.Errorf("doublons : %+v", dup)
	}
	alice.want(204, "DELETE", "/api/spaces/1/files?path=copie.txt", nil)
	json.Unmarshal([]byte(alice.want(200, "GET", "/api/storage/duplicates", nil)), &dup)
	if len(dup.Groups) != 0 {
		t.Errorf("doublon supprimé encore signalé : %+v", dup.Groups)
	}
	// Les petits fichiers comptent aussi ; les fichiers vides, non.
	for name, text := range map[string]string{"petit.txt": "bonjour", "petit (2).txt": "bonjour", "autre-petit.txt": "bonsoir", "vide.txt": "", "vide (2).txt": ""} {
		if err := os.WriteFile(filepath.Join(root, name), []byte(text), 0o640); err != nil {
			t.Fatal(err)
		}
	}
	if err := index.New(server.DB, server.Store, "").Scan(context.Background()); err != nil {
		t.Fatal(err)
	}
	search()
	if len(dup.Groups) != 1 || len(dup.Groups[0]) != 2 || dup.Groups[0][0].Size != 7 {
		t.Errorf("petits doublons : %+v", dup.Groups)
	}
}

package api

import (
	"encoding/base64"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

func TestDuplicatePhotoAndSettings(t *testing.T) {
	newClient, data := setupTest(t)
	admin, bob := newClient(), newClient()
	const pw = "test-password-123"
	admin.want(204, "POST", "/api/setup", map[string]any{"email": "admin@test.fr", "password": pw})
	admin.want(201, "POST", "/api/users", map[string]any{"email": "bob@test.fr", "password": pw})
	bob.want(204, "POST", "/api/login", map[string]any{"email": "bob@test.fr", "password": pw})

	send := func(c client, space, name, content string) {
		t.Helper()
		code, location := c.do("POST", "/api/spaces/"+space+"/uploads", nil, "Upload-Length", strconv.Itoa(len(content)),
			"Upload-Metadata", "filename "+base64.StdEncoding.EncodeToString([]byte(name)))
		if code != 201 {
			t.Fatalf("envoi : %d %s", code, location)
		}
		if code, out := c.do("PATCH", strings.TrimSpace(location), content, "Upload-Offset", "0"); code != 204 {
			t.Fatalf("envoi : %d %s", code, out)
		}
	}
	count := func(dir string) (n int) {
		found, _ := filepath.Glob(filepath.Join(data, "photos", dir, "*", "*", "*"))
		return len(found)
	}
	send(admin, "2", "IMG_20240102_101010.jpg", "photo une")
	send(admin, "2", "IMG_20240102_101010.jpg", "photo une")
	send(admin, "2", "autre-nom-20240102.jpg", "photo une")
	if n := count("admin"); n != 1 {
		t.Errorf("%d fichiers après trois envois de la même photo", n)
	}
	send(admin, "2", "IMG_20240102_101010.jpg", "photo dix") // même nom, même taille, autre contenu
	if n := count("admin"); n != 2 {
		t.Errorf("%d fichiers, 2 attendus", n)
	}
	// Chaque photothèque a ses propres photos.
	send(bob, "4", "IMG_20240102_101010.jpg", "photo une")
	if n := count("bob"); n != 1 {
		t.Errorf("photothèque de bob : %d", n)
	}
	// Supprimée, la photo peut être renvoyée.
	found, _ := filepath.Glob(filepath.Join(data, "photos", "bob", "*", "*", "*"))
	os.Remove(found[0])
	send(bob, "4", "IMG_20240102_101010.jpg", "photo une")
	if n := count("bob"); n != 1 {
		t.Errorf("renvoi après suppression : %d", n)
	}

	// Réglages : réservés à l'administrateur.
	bob.want(403, "GET", "/api/settings", nil)
	bob.want(403, "PUT", "/api/settings", map[string]any{"workers": 2, "threads": 1, "documents": 1, "languages": "fra"})
	admin.want(400, "PUT", "/api/settings", map[string]any{"workers": 0, "threads": 1, "documents": 1, "languages": "fra"})
	admin.want(400, "PUT", "/api/settings", map[string]any{"workers": 1, "threads": 1, "documents": 1, "languages": "fra+xyz"})
	admin.want(204, "PUT", "/api/settings", map[string]any{"workers": 2, "threads": 1, "documents": 2, "languages": "fra+deu",
		"transcode": false, "content": true})
	if out := admin.want(200, "GET", "/api/settings", nil); !strings.Contains(out, `"workers":2`) || !strings.Contains(out, `"transcode":false`) {
		t.Errorf("réglages : %s", out)
	}
}

package api

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestUploadsReservationAndCleanup(t *testing.T) {
	newClient, data := setupTest(t)
	admin, bob := newClient(), newClient()
	const pw = "test-password-123"
	admin.want(204, "POST", "/api/setup", map[string]any{"email": "admin@test.fr", "password": pw})
	admin.want(201, "POST", "/api/users", map[string]any{"email": "bob@test.fr", "password": pw})
	bob.want(204, "POST", "/api/login", map[string]any{"email": "bob@test.fr", "password": pw})
	admin.want(204, "PUT", "/api/users/2/profile", map[string]any{"quota": 1000})
	create := func(code int, size string) {
		t.Helper()
		if got, out := bob.do("POST", "/api/spaces/2/uploads", nil, "Upload-Length", size, "Upload-Metadata", "filename YS50eHQ="); got != code {
			t.Errorf("envoi de %s : %d, attendu %d (%s)", size, got, code, out)
		}
	}
	// Plusieurs envois ouverts en même temps ne dépassent pas le quota à eux tous.
	create(201, "700")
	create(507, "700")
	// Un envoi abandonné finit par être nettoyé.
	old := time.Now().Add(-48 * time.Hour)
	parts, _ := filepath.Glob(filepath.Join(data, ".flowcloud", "uploads", "*"))
	for _, p := range parts {
		os.Chtimes(p, old, old)
	}
	create(201, "700")
	if left, _ := filepath.Glob(filepath.Join(data, ".flowcloud", "uploads", "*")); len(left) != 2 {
		t.Errorf("fichiers d'envoi restants : %v", left)
	}
}

func TestPathErrorsAreNotInternal(t *testing.T) {
	newClient, data := setupTest(t)
	admin := newClient()
	admin.want(204, "POST", "/api/setup", map[string]any{"email": "admin@test.fr", "password": "test-password-123"})
	os.WriteFile(filepath.Join(data, "files", "admin", "f"), []byte("x"), 0o640)
	admin.want(400, "POST", "/api/spaces/1/folders", map[string]any{"path": "f/sous"})
}

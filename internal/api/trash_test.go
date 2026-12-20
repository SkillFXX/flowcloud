package api

import (
	"os"
	"path/filepath"
	"testing"
)

func TestEmptyTrash(t *testing.T) {
	newClient, data := setupTest(t)
	admin, bob := newClient(), newClient()
	const pw = "test-password-123"
	admin.want(204, "POST", "/api/setup", map[string]any{"email": "admin@test.fr", "password": pw})
	admin.want(201, "POST", "/api/users", map[string]any{"email": "bob@test.fr", "password": pw})
	bob.want(204, "POST", "/api/login", map[string]any{"email": "bob@test.fr", "password": pw})
	for _, name := range []string{"a.txt", "b.txt"} {
		os.WriteFile(filepath.Join(data, "files", "admin", name), []byte("x"), 0o640)
		admin.want(204, "DELETE", "/api/spaces/1/files?path="+name, nil)
	}
	bob.want(404, "DELETE", "/api/spaces/1/trash", nil) // la corbeille d'un autre
	admin.want(204, "DELETE", "/api/spaces/1/trash", nil)
	if out := admin.want(200, "GET", "/api/spaces/1/trash", nil); out != "[]\n" {
		t.Errorf("corbeille : %s", out)
	}
	if left, _ := filepath.Glob(filepath.Join(data, ".flowcloud", "trash", "*")); len(left) != 0 {
		t.Errorf("restes sur le disque : %v", left)
	}
}

package api

import (
	"bytes"
	"encoding/base64"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestQuotaAndProfile(t *testing.T) {
	newClient, data := setupTest(t)
	admin, bob := newClient(), newClient()
	const pw = "test-password-123"
	admin.want(204, "POST", "/api/setup", map[string]any{"email": "admin@test.fr", "password": pw})
	admin.want(201, "POST", "/api/users", map[string]any{"email": "bob@test.fr", "password": pw})
	bob.want(204, "POST", "/api/login", map[string]any{"email": "bob@test.fr", "password": pw})

	bob.want(403, "PUT", "/api/users/2/profile", map[string]any{"quota": 0})
	os.WriteFile(filepath.Join(data, "files", "bob", "gros.bin"), make([]byte, 1000), 0o640)
	admin.want(204, "PUT", "/api/users/2/profile", map[string]any{"name": "Bob", "quota": 1500})
	if out := bob.want(200, "GET", "/api/account", nil); !strings.Contains(out, `"used":1000`) || !strings.Contains(out, `"quota":1500`) {
		t.Errorf("compte : %s", out)
	}
	upload := func(size string, code int) {
		name := base64.StdEncoding.EncodeToString([]byte("a.txt"))
		if got, out := bob.do("POST", "/api/spaces/3/uploads", nil, "Upload-Length", size, "Upload-Metadata", "filename "+name); got != code {
			t.Errorf("envoi de %s octets : %d, attendu %d (%s)", size, got, code, out)
		}
	}
	upload("600", 507)
	upload("400", 201)
	// Sans quota pour les autres.
	admin.want(201, "POST", "/api/spaces/1/documents", map[string]any{"path": "a.docx"})
	// La corbeille compte toujours.
	bob.want(204, "DELETE", "/api/spaces/3/files?path=gros.bin", nil)
	upload("600", 507)

	bob.want(204, "PUT", "/api/account/preferences", map[string]any{"theme": "light", "language": "fr"})
	bob.want(400, "PUT", "/api/account/preferences", map[string]any{"theme": "rose", "language": "fr"})
	bob.want(400, "PUT", "/api/account/preferences", map[string]any{"theme": "light", "language": "../x"})
	bob.want(204, "PUT", "/api/account/preferences", map[string]any{"theme": "light", "language": "pt-BR"})
	bob.want(204, "PUT", "/api/account/preferences", map[string]any{"theme": "light", "language": "fr"})
	if out := bob.want(200, "GET", "/api/status", nil); !strings.Contains(out, `"theme":"light"`) {
		t.Errorf("statut : %s", out)
	}

	bob.want(404, "GET", "/api/avatar/bob", nil)
	var img bytes.Buffer
	png.Encode(&img, image.NewRGBA(image.Rect(0, 0, 8, 8)))
	bob.want(204, "PUT", "/api/account/avatar", img.String())
	bob.want(400, "PUT", "/api/account/avatar", "<svg/>")
	admin.want(200, "GET", "/api/avatar/bob", nil)
	bob.want(204, "DELETE", "/api/account/avatar", nil)
	admin.want(404, "GET", "/api/avatar/bob", nil)
}

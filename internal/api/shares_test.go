package api

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"

	"flowcloud/internal/db"
	"flowcloud/internal/storage"
)

type client struct {
	t    *testing.T
	base string
	http *http.Client
}

func (c client) do(method, path string, body any, headers ...string) (int, string) {
	c.t.Helper()
	var r io.Reader
	switch b := body.(type) {
	case nil:
	case string:
		r = strings.NewReader(b)
	default:
		j, _ := json.Marshal(b)
		r = strings.NewReader(string(j))
	}
	req, _ := http.NewRequest(method, c.base+path, r)
	req.Header.Set("X-FlowCloud", "1")
	for i := 0; i < len(headers); i += 2 {
		req.Header.Set(headers[i], headers[i+1])
	}
	res, err := c.http.Do(req)
	if err != nil {
		c.t.Fatal(err)
	}
	defer res.Body.Close()
	out, _ := io.ReadAll(res.Body)
	if l := res.Header.Get("Location"); l != "" {
		return res.StatusCode, l
	}
	return res.StatusCode, string(out)
}

func (c client) want(code int, method, path string, body any) string {
	c.t.Helper()
	got, out := c.do(method, path, body)
	if got != code {
		c.t.Errorf("%s %s : %d, attendu %d (%s)", method, path, got, code, out)
	}
	return out
}

// Ces tests vident la base : ils exigent une base réservée, via FLOWCLOUD_TEST_DB.
func setupTest(t *testing.T, options ...func(*Server)) (newClient func() client, data string) {
	dsn := os.Getenv("FLOWCLOUD_TEST_DB")
	if dsn == "" {
		t.Skip("FLOWCLOUD_TEST_DB absent (voir make test)")
	}
	if u, err := url.Parse(dsn); err != nil || !strings.HasSuffix(u.Path, "_test") {
		t.Fatal("le nom de la base de test doit finir par _test")
	}
	ctx := context.Background()
	pool, err := db.Open(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	if _, err := pool.Exec(ctx, `TRUNCATE users, groups, pins, sessions, spaces, members, trash, shares, docs, index_files, media, albums, album_items RESTART IDENTITY CASCADE`); err != nil {
		t.Fatal(err)
	}
	data = t.TempDir()
	store, err := storage.New(data)
	if err != nil {
		t.Fatal(err)
	}
	app := &Server{DB: pool, Store: store, Web: fstest.MapFS{}}
	for _, o := range options {
		o(app)
	}
	srv := httptest.NewServer(app.Handler())
	t.Cleanup(srv.Close)
	return func() client {
		jar, _ := cookiejar.New(nil)
		return client{t, srv.URL, &http.Client{Jar: jar}}
	}, data
}

func TestShares(t *testing.T) {
	newClient, data := setupTest(t)
	alice, bob, anon := newClient(), newClient(), newClient()
	const pw = "test-password-123"
	alice.want(204, "POST", "/api/setup", map[string]any{"username": "alice", "password": pw})
	alice.want(201, "POST", "/api/users", map[string]any{"username": "bob", "password": pw})
	bob.want(204, "POST", "/api/login", map[string]any{"username": "bob", "password": pw})

	root := filepath.Join(data, "files", "alice")
	write := func(p, content string) {
		t.Helper()
		full := filepath.Join(root, p)
		os.MkdirAll(filepath.Dir(full), 0o750)
		if err := os.WriteFile(full, []byte(content), 0o640); err != nil {
			t.Fatal(err)
		}
	}
	write("Dossier/a.txt", "contenu A")
	write("prive.txt", "secret")

	share := func(body map[string]any) {
		t.Helper()
		alice.want(201, "POST", "/api/spaces/1/shares", body)
	}
	type info struct {
		ID                 int64
		Token, State, Path string
		Inherited          bool
	}
	list := func(p string) []info {
		t.Helper()
		var out []info
		json.Unmarshal([]byte(alice.want(200, "GET", "/api/spaces/1/shares?path="+url.QueryEscape(p), nil)), &out)
		return out
	}

	// Lien public sur un dossier, avec mot de passe.
	share(map[string]any{"path": "Dossier", "password": "sesame1"})
	link := list("Dossier")[0]
	pub := "/api/public/" + link.Token
	if out := anon.want(200, "GET", pub, nil); !strings.Contains(out, `"locked":true`) || strings.Contains(out, "Dossier") {
		t.Errorf("un lien verrouillé ne doit rien révéler : %s", out)
	}
	anon.want(401, "GET", pub+"/files", nil)
	anon.want(401, "GET", pub+"/content?path=a.txt", nil)
	anon.want(401, "POST", pub+"/unlock", map[string]any{"password": "faux"})
	anon.want(204, "POST", pub+"/unlock", map[string]any{"password": "sesame1"})
	if out := anon.want(200, "GET", pub+"/content?path=a.txt", nil); out != "contenu A" {
		t.Errorf("contenu du lien : %q", out)
	}
	anon.want(400, "GET", pub+"/content?path=../prive.txt", nil)
	anon.want(401, "GET", "/api/spaces/1/files", nil)
	alice.want(400, "POST", "/api/spaces/1/shares", map[string]any{"path": "Dossier", "canWrite": true})
	if got := list("Dossier/a.txt"); len(got) != 1 || !got[0].Inherited {
		t.Errorf("le partage hérité du dossier doit apparaître sur le fichier : %+v", got)
	}

	// Partage avec un utilisateur, en lecture puis en modification.
	share(map[string]any{"path": "Dossier", "username": "bob"})
	id := list("Dossier")[1].ID
	p := fmt.Sprintf("/api/spaces/p%d", id)
	bob.want(200, "GET", p+"/files", nil)
	bob.want(403, "POST", p+"/folders", map[string]any{"path": "x"})
	bob.want(404, "GET", "/api/spaces/1/files", nil)
	bob.want(400, "GET", p+"/content?path=../prive.txt", nil)
	anon.want(401, "GET", p+"/files", nil)
	alice.want(404, "GET", p+"/files", nil) // le partage ne sert qu'à son destinataire
	bob.want(404, "DELETE", fmt.Sprintf("/api/shares/%d", id), nil)
	alice.want(204, "PUT", fmt.Sprintf("/api/shares/%d", id), map[string]any{"canWrite": true})
	bob.want(201, "POST", p+"/folders", map[string]any{"path": "de bob"})
	bob.want(400, "DELETE", p+"/files?path=", nil) // pas le dossier partagé lui-même

	meta := "filename " + base64.StdEncoding.EncodeToString([]byte("b.txt")) + ",directory "
	code, location := bob.do("POST", p+"/uploads", nil, "Upload-Length", "3", "Upload-Metadata", meta)
	if code != 201 {
		t.Fatalf("upload partagé : %d %s", code, location)
	}
	if code, out := bob.do("PATCH", location, "abc", "Upload-Offset", "0"); code != 204 {
		t.Errorf("envoi : %d %s", code, out)
	}
	if b, _ := os.ReadFile(filepath.Join(root, "Dossier", "b.txt")); string(b) != "abc" {
		t.Errorf("fichier reçu : %q", b)
	}

	// Le partage suit un renommage.
	alice.want(204, "POST", "/api/spaces/1/move", map[string]any{"from": "Dossier", "to": "Renommé"})
	bob.want(200, "GET", p+"/files", nil)
	anon.want(200, "GET", pub+"/content?path=a.txt", nil)

	// Corbeille : suspendu, et rien n'est exposé par un nouveau dossier du même nom.
	alice.want(204, "DELETE", "/api/spaces/1/files?path="+url.QueryEscape("Renommé"), nil)
	write("Renommé/a.txt", "autre chose")
	anon.want(404, "GET", pub+"/content?path=a.txt", nil)
	bob.want(404, "GET", p+"/files", nil)
	var trash []struct{ ID int64 }
	json.Unmarshal([]byte(alice.want(200, "GET", "/api/spaces/1/trash", nil)), &trash)
	alice.want(204, "POST", fmt.Sprintf("/api/spaces/1/trash/%d/restore", trash[0].ID), nil)
	// Restauré sous « Renommé (2) » : le partage doit viser l'original, pas le nouveau.
	if out := anon.want(200, "GET", pub+"/content?path=a.txt", nil); out != "contenu A" {
		t.Errorf("après restauration : %q", out)
	}
	if got := list("Renommé (2)"); len(got) != 2 {
		t.Errorf("partages après restauration : %+v", got)
	}

	// Remplacement hors de l'application : le lien se rompt au lieu d'exposer le nouveau contenu.
	os.Rename(filepath.Join(root, "Renommé (2)"), filepath.Join(root, "ailleurs"))
	write("Renommé (2)/a.txt", "intrus")
	anon.want(404, "GET", pub+"/content?path=a.txt", nil)
	if got := list("Renommé (2)"); got[0].State != "broken" {
		t.Errorf("état attendu broken : %+v", got)
	}
	alice.want(204, "POST", fmt.Sprintf("/api/shares/%d/reactivate", link.ID), nil)
	anon.want(200, "GET", pub+"/files", nil) // le mot de passe déjà saisi reste valable

	// Changer le mot de passe invalide les accès ouverts ; supprimer coupe le lien.
	alice.want(204, "PUT", fmt.Sprintf("/api/shares/%d", link.ID), map[string]any{"password": "nouveau1"})
	anon.want(401, "GET", pub+"/files", nil)
	alice.want(204, "DELETE", fmt.Sprintf("/api/shares/%d", link.ID), nil)
	anon.want(404, "GET", pub, nil)
}

// Retirer quelqu'un d'une équipe doit couper les partages qu'il a créés.
func TestSharesFollowMembership(t *testing.T) {
	newClient, data := setupTest(t)
	admin, bob, anon := newClient(), newClient(), newClient()
	const pw = "test-password-123"
	admin.want(204, "POST", "/api/setup", map[string]any{"username": "admin", "password": pw})
	admin.want(201, "POST", "/api/users", map[string]any{"username": "bob", "password": pw})
	bob.want(204, "POST", "/api/login", map[string]any{"username": "bob", "password": pw})
	admin.want(201, "POST", "/api/groups", map[string]any{"name": "Asso"})
	admin.want(204, "PUT", "/api/groups/1/members", map[string]any{"username": "admin", "role": "manager"})
	admin.want(204, "PUT", "/api/groups/1/folders", map[string]any{"kind": "photos", "enabled": true})
	// espaces : 1-2 = admin, 3-4 = bob, 5 = équipe
	admin.want(204, "PUT", "/api/groups/1/members", map[string]any{"username": "bob", "role": "editor"})
	os.WriteFile(filepath.Join(data, "photos", "Équipe - Asso", "doc.txt"), []byte("x"), 0o640)
	bob.want(201, "POST", "/api/spaces/5/shares", map[string]any{"path": "doc.txt"})
	var got []struct{ Token string }
	json.Unmarshal([]byte(admin.want(200, "GET", "/api/shares", nil)), &got)
	pub := "/api/public/" + got[0].Token
	anon.want(200, "GET", pub+"/content", nil)
	admin.want(204, "PUT", "/api/groups/1/members", map[string]any{"username": "bob", "role": "viewer"})
	anon.want(404, "GET", pub+"/content", nil)
	bob.want(403, "POST", "/api/spaces/5/shares", map[string]any{"path": "doc.txt"})
}

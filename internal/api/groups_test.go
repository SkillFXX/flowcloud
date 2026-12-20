package api

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestGroupsAccountsDetails(t *testing.T) {
	newClient, data := setupTest(t)
	admin, bob, carol := newClient(), newClient(), newClient()
	const pw = "test-password-123"
	admin.want(204, "POST", "/api/setup", map[string]any{"email": "admin@test.fr", "password": pw})
	admin.want(201, "POST", "/api/users", map[string]any{"email": "bob@test.fr", "password": pw})
	admin.want(201, "POST", "/api/users", map[string]any{"email": "carol@test.fr", "password": pw})
	login := func(c client, name, password string, code int) {
		c.want(code, "POST", "/api/login", map[string]any{"email": name + "@test.fr", "password": password})
	}
	login(bob, "bob", pw, 204)
	login(carol, "carol", pw, 204)

	// Groupes : réservés à l'administrateur.
	bob.want(403, "POST", "/api/groups", map[string]any{"name": "Asso"})
	admin.want(201, "POST", "/api/groups", map[string]any{"name": "Asso"})
	admin.want(409, "POST", "/api/groups", map[string]any{"name": "Asso"})
	admin.want(204, "PUT", "/api/groups/1/members", map[string]any{"username": "bob"})

	// Galeries : chacun crée les siennes, « Mes photos » ne se partage pas.
	// espaces : 1-2 admin, 3-4 bob, 5-6 carol, puis les galeries
	admin.want(400, "POST", "/api/spaces/2/shares", map[string]any{"path": "x"})
	var created struct{ ID int64 }
	json.Unmarshal([]byte(bob.want(201, "POST", "/api/galleries", map[string]any{"name": "Vacances"})), &created)
	gallery := fmt.Sprintf("/api/galleries/%d", created.ID)
	files := fmt.Sprintf("/api/spaces/%d/files", created.ID)
	bob.want(201, "POST", "/api/galleries", map[string]any{"name": "Vacances"}) // même nom, autre dossier
	carol.want(404, "GET", files, nil)
	admin.want(404, "GET", files, nil) // administrateur, mais pas invité
	carol.want(404, "PUT", gallery+"/shares", map[string]any{"username": "carol"})
	bob.want(400, "PUT", gallery+"/shares", map[string]any{"username": "bob"})
	bob.want(204, "PUT", gallery+"/shares", map[string]any{"username": "carol"})
	carol.want(200, "GET", files, nil)
	carol.want(403, "POST", fmt.Sprintf("/api/spaces/%d/folders", created.ID), map[string]any{"path": "a"})
	bob.want(204, "PUT", gallery+"/shares", map[string]any{"username": "carol", "remove": true})
	carol.want(404, "GET", files, nil)
	// Partagée avec un groupe : l'accès suit la composition du groupe.
	bob.want(204, "PUT", gallery+"/shares", map[string]any{"group": "Asso", "canWrite": true})
	carol.want(404, "GET", files, nil)
	admin.want(204, "PUT", "/api/groups/1/members", map[string]any{"username": "carol"})
	carol.want(201, "POST", fmt.Sprintf("/api/spaces/%d/folders", created.ID), map[string]any{"path": "a"})
	admin.want(204, "PUT", "/api/groups/1/members", map[string]any{"username": "carol", "remove": true})
	carol.want(404, "GET", files, nil)
	carol.want(404, "DELETE", gallery, nil)
	os.WriteFile(filepath.Join(data, "photos", "Galerie - Vacances", "x.jpg"), []byte("x"), 0o640)
	bob.want(409, "DELETE", gallery, nil)
	bob.want(204, "PUT", gallery, map[string]any{"name": "Été"})
	bob.want(200, "GET", gallery+"/shares", nil)

	// Partage vers un groupe : suit la composition du groupe.
	admin.want(201, "POST", "/api/groups", map[string]any{"name": "Voisins"})
	admin.want(201, "POST", "/api/spaces/1/folders", map[string]any{"path": "Plans"})
	admin.want(201, "POST", "/api/spaces/1/shares", map[string]any{"path": "Plans", "group": "Voisins"})
	admin.want(409, "POST", "/api/spaces/1/shares", map[string]any{"path": "Plans", "group": "Voisins"})
	carol.want(404, "GET", "/api/spaces/p1/files", nil)
	admin.want(204, "PUT", "/api/groups/3/members", map[string]any{"username": "carol"})
	carol.want(200, "GET", "/api/spaces/p1/files", nil)
	if out := carol.want(200, "GET", "/api/shared-with-me", nil); !strings.Contains(out, "Plans") {
		t.Errorf("partagé avec moi : %s", out)
	}
	bob.want(404, "GET", "/api/spaces/p1/files", nil)

	// Détails et historique : suivent le fichier, rien pour un destinataire.
	admin.want(201, "POST", "/api/spaces/1/folders", map[string]any{"path": "Plans/a"})
	admin.want(204, "POST", "/api/spaces/1/move", map[string]any{"from": "Plans/a", "to": "Plans/b"})
	var d struct {
		Role     string
		Folders  int
		Access   []member
		Activity []event
	}
	json.Unmarshal([]byte(admin.want(200, "GET", "/api/spaces/1/details?path=Plans", nil)), &d)
	if d.Folders != 1 || len(d.Access) != 1 || len(d.Activity) < 3 || d.Activity[0].Action != "moved" || d.Activity[0].User != "admin" {
		t.Errorf("détails : %+v", d)
	}
	json.Unmarshal([]byte(carol.want(200, "GET", "/api/spaces/p1/details?path=", nil)), &d)
	if d.Role != "viewer" || len(d.Access) != 0 || len(d.Activity) != 0 {
		t.Errorf("détails côté destinataire : %+v", d)
	}
	admin.want(204, "DELETE", "/api/spaces/1/files?path=Plans%2Fb", nil)
	var trash []struct{ ID int64 }
	json.Unmarshal([]byte(admin.want(200, "GET", "/api/spaces/1/trash", nil)), &trash)
	admin.want(201, "POST", "/api/spaces/1/folders", map[string]any{"path": "Plans/b"})
	json.Unmarshal([]byte(admin.want(200, "GET", "/api/spaces/1/details?path=Plans%2Fb", nil)), &d)
	if len(d.Activity) != 1 {
		t.Errorf("un nouveau dossier ne doit pas hériter de l'historique : %+v", d.Activity)
	}

	// Épingles : suivent le renommage, disparaissent avec le dossier, propres à chacun.
	pins := func(c client) (out []pin) {
		json.Unmarshal([]byte(c.want(200, "GET", "/api/pins", nil)), &out)
		return
	}
	admin.want(201, "POST", "/api/pins", map[string]any{"space": "1", "path": "Plans/b"})
	admin.want(201, "POST", "/api/pins", map[string]any{"space": "1", "path": "Plans/b"})
	admin.want(400, "POST", "/api/pins", map[string]any{"space": "1", "path": ""})
	bob.want(404, "POST", "/api/pins", map[string]any{"space": "1", "path": "Plans"})
	carol.want(201, "POST", "/api/pins", map[string]any{"space": "p1", "path": "b"})
	carol.want(201, "POST", "/api/pins", map[string]any{"space": "p1", "path": ""})
	admin.want(204, "POST", "/api/spaces/1/move", map[string]any{"from": "Plans/b", "to": "Plans/c"})
	if p := pins(admin); len(p) != 1 || p[0].Path != "Plans/c" || p[0].Name != "c" {
		t.Errorf("épingles : %+v", p)
	}
	if p := pins(carol); len(p) != 2 || p[0].Space != "p1" || p[0].Path != "c" || p[1].Path != "" || p[1].Name != "Plans" {
		t.Errorf("épingles du destinataire : %+v", p)
	}
	if p := pins(bob); len(p) != 0 {
		t.Errorf("épingles d'un autre : %+v", p)
	}
	admin.want(204, "DELETE", "/api/spaces/1/files?path=Plans%2Fc", nil)
	if p := pins(admin); len(p) != 0 {
		t.Errorf("dossier à la corbeille encore épinglé : %+v", p)
	}

	// Téléchargement d'une sélection.
	os.WriteFile(filepath.Join(data, "files", "admin", "note.txt"), []byte("x"), 0o640)
	zip := admin.want(200, "GET", "/api/spaces/1/zip?path=&name=Plans&name=note.txt", nil)
	if !strings.Contains(zip, "Plans/") || !strings.Contains(zip, "note.txt") {
		t.Error("archive incomplète")
	}
	bob.want(404, "GET", "/api/spaces/1/zip?path=&name=note.txt", nil)
	admin.want(400, "GET", "/api/spaces/1/zip?path=&name=..", nil)

	admin.want(204, "DELETE", "/api/groups/3", nil)
	carol.want(404, "GET", "/api/spaces/p1/files", nil)

	// Profil.
	bob.want(400, "PUT", "/api/account", map[string]any{"email": "pas une adresse"})
	bob.want(204, "PUT", "/api/account", map[string]any{"name": "Robert", "email": "bob@test.fr", "password": "test-password-123"})
	if out := carol.want(200, "GET", "/api/people", nil); !strings.Contains(out, `"Robert"`) || strings.Contains(out, "test.fr") {
		t.Errorf("annuaire : %s", out)
	}
	if out := carol.want(200, "GET", "/api/account", nil); strings.Contains(out, "Robert") {
		t.Errorf("profil d'un autre : %s", out)
	}
	if out := admin.want(200, "GET", "/api/users", nil); !strings.Contains(out, "bob@test.fr") {
		t.Errorf("liste des comptes : %s", out)
	}

	// Mots de passe et désactivation.
	bob.want(403, "PUT", "/api/users/3", map[string]any{"password": "autre-mot-de-passe"})
	admin.want(400, "PUT", "/api/users/1", map[string]any{"admin": false})
	bob.want(400, "PUT", "/api/account/password", map[string]any{"current": "faux", "password": "nouveau-mot-de-passe"})
	bob.want(204, "PUT", "/api/account/password", map[string]any{"current": pw, "password": "nouveau-mot-de-passe"})
	bob.want(200, "GET", "/api/spaces", nil)
	admin.want(204, "PUT", "/api/users/2", map[string]any{"password": "encore-un-autre-mdp"})
	bob.want(401, "GET", "/api/spaces", nil)
	login(bob, "bob", "nouveau-mot-de-passe", 401)
	login(bob, "bob", "encore-un-autre-mdp", 204)
	admin.want(204, "PUT", "/api/users/2", map[string]any{"disabled": true})
	bob.want(401, "GET", "/api/spaces", nil)
	login(bob, "bob", "encore-un-autre-mdp", 401)
}

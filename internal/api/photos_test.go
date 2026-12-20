package api

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"flowcloud/internal/index"
)

// Essai avec les vrais outils : ignoré s'ils ne sont pas installés (make test les fournit).
func TestPhotos(t *testing.T) {
	for _, tool := range []string{"exiftool", "vipsthumbnail", "ffmpeg"} {
		if _, err := exec.LookPath(tool); err != nil {
			t.Skip(tool + " absent")
		}
	}
	var x *index.Indexer
	newClient, data := setupTest(t, func(s *Server) { x = index.New(s.DB, s.Store, ""); s.Process = x.ProcessOne })
	alice, bob := newClient(), newClient()
	const pw = "test-password-123"
	alice.want(204, "POST", "/api/setup", map[string]any{"email": "alice@test.fr", "password": pw})
	alice.want(201, "POST", "/api/users", map[string]any{"email": "bob@test.fr", "password": pw})
	bob.want(204, "POST", "/api/login", map[string]any{"email": "bob@test.fr", "password": pw})

	run := func(name string, args ...string) {
		t.Helper()
		if out, err := exec.Command(name, args...).CombinedOutput(); err != nil {
			t.Fatalf("%s : %v %s", name, err, out)
		}
	}
	root := filepath.Join(data, "photos", "alice")
	os.MkdirAll(filepath.Join(root, "vrac"), 0o750)
	photoFile := filepath.Join(root, "vrac", "plage.jpg")
	run("ffmpeg", "-v", "error", "-f", "lavfi", "-i", "color=blue:s=800x600", "-frames:v", "1", photoFile)
	run("exiftool", "-q", "-overwrite_original", "-DateTimeOriginal=2019:08:14 17:30:00",
		"-GPSLatitude=43.5", "-GPSLatitudeRef=N", "-GPSLongitude=1.25", "-GPSLongitudeRef=W", photoFile)
	// Vidéo dans un format que les navigateurs ne lisent pas, datée par son nom.
	videoFile := filepath.Join(root, "VID_20240102_101500.mp4")
	run("ffmpeg", "-v", "error", "-f", "lavfi", "-i", "color=red:s=320x240:d=2", "-c:v", "mpeg4", videoFile)
	os.WriteFile(filepath.Join(root, "casse.jpg"), []byte("pas une image"), 0o640)
	os.WriteFile(filepath.Join(root, "notes.txt"), []byte("ignoré"), 0o640)

	process := func() {
		t.Helper()
		ctx := context.Background()
		if err := x.Scan(ctx); err != nil {
			t.Fatal(err)
		}
		for {
			more, err := x.ProcessNext(ctx)
			if err != nil {
				t.Fatal(err)
			}
			if !more {
				return
			}
		}
	}
	process()

	var tl struct {
		Days []struct {
			Day   string
			Count int
		}
		Pending int
	}
	json.Unmarshal([]byte(alice.want(200, "GET", "/api/spaces/2/timeline", nil)), &tl)
	// casse.jpg reste listé, à sa date de fichier (le mois courant).
	if tl.Pending != 0 || len(tl.Days) != 3 || !strings.HasPrefix(tl.Days[1].Day, "2024-01-") || tl.Days[2].Day != "2019-08-14" {
		t.Fatalf("chronologie : %+v", tl)
	}
	month := func(m string) photo {
		t.Helper()
		var list []photo
		json.Unmarshal([]byte(alice.want(200, "GET", "/api/spaces/2/media?month="+m, nil)), &list)
		if len(list) != 1 {
			t.Fatalf("%s : %+v", m, list)
		}
		return list[0]
	}
	p := month("2019-08")
	if p.Width != 800 || p.Lat == nil || *p.Lat != 43.5 || *p.Lon != -1.25 || p.Taken.Hour() != 17 {
		t.Errorf("métadonnées : %+v", p)
	}
	// Souvenirs : même jour et même mois, les années passées seulement.
	memories := func(date string) string {
		return alice.want(200, "GET", "/api/spaces/2/memories?date="+date, nil)
	}
	if o := memories("2026-08-14"); !strings.Contains(o, fmt.Sprintf(`"id":%d,`, p.ID)) {
		t.Errorf("souvenir d'il y a 7 ans : %s", o)
	}
	for _, date := range []string{"2026-08-15", "2019-08-14"} {
		if o := memories(date); o != "[]\n" {
			t.Errorf("%s : %s", date, o)
		}
	}
	bob.want(404, "GET", "/api/spaces/2/memories?date=2026-08-14", nil)
	v := month("2024-01")
	if !v.Video || v.Duration < 1 {
		t.Errorf("vidéo : %+v", v)
	}
	for _, variant := range []string{"thumb", "preview", "original"} {
		alice.want(200, "GET", fmt.Sprintf("/api/media/%d/%s", p.ID, variant), nil)
		bob.want(404, "GET", fmt.Sprintf("/api/media/%d/%s", p.ID, variant), nil)
	}
	bob.want(404, "GET", "/api/spaces/2/timeline", nil)
	alice.want(404, "GET", "/api/spaces/1/timeline", nil) // un espace de fichiers n'en a pas
	code, converted := alice.do("GET", fmt.Sprintf("/api/media/%d/video", v.ID), nil)
	original, _ := os.ReadFile(videoFile)
	if code != 200 || converted == string(original) {
		t.Error("la vidéo aurait dû être convertie, sans toucher à l'original")
	}

	// Albums : le contenu est retrouvé par empreinte, et reste privé.
	var created struct{ ID int64 }
	json.Unmarshal([]byte(alice.want(201, "POST", "/api/spaces/2/albums", map[string]any{"name": "Vacances"})), &created)
	album := fmt.Sprintf("/api/albums/%d", created.ID)
	inAlbum := fmt.Sprintf("/api/spaces/2/media?month=2019-08&album=%d", created.ID)
	alice.want(204, "POST", album+"/items", map[string]any{"media": []int64{p.ID}})
	bob.want(404, "POST", album+"/items", map[string]any{"media": []int64{p.ID}})
	bob.want(404, "DELETE", album, nil)
	bob.want(200, "GET", fmt.Sprintf("/api/spaces/4/timeline?album=%d", created.ID), nil)
	if out := bob.want(200, "GET", fmt.Sprintf("/api/spaces/4/media?month=2019-08&album=%d", created.ID), nil); out != "[]\n" {
		t.Errorf("album d'un autre : %s", out)
	}

	// Déplacée à la main : même élément, mêmes miniatures.
	moved := filepath.Join(root, "ailleurs.jpg")
	os.Rename(photoFile, moved)
	process()
	if after := month("2019-08"); after.ID != p.ID || after.Path != "ailleurs.jpg" {
		t.Errorf("après déplacement : %+v", after)
	}
	alice.want(200, "GET", fmt.Sprintf("/api/media/%d/thumb", p.ID), nil)

	// Modification des informations : écrite dans le fichier, album conservé.
	info := fmt.Sprintf("/api/media/%d/info", p.ID)
	bob.want(404, "PUT", info, map[string]any{"description": "x"})
	alice.want(400, "PUT", info, map[string]any{"position": true, "lat": 200, "lon": 0})
	alice.want(204, "PUT", info, map[string]any{"taken": "2018-05-03T09:15", "position": true, "lat": -33.5, "lon": 151.25,
		"description": "Été à la plage"})
	out, err := exec.Command("exiftool", "-n", "-s3", "-DateTimeOriginal", "-GPSLatitude#", "-GPSLatitudeRef", "-XMP-dc:Description", moved).Output()
	if err != nil || string(out) != "2018:05:03 09:15:00\n-33.5\nS\nÉté à la plage\n" {
		t.Errorf("métadonnées écrites : %q %v", out, err)
	}
	edited := month("2018-05")
	if edited.ID != p.ID || *edited.Lat != -33.5 || *edited.Lon != 151.25 || edited.Description != "Été à la plage" || !edited.Writable {
		t.Errorf("après modification : %+v", edited)
	}
	if o := alice.want(200, "GET", fmt.Sprintf("/api/spaces/2/media?month=2018-05&album=%d", created.ID), nil); o == "[]\n" {
		t.Error("la photo modifiée a quitté son album")
	}
	if o := alice.want(200, "GET", "/api/spaces/2/geo", nil); !strings.Contains(o, "151.25") {
		t.Errorf("carte : %s", o)
	}
	bob.want(404, "GET", "/api/spaces/2/geo", nil)
	// Vidéo : mêmes champs, autres balises.
	alice.want(204, "PUT", fmt.Sprintf("/api/media/%d/info", v.ID),
		map[string]any{"taken": "2017-03-02T18:00", "position": true, "lat": 48.85, "lon": 2.35, "description": "Anniversaire"})
	if nv := month("2017-03"); !nv.Video || nv.Lat == nil || nv.Description != "Anniversaire" || nv.Taken.Hour() != 18 {
		t.Errorf("vidéo modifiée : %+v", nv)
	}
	// Retour à la date d'origine pour la suite.
	alice.want(204, "PUT", info, map[string]any{"taken": "2019-08-14T17:30"})

	// Envoi par le site : rangé par année et mois de prise de vue ; le reste est refusé.
	content, _ := os.ReadFile(moved)
	meta := func(n string) string {
		return "filename " + base64.StdEncoding.EncodeToString([]byte(n)) + ",directory "
	}
	if code, _ := alice.do("POST", "/api/spaces/2/uploads", nil, "Upload-Length", "3", "Upload-Metadata", meta("x.exe")); code != 400 {
		t.Errorf("type refusé : %d", code)
	}
	send := func(name string, content []byte) {
		t.Helper()
		_, loc := alice.do("POST", "/api/spaces/2/uploads", nil, "Upload-Length", fmt.Sprint(len(content)), "Upload-Metadata", meta(name))
		if code, out := alice.do("PATCH", loc, string(content), "Upload-Offset", "0"); code != 204 {
			t.Fatalf("envoi : %d %s", code, out)
		}
	}
	// Déjà présente sous un autre nom : ignorée.
	send("envoi.jpg", content)
	if found, _ := filepath.Glob(filepath.Join(root, "*", "*", "envoi.jpg")); len(found) != 0 {
		t.Errorf("doublon enregistré : %v", found)
	}
	// Un contenu différent, même d'un octet, est rangé à sa date.
	send("envoi.jpg", append(content, 0))
	if _, err := os.Stat(filepath.Join(root, "2019", "08", "envoi.jpg")); err != nil {
		t.Error("l'envoi devait être rangé dans 2019/08")
	}
	os.Remove(filepath.Join(root, "2019", "08", "envoi.jpg"))

	// Copie vers la photothèque Famille : l'original reste.
	alice.want(201, "POST", "/api/galleries", map[string]any{"name": "Famille"})
	transfer := fmt.Sprintf("/api/media/%d/transfer", p.ID)
	bob.want(404, "POST", transfer, map[string]any{"space": 5})
	alice.want(400, "POST", transfer, map[string]any{"space": 1})
	alice.want(204, "POST", transfer, map[string]any{"space": 5})
	family := filepath.Join(data, "photos", "Galerie - Famille", "ailleurs.jpg")
	if a, b := fileContent(family), fileContent(moved); a == "" || a != b {
		t.Error("la copie dans Famille est absente ou différente")
	}

	// À la corbeille : disparaît aussitôt de la chronologie.
	alice.want(204, "DELETE", "/api/spaces/2/files?path=ailleurs.jpg", nil)
	var list []photo
	json.Unmarshal([]byte(alice.want(200, "GET", "/api/spaces/2/media?month=2019-08", nil)), &list)
	if len(list) != 0 {
		t.Errorf("encore visible : %+v", list)
	}
	// Restaurée : de nouveau dans son album.
	var trash []struct{ ID int64 }
	json.Unmarshal([]byte(alice.want(200, "GET", "/api/spaces/2/trash", nil)), &trash)
	alice.want(204, "POST", fmt.Sprintf("/api/spaces/2/trash/%d/restore", trash[0].ID), nil)
	process()
	json.Unmarshal([]byte(alice.want(200, "GET", inAlbum, nil)), &list)
	if len(list) != 1 {
		t.Errorf("album après restauration : %+v", list)
	}
}

func fileContent(file string) string {
	b, _ := os.ReadFile(file)
	return string(b)
}

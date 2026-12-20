package api

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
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
	newClient, data := setupTest(t, func(s *Server) { x = index.New(s.DB, s.Store, "") })
	alice, bob := newClient(), newClient()
	const pw = "test-password-123"
	alice.want(204, "POST", "/api/setup", map[string]any{"username": "alice", "password": pw})
	alice.want(201, "POST", "/api/users", map[string]any{"username": "bob", "password": pw})
	bob.want(204, "POST", "/api/login", map[string]any{"username": "bob", "password": pw})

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
		Months []struct {
			Month string
			Count int
		}
		Pending int
	}
	json.Unmarshal([]byte(alice.want(200, "GET", "/api/spaces/2/timeline", nil)), &tl)
	// casse.jpg reste listé, à sa date de fichier (le mois courant).
	if tl.Pending != 0 || len(tl.Months) != 3 || tl.Months[1].Month != "2024-01" || tl.Months[2].Month != "2019-08" {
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

	// Déplacée à la main : même élément, mêmes miniatures.
	moved := filepath.Join(root, "ailleurs.jpg")
	os.Rename(photoFile, moved)
	process()
	if after := month("2019-08"); after.ID != p.ID || after.Path != "ailleurs.jpg" {
		t.Errorf("après déplacement : %+v", after)
	}
	alice.want(200, "GET", fmt.Sprintf("/api/media/%d/thumb", p.ID), nil)

	// Envoi par le site : rangé par année et mois de prise de vue ; le reste est refusé.
	content, _ := os.ReadFile(moved)
	meta := func(n string) string {
		return "filename " + base64.StdEncoding.EncodeToString([]byte(n)) + ",directory "
	}
	if code, _ := alice.do("POST", "/api/spaces/2/uploads", nil, "Upload-Length", "3", "Upload-Metadata", meta("x.exe")); code != 400 {
		t.Errorf("type refusé : %d", code)
	}
	_, loc := alice.do("POST", "/api/spaces/2/uploads", nil, "Upload-Length", fmt.Sprint(len(content)), "Upload-Metadata", meta("envoi.jpg"))
	if code, out := alice.do("PATCH", loc, string(content), "Upload-Offset", "0"); code != 204 {
		t.Fatalf("envoi : %d %s", code, out)
	}
	if _, err := os.Stat(filepath.Join(root, "2019", "08", "envoi.jpg")); err != nil {
		t.Error("l'envoi devait être rangé dans 2019/08")
	}

	// À la corbeille : disparaît aussitôt de la chronologie.
	alice.want(204, "DELETE", "/api/spaces/2/files?path=ailleurs.jpg", nil)
	var list []photo
	json.Unmarshal([]byte(alice.want(200, "GET", "/api/spaces/2/media?month=2019-08", nil)), &list)
	if len(list) != 0 {
		t.Errorf("encore visible : %+v", list)
	}
}

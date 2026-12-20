package api

import (
	"archive/zip"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func makeZip(t *testing.T, file string, fill func(*zip.Writer)) {
	t.Helper()
	f, err := os.Create(file)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	z := zip.NewWriter(f)
	fill(z)
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
}

func entry(t *testing.T, z *zip.Writer, name, content string) {
	t.Helper()
	w, err := z.Create(name)
	if err != nil {
		t.Fatal(err)
	}
	w.Write([]byte(content))
}

func TestExtract(t *testing.T) {
	newClient, data := setupTest(t)
	admin := newClient()
	admin.want(204, "POST", "/api/setup", map[string]any{"email": "admin@test.fr", "password": "test-password-123"})
	root := filepath.Join(data, "files", "admin")
	extract := func(status int, name string) string {
		t.Helper()
		return admin.want(status, "POST", "/api/spaces/1/extract", map[string]any{"path": name})
	}

	makeZip(t, filepath.Join(root, "ok.zip"), func(z *zip.Writer) {
		entry(t, z, "a.txt", "bonjour")
		entry(t, z, "sous/dossier/b.txt", "salut")
		entry(t, z, "\x82t\x82.txt", "été") // « été » en CP850
		link := &zip.FileHeader{Name: "lien"}
		link.SetMode(fs.ModeSymlink | 0o777)
		w, _ := z.CreateHeader(link)
		w.Write([]byte("/etc/passwd"))
	})
	extract(201, "ok.zip")
	for name, want := range map[string]string{"ok/a.txt": "bonjour", "ok/sous/dossier/b.txt": "salut", "ok/été.txt": "été"} {
		if got, err := os.ReadFile(filepath.Join(root, name)); err != nil || string(got) != want {
			t.Errorf("%s : %q %v", name, got, err)
		}
	}
	if _, err := os.Lstat(filepath.Join(root, "ok", "lien")); err == nil {
		t.Error("un lien symbolique a été créé")
	}
	// Jamais d'écrasement : un second dossier.
	if out := extract(201, "ok.zip"); !strings.Contains(out, "ok (2)") {
		t.Errorf("seconde extraction : %s", out)
	}

	makeZip(t, filepath.Join(root, "bombe.zip"), func(z *zip.Writer) {
		w, _ := z.Create("zeros")
		block := make([]byte, 1<<20)
		for range 150 {
			w.Write(block)
		}
	})
	extract(413, "bombe.zip")
	makeZip(t, filepath.Join(root, "sortie.zip"), func(z *zip.Writer) {
		entry(t, z, "bon.txt", "x")
		entry(t, z, "../../evasion.txt", "x")
	})
	extract(400, "sortie.zip")
	makeZip(t, filepath.Join(root, "double.zip"), func(z *zip.Writer) {
		entry(t, z, "a", "1")
		entry(t, z, "a", "2")
	})
	extract(400, "double.zip")
	// Taille annoncée inférieure au contenu réel : la vérification ne peut pas être contournée.
	makeZip(t, filepath.Join(root, "menteur.zip"), func(z *zip.Writer) {
		w, _ := z.CreateRaw(&zip.FileHeader{Name: "m", Method: zip.Store, CompressedSize64: 100, UncompressedSize64: 1})
		w.Write(make([]byte, 100))
	})
	extract(400, "menteur.zip")
	os.WriteFile(filepath.Join(root, "faux.zip"), []byte("pas une archive"), 0o640)
	extract(400, "faux.zip")

	// Un refus ne laisse rien derrière lui.
	for _, name := range []string{"bombe", "sortie", "double", "menteur", "faux"} {
		if _, err := os.Lstat(filepath.Join(root, name)); err == nil {
			t.Errorf("%s : dossier laissé après un refus", name)
		}
	}
	if left, _ := filepath.Glob(filepath.Join(data, ".flowcloud", "uploads", "extract-*")); len(left) != 0 {
		t.Errorf("restes : %v", left)
	}
}

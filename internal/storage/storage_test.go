package storage

import (
	"os"
	"path/filepath"
	"testing"
)

func TestResolveRefusesEscapes(t *testing.T) {
	root := t.TempDir()
	if err := os.Symlink("/etc", filepath.Join(root, "link")); err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{"..", "../x", "a/../../x", "link", "link/passwd", ".flowcloud/trash", "a\\..\\b", "a//b"} {
		if got, err := Resolve(root, p); err == nil {
			t.Errorf("Resolve(%q) = %q, attendu : erreur", p, got)
		}
	}
	got, err := Resolve(root, "/dossier/fichier.txt")
	if err != nil || got != filepath.Join(root, "dossier", "fichier.txt") {
		t.Errorf("chemin valide : %q, %v", got, err)
	}
}

func TestNeverOverwrites(t *testing.T) {
	s, err := New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	root := s.SpaceRoot("files", "a")
	os.MkdirAll(root, 0o750)
	write := func(p, content string) {
		if err := os.WriteFile(p, []byte(content), 0o640); err != nil {
			t.Fatal(err)
		}
	}
	read := func(p string) string { b, _ := os.ReadFile(p); return string(b) }
	a, b := filepath.Join(root, "a.txt"), filepath.Join(root, "b.txt")
	write(a, "A")
	write(b, "B")
	if err := s.Move(a, b); err != ErrExists {
		t.Fatalf("Move sur un fichier existant : %v", err)
	}
	tmp := filepath.Join(s.UploadDir(), "x")
	write(tmp, "nouveau")
	if _, err := s.Place(tmp, a); err != nil {
		t.Fatal(err)
	}
	if read(a) != "A" || read(filepath.Join(root, "a (2).txt")) != "nouveau" {
		t.Fatal("l'upload a écrasé le fichier existant")
	}
	if err := s.Trash(a, 1); err != nil {
		t.Fatal(err)
	}
	write(a, "autre")
	if _, err := s.Restore(1, a); err != nil {
		t.Fatal(err)
	}
	if read(a) != "autre" || read(filepath.Join(root, "a (3).txt")) != "A" {
		t.Fatal("la restauration a écrasé ou perdu un fichier")
	}
}

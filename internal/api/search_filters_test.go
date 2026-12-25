package api

import (
	"context"
	"encoding/json"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"flowcloud/internal/index"
)

// Filtres de la recherche : champs, type de fichier, dates.
func TestSearchFilters(t *testing.T) {
	var x *index.Indexer
	newClient, data := setupTest(t, func(s *Server) { x = index.New(s.DB, s.Store, "") })
	alice := newClient()
	alice.want(204, "POST", "/api/setup", map[string]any{"email": "alice@test.fr", "password": "test-password-123"})
	root := filepath.Join(data, "files", "alice")
	os.MkdirAll(filepath.Join(root, "Factures"), 0o750)
	os.WriteFile(filepath.Join(root, "Factures", "edf.pdf"), []byte("x"), 0o640)
	os.WriteFile(filepath.Join(root, "Factures", "photo.png"), []byte("x"), 0o640)
	os.WriteFile(filepath.Join(root, "facture-ancienne.txt"), []byte("x"), 0o640)
	old := time.Now().AddDate(-2, 0, 0)
	os.Chtimes(filepath.Join(root, "facture-ancienne.txt"), old, old)
	if err := x.Scan(context.Background()); err != nil {
		t.Fatal(err)
	}
	names := func(query string) map[string]bool {
		t.Helper()
		var out []result
		if err := json.Unmarshal([]byte(alice.want(200, "GET", "/api/search?q=fact&"+query, nil)), &out); err != nil {
			t.Fatal(err)
		}
		m := map[string]bool{}
		for _, r := range out {
			m[r.Name] = true
		}
		return m
	}
	expect := func(query string, want ...string) {
		t.Helper()
		got := names(query)
		if len(got) != len(want) {
			t.Errorf("%s : %v, attendu %v", query, got, want)
			return
		}
		for _, w := range want {
			if !got[w] {
				t.Errorf("%s : %v, attendu %v", query, got, want)
			}
		}
	}
	// Le contenu d'un dossier ne sort pas parce que le dossier porte le nom cherché, sauf demande.
	expect("", "Factures", "facture-ancienne.txt")
	expect("fields=name,folder,content", "Factures", "edf.pdf", "photo.png", "facture-ancienne.txt")
	expect("fields=name", "Factures", "facture-ancienne.txt")
	expect("fields=folder", "Factures", "edf.pdf", "photo.png")
	expect("type=image")
	expect("fields=folder&type=image", "photo.png")
	expect("fields=name,folder&type=document", "edf.pdf", "facture-ancienne.txt")
	expect("type=folder", "Factures")
	expect("before="+url.QueryEscape(time.Now().AddDate(-1, 0, 0).Format("2006-01-02")), "facture-ancienne.txt")
	expect("fields=folder&after="+url.QueryEscape(time.Now().AddDate(-1, 0, 0).Format("2006-01-02")), "edf.pdf", "photo.png")
	expect("type=image&fields=name")

	// Classement : le nom exact, puis le début du nom, puis le reste ; et les mots partagés avec le dossier.
	for _, n := range []string{"ma-piscine.txt", "piscine-devis.txt", "piscine.txt"} {
		os.WriteFile(filepath.Join(root, n), []byte("x"), 0o640)
	}
	if err := x.Scan(context.Background()); err != nil {
		t.Fatal(err)
	}
	for q, want := range map[string]string{
		"piscine": "piscine.txt piscine-devis.txt ma-piscine.txt", "devis piscine": "piscine-devis.txt",
		"factures photo": "photo.png", "facture edf": "edf.pdf", "pissine": "~", "zzzz": "",
	} {
		var out []result
		json.Unmarshal([]byte(alice.want(200, "GET", "/api/search?q="+url.QueryEscape(q), nil)), &out)
		got := ""
		for _, r := range out {
			got = strings.TrimSpace(got + " " + r.Name)
		}
		if want == "~" { // faute de frappe : des noms proches, signalés comme tels
			if len(out) != 3 || !out[0].Near || out[0].Size != 1 {
				t.Errorf("%s : %+v", q, out)
			}
		} else if got != want {
			t.Errorf("%s : %q, attendu %q", q, got, want)
		}
	}
}

package api

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"flowcloud/internal/db"
	"flowcloud/internal/index"
)

// Un compte créé avant les photothèques doit en recevoir une, dossier compris.
func TestExistingAccountGetsLibrary(t *testing.T) {
	var server *Server
	newClient, data := setupTest(t, func(s *Server) { server = s })
	alice := newClient()
	alice.want(204, "POST", "/api/setup", map[string]any{"email": "alice@test.fr", "password": "test-password-123"})
	ctx := context.Background()
	if _, err := server.DB.Exec(ctx, `DELETE FROM spaces WHERE kind = 'photos'`); err != nil {
		t.Fatal(err)
	}
	// L'ancien compte n'avait pas de dossier photos : on en simule l'absence en le déplaçant.
	library := filepath.Join(data, "photos", "alice")
	if err := os.Rename(library, library+".avant"); err != nil {
		t.Fatal(err)
	}
	pool, err := db.Open(ctx, os.Getenv("FLOWCLOUD_TEST_DB")) // redémarrage
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	x := index.New(pool, server.Store, "")
	if err := x.EnsureDirs(ctx); err != nil {
		t.Fatal(err)
	}
	if err := x.Scan(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(library); err != nil {
		t.Error("dossier de la photothèque absent")
	}
}

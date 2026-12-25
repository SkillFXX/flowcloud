// Quotas : une personne occupe son dossier, sa corbeille et ses versions précédentes. Ce que d'autres y déposent compte aussi.
package api

import (
	"context"
	"errors"
	"net/http"

	"github.com/jackc/pgx/v5"

	"flowcloud/internal/storage"
)

var errQuota = fail(http.StatusInsufficientStorage, "quota de stockage dépassé")

// usage mesure sur le disque, qui fait foi.
func (s *Server) usage(ctx context.Context, userID int64) (int64, error) {
	rows, err := s.DB.Query(ctx, `SELECT dir FROM spaces WHERE owner_id = $1 AND kind = 'files'`, userID)
	if err != nil {
		return 0, err
	}
	var total int64
	var dir string
	if _, err := pgx.ForEachRow(rows, []any{&dir}, func() error {
		total += storage.Size(s.Store.SpaceRoot(dir))
		return nil
	}); err != nil {
		return 0, err
	}
	rows, err = s.DB.Query(ctx, `SELECT t.id FROM trash t JOIN spaces sp ON sp.id = t.space_id WHERE sp.owner_id = $1`, userID)
	if err != nil {
		return 0, err
	}
	var id int64
	_, err = pgx.ForEachRow(rows, []any{&id}, func() error {
		total += s.Store.TrashSize(id)
		return nil
	})
	if err != nil {
		return 0, err
	}
	var versions int64
	err = s.DB.QueryRow(ctx, `SELECT coalesce(sum(v.size), 0)::bigint FROM versions v JOIN spaces sp ON sp.id = v.space_id
		WHERE sp.owner_id = $1`, userID).Scan(&versions)
	return total + versions, err
}

// checkQuota refuse d'ajouter size octets si le propriétaire de l'espace dépasserait son quota. Les plus
// anciennes versions cèdent d'abord leur place.
func (s *Server) checkQuota(ctx context.Context, spaceID, size int64) error {
	var owner, quota int64
	err := s.DB.QueryRow(ctx, `SELECT u.id, u.quota FROM spaces s JOIN users u ON u.id = s.owner_id WHERE s.id = $1`,
		spaceID).Scan(&owner, &quota)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && quota == 0) {
		return nil
	}
	if err != nil {
		return err
	}
	used, err := s.usage(ctx, owner)
	if err != nil {
		return err
	}
	if need := size - (quota - used); need > 0 {
		if ok, err := s.freeVersions(ctx, owner, need); err != nil || ok {
			return err
		}
		return errQuota
	}
	return nil
}

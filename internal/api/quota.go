// Quotas : une personne occupe son dossier, « Mes photos », les galeries qu'elle a créées et leurs
// corbeilles. Ce que d'autres déposent chez elle compte aussi.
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
	rows, err := s.DB.Query(ctx, `SELECT kind, dir FROM spaces WHERE owner_id = $1`, userID)
	if err != nil {
		return 0, err
	}
	var total int64
	var kind, dir string
	if _, err := pgx.ForEachRow(rows, []any{&kind, &dir}, func() error {
		total += storage.Size(s.Store.SpaceRoot(kind, dir))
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
	return total, err
}

// checkQuota refuse d'ajouter size octets si le propriétaire de l'espace dépasserait son quota.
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
	if size > quota-used {
		return errQuota
	}
	return nil
}

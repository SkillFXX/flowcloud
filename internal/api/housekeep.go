// Ménage : corbeille et versions trop anciennes, selon les durées réglées par l'administrateur.
package api

import (
	"context"
	"errors"
	"log"
	"time"

	"github.com/jackc/pgx/v5"
)

// Housekeep fait le ménage toutes les heures jusqu'à l'annulation du contexte.
func (s *Server) Housekeep(ctx context.Context) {
	for {
		if err := s.cleanOnce(ctx); err != nil && ctx.Err() == nil {
			log.Print("housekeeping: ", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(time.Hour):
		}
	}
}

// expiredTrash : date de suppression définitive d'un élément. trash_since évite qu'un changement de durée
// (ou la mise à jour qui a apporté ce réglage) ne vide d'un coup une vieille corbeille.
const expiredTrash = `CASE WHEN st.trash_days > 0 THEN greatest(t.deleted_at, st.trash_since) + st.trash_days * interval '1 day' END`

func (s *Server) cleanOnce(ctx context.Context) error {
	rows, err := s.DB.Query(ctx, `SELECT t.id FROM trash t, settings st WHERE `+expiredTrash+` < now()`)
	if err != nil {
		return err
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[int64])
	if err != nil {
		return err
	}
	var errs []error
	for _, id := range ids {
		errs = append(errs, s.dropTrash(ctx, id))
	}
	errs = append(errs, s.deleteVersions(ctx, `kept_at < now() - (SELECT version_days FROM settings) * interval '1 day'`))
	if _, err := s.DB.Exec(ctx, `DELETE FROM marks WHERE NOT starred AND opened_at < now() - interval '90 days'`); err != nil {
		errs = append(errs, err)
	}
	// Fichiers de versions sans ligne : espace supprimé, arrêt au mauvais moment.
	for _, id := range s.Store.Versions() {
		var known bool
		if err := s.DB.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM versions WHERE id = $1)`, id).Scan(&known); err != nil {
			return err
		}
		if !known {
			errs = append(errs, s.Store.RemoveVersion(id))
		}
	}
	return errors.Join(errs...)
}

// dropTrash supprime définitivement un élément de la corbeille et ses versions. Le verrou évite de
// détruire ce que quelqu'un est en train de restaurer.
func (s *Server) dropTrash(ctx context.Context, id int64) error {
	s.tree.Lock()
	defer s.tree.Unlock()
	var exists bool
	if err := s.DB.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM trash WHERE id = $1)`, id).Scan(&exists); err != nil || !exists {
		return err
	}
	if err := s.Store.Purge(id); err != nil {
		return err
	}
	if err := s.deleteVersions(ctx, `trash_id = $1`, id); err != nil {
		return err
	}
	_, err := s.DB.Exec(ctx, `DELETE FROM trash WHERE id = $1`, id)
	return err
}

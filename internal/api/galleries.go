// Galeries : des photothèques créées par une personne, qu'elle partage. « Mes photos » ne se
// partage pas.
package api

import (
	"context"
	"errors"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"flowcloud/internal/storage"
)

func galleryName(name string) (string, error) {
	name = strings.TrimSpace(name)
	// Le nom sert aussi de nom de dossier à la création.
	if !storage.ValidName(name) || strings.HasPrefix(name, ".") || len(name) > 100 {
		return "", errBadInput
	}
	return name, nil
}

// syncGallery recalcule qui accède à la galerie : son auteur, les personnes avec qui elle est
// partagée et les membres des groupes avec qui elle l'est.
func syncGallery(ctx context.Context, tx pgx.Tx, id int64) error {
	if _, err := tx.Exec(ctx, `DELETE FROM members WHERE space_id = $1`, id); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `INSERT INTO members SELECT id, owner_id, 'manager' FROM spaces WHERE id = $1`, id); err != nil {
		return err
	}
	// Si quelqu'un y a droit de plusieurs façons, le droit le plus large l'emporte.
	_, err := tx.Exec(ctx, `INSERT INTO members
		SELECT $1, t.user_id, CASE WHEN bool_or(t.can_write) THEN 'editor' ELSE 'viewer' END
		FROM (SELECT user_id, can_write FROM gallery_shares WHERE space_id = $1 AND user_id IS NOT NULL
			UNION ALL
			SELECT m.user_id, g.can_write FROM gallery_shares g JOIN group_members m ON m.group_id = g.group_id
			WHERE g.space_id = $1) t
		GROUP BY t.user_id ON CONFLICT DO NOTHING`, id)
	return err
}

// ownGallery verrouille la galerie de la requête, réservée à son auteur.
func ownGallery(r *http.Request, tx pgx.Tx, u user) (id int64, dir string, err error) {
	if id, err = pathID(r, "id"); err != nil {
		return
	}
	err = tx.QueryRow(r.Context(), `SELECT dir FROM spaces WHERE id = $1 AND gallery AND owner_id = $2 FOR UPDATE`,
		id, u.ID).Scan(&dir)
	return
}

func (s *Server) createGallery(w http.ResponseWriter, r *http.Request, u user) error {
	if !s.photosOn(r.Context()) {
		return storage.ErrNotFound
	}
	var in struct{ Name string }
	if err := readJSON(w, r, &in); err != nil {
		return err
	}
	name, err := galleryName(in.Name)
	if err != nil {
		return err
	}
	var id int64
	for n := 1; ; n++ {
		dir := "Galerie - " + name
		if n > 1 {
			dir += " (" + strconv.Itoa(n) + ")"
		}
		err = s.tx(r.Context(), func(tx pgx.Tx) error {
			if err := tx.QueryRow(r.Context(), `INSERT INTO spaces (kind, name, dir, owner_id, gallery)
				VALUES ('photos', $1, $2, $3, true) RETURNING id`, name, dir, u.ID).Scan(&id); err != nil {
				return err
			}
			if err := syncGallery(r.Context(), tx, id); err != nil {
				return err
			}
			return os.MkdirAll(s.Store.SpaceRoot("photos", dir), 0o750)
		})
		var pg *pgconn.PgError
		if errors.As(err, &pg) && pg.Code == "23505" && n < 100 {
			continue // dossier déjà pris par une autre galerie du même nom
		}
		if err != nil {
			return err
		}
		return writeJSON(w, http.StatusCreated, map[string]int64{"id": id})
	}
}

func (s *Server) renameGallery(w http.ResponseWriter, r *http.Request, u user) error {
	var in struct{ Name string }
	if err := readJSON(w, r, &in); err != nil {
		return err
	}
	name, err := galleryName(in.Name)
	if err != nil {
		return err
	}
	err = s.tx(r.Context(), func(tx pgx.Tx) error {
		id, _, err := ownGallery(r, tx, u)
		if err != nil {
			return err
		}
		_, err = tx.Exec(r.Context(), `UPDATE spaces SET name = $2 WHERE id = $1`, id, name)
		return err
	})
	if err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

// deleteGallery ne supprime qu'une galerie vide : aucune photo ne doit devenir inaccessible.
func (s *Server) deleteGallery(w http.ResponseWriter, r *http.Request, u user) error {
	s.tree.Lock()
	defer s.tree.Unlock()
	err := s.tx(r.Context(), func(tx pgx.Tx) error {
		id, dir, err := ownGallery(r, tx, u)
		if err != nil {
			return err
		}
		var used bool
		if err := tx.QueryRow(r.Context(), `SELECT EXISTS (SELECT 1 FROM trash WHERE space_id = $1)`, id).Scan(&used); err != nil {
			return err
		}
		err = filepath.WalkDir(s.Store.SpaceRoot("photos", dir), func(_ string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.Type().IsRegular() && storage.ValidName(d.Name()) {
				used = true
				return fs.SkipAll
			}
			return nil
		})
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
		if used {
			return fail(http.StatusConflict, "la galerie (ou sa corbeille) contient encore des photos : videz-la d'abord")
		}
		_, err = tx.Exec(r.Context(), `DELETE FROM spaces WHERE id = $1`, id)
		return err
	})
	if err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

type galleryShare struct {
	Target   string `json:"target"`
	Group    bool   `json:"group"`
	CanWrite bool   `json:"canWrite"`
}

func (s *Server) galleryShares(w http.ResponseWriter, r *http.Request, u user) error {
	id, err := pathID(r, "id")
	if err != nil {
		return err
	}
	var own bool
	if err := s.DB.QueryRow(r.Context(), `SELECT EXISTS (SELECT 1 FROM spaces WHERE id = $1 AND gallery AND owner_id = $2)`,
		id, u.ID).Scan(&own); err != nil {
		return err
	}
	if !own {
		return storage.ErrNotFound
	}
	rows, err := s.DB.Query(r.Context(), `SELECT coalesce(u.username, g.name), s.group_id IS NOT NULL, s.can_write
		FROM gallery_shares s LEFT JOIN users u ON u.id = s.user_id LEFT JOIN groups g ON g.id = s.group_id
		WHERE s.space_id = $1 ORDER BY 2, 1`, id)
	if err != nil {
		return err
	}
	out, err := pgx.CollectRows(rows, pgx.RowToStructByPos[galleryShare])
	if err != nil {
		return err
	}
	return writeJSON(w, http.StatusOK, out)
}

// setGalleryShare ajoute, modifie ou retire l'accès d'une personne ou d'un groupe.
func (s *Server) setGalleryShare(w http.ResponseWriter, r *http.Request, u user) error {
	var in struct {
		Username, Group  string
		CanWrite, Remove bool
	}
	if err := readJSON(w, r, &in); err != nil {
		return err
	}
	err := s.tx(r.Context(), func(tx pgx.Tx) error {
		ctx := r.Context()
		id, _, err := ownGallery(r, tx, u)
		if err != nil {
			return err
		}
		column, query, name := "user_id", `SELECT id FROM users WHERE username = $1`, in.Username
		if in.Group != "" {
			column, query, name = "group_id", `SELECT id FROM groups WHERE name = $1`, in.Group
		}
		var target int64
		if err := tx.QueryRow(ctx, query, name).Scan(&target); err != nil {
			return err
		}
		if column == "user_id" && target == u.ID {
			return errBadInput
		}
		if _, err := tx.Exec(ctx, `DELETE FROM gallery_shares WHERE space_id = $1 AND `+column+` = $2`, id, target); err != nil {
			return err
		}
		if !in.Remove {
			if _, err := tx.Exec(ctx, `INSERT INTO gallery_shares (space_id, `+column+`, can_write) VALUES ($1, $2, $3)`,
				id, target, in.CanWrite); err != nil {
				return err
			}
		}
		return syncGallery(ctx, tx, id)
	})
	if err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

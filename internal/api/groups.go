// Groupes et gestion des comptes.
package api

import (
	"net/http"
	"strings"

	"github.com/jackc/pgx/v5"

	"flowcloud/internal/auth"
	"flowcloud/internal/storage"
)

type group struct {
	ID      int64    `json:"id"`
	Name    string   `json:"name"`
	Members []string `json:"members"`
}

// member : une personne et ses droits sur un dossier.
type member struct {
	Username string `json:"username"`
	Role     string `json:"role"`
}

func (s *Server) listGroups(w http.ResponseWriter, r *http.Request, _ user) error {
	rows, err := s.DB.Query(r.Context(), `SELECT g.id, g.name, coalesce(array_agg(u.username ORDER BY u.username)
		FILTER (WHERE u.id IS NOT NULL), '{}')
		FROM groups g LEFT JOIN group_members m ON m.group_id = g.id LEFT JOIN users u ON u.id = m.user_id
		GROUP BY g.id ORDER BY lower(g.name)`)
	if err != nil {
		return err
	}
	out, err := pgx.CollectRows(rows, pgx.RowToStructByPos[group])
	if err != nil {
		return err
	}
	return writeJSON(w, http.StatusOK, out)
}

// groupNames : de quoi proposer les groupes dans la fenêtre de partage.
func (s *Server) groupNames(w http.ResponseWriter, r *http.Request, _ user) error {
	rows, err := s.DB.Query(r.Context(), `SELECT name FROM groups ORDER BY lower(name)`)
	if err != nil {
		return err
	}
	names, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return err
	}
	return writeJSON(w, http.StatusOK, names)
}

func (s *Server) createGroup(w http.ResponseWriter, r *http.Request, _ user) error {
	var in struct{ Name string }
	if err := readJSON(w, r, &in); err != nil {
		return err
	}
	in.Name = strings.TrimSpace(in.Name)
	if in.Name == "" || len(in.Name) > 100 {
		return errBadInput
	}
	var id int64
	if err := s.DB.QueryRow(r.Context(), `INSERT INTO groups (name) VALUES ($1) RETURNING id`, in.Name).Scan(&id); err != nil {
		return err
	}
	return writeJSON(w, http.StatusCreated, map[string]int64{"id": id})
}

func (s *Server) renameGroup(w http.ResponseWriter, r *http.Request, _ user) error {
	var in struct{ Name string }
	if err := readJSON(w, r, &in); err != nil {
		return err
	}
	in.Name = strings.TrimSpace(in.Name)
	id, err := pathID(r, "id")
	if err != nil || in.Name == "" || len(in.Name) > 100 {
		return errBadInput
	}
	tag, err := s.DB.Exec(r.Context(), `UPDATE groups SET name = $2 WHERE id = $1`, id, in.Name)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return storage.ErrNotFound
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

// lockGroup verrouille le groupe le temps de la transaction.
func lockGroup(r *http.Request, tx pgx.Tx) (id int64, err error) {
	if id, err = pathID(r, "id"); err != nil {
		return
	}
	err = tx.QueryRow(r.Context(), `SELECT id FROM groups WHERE id = $1 FOR UPDATE`, id).Scan(&id)
	return
}

// groupGalleries : les galeries dont l'accès dépend de ce groupe.
func groupGalleries(r *http.Request, tx pgx.Tx, id int64) ([]int64, error) {
	rows, err := tx.Query(r.Context(), `SELECT space_id FROM gallery_shares WHERE group_id = $1`, id)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[int64])
}

// setGroupMember ajoute ou retire une personne.
func (s *Server) setGroupMember(w http.ResponseWriter, r *http.Request, _ user) error {
	var in struct {
		Username string
		Remove   bool
	}
	if err := readJSON(w, r, &in); err != nil {
		return err
	}
	err := s.tx(r.Context(), func(tx pgx.Tx) error {
		ctx := r.Context()
		id, err := lockGroup(r, tx)
		if err != nil {
			return err
		}
		var userID int64
		if err := tx.QueryRow(ctx, `SELECT id FROM users WHERE username = $1`, in.Username).Scan(&userID); err != nil {
			return err
		}
		query := `INSERT INTO group_members VALUES ($1, $2) ON CONFLICT DO NOTHING`
		if in.Remove {
			query = `DELETE FROM group_members WHERE group_id = $1 AND user_id = $2`
		}
		if _, err := tx.Exec(ctx, query, id, userID); err != nil {
			return err
		}
		galleries, err := groupGalleries(r, tx, id)
		if err != nil {
			return err
		}
		for _, g := range galleries {
			if err := syncGallery(ctx, tx, g); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func (s *Server) deleteGroup(w http.ResponseWriter, r *http.Request, _ user) error {
	err := s.tx(r.Context(), func(tx pgx.Tx) error {
		id, err := lockGroup(r, tx)
		if err != nil {
			return err
		}
		galleries, err := groupGalleries(r, tx, id)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(r.Context(), `DELETE FROM groups WHERE id = $1`, id); err != nil {
			return err
		}
		for _, g := range galleries {
			if err := syncGallery(r.Context(), tx, g); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func checkPassword(p string) error {
	if len(p) < 10 || len(p) > 200 {
		return fail(http.StatusBadRequest, "mot de passe : 10 caractères minimum")
	}
	return nil
}

// updateUser : réservé à l'administrateur. Les champs absents restent tels quels.
func (s *Server) updateUser(w http.ResponseWriter, r *http.Request, u user) error {
	id, err := pathID(r, "id")
	if err != nil {
		return err
	}
	var in struct {
		Password *string
		Admin    *bool
		Disabled *bool
	}
	if err := readJSON(w, r, &in); err != nil {
		return err
	}
	// On ne peut pas se retirer soi-même : il reste ainsi toujours un administrateur.
	if id == u.ID && (in.Admin != nil || in.Disabled != nil || in.Password != nil) {
		return fail(http.StatusBadRequest, "pour votre propre compte, passez par Paramètres")
	}
	var hash *string
	if in.Password != nil {
		if err := checkPassword(*in.Password); err != nil {
			return err
		}
		h := auth.HashPassword(*in.Password)
		hash = &h
	}
	err = s.tx(r.Context(), func(tx pgx.Tx) error {
		tag, err := tx.Exec(r.Context(), `UPDATE users SET password_hash = coalesce($2, password_hash),
			is_admin = coalesce($3, is_admin), disabled = coalesce($4, disabled) WHERE id = $1`, id, hash, in.Admin, in.Disabled)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return storage.ErrNotFound
		}
		// Un nouveau mot de passe ou un compte désactivé ferment les sessions ouvertes.
		if hash != nil || (in.Disabled != nil && *in.Disabled) {
			_, err = tx.Exec(r.Context(), `DELETE FROM sessions WHERE user_id = $1`, id)
		}
		return err
	})
	if err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

// changePassword : chacun change le sien en redonnant l'actuel.
func (s *Server) changePassword(w http.ResponseWriter, r *http.Request, u user) error {
	var in struct{ Current, Password string }
	if err := readJSON(w, r, &in); err != nil {
		return err
	}
	key := clientIP(r) + "|" + u.Username
	if s.logins.recent(key) >= 10 {
		return fail(http.StatusTooManyRequests, "trop de tentatives, réessayez dans 15 minutes")
	}
	var hash string
	if err := s.DB.QueryRow(r.Context(), `SELECT password_hash FROM users WHERE id = $1`, u.ID).Scan(&hash); err != nil {
		return err
	}
	if !auth.CheckPassword(hash, in.Current) {
		s.logins.add(key)
		return fail(http.StatusBadRequest, "mot de passe actuel incorrect")
	}
	if err := checkPassword(in.Password); err != nil {
		return err
	}
	c, err := r.Cookie(cookieName)
	if err != nil {
		return err
	}
	if _, err := s.DB.Exec(r.Context(), `UPDATE users SET password_hash = $2 WHERE id = $1`, u.ID, auth.HashPassword(in.Password)); err != nil {
		return err
	}
	// Les autres appareils sont déconnectés.
	if _, err := s.DB.Exec(r.Context(), `DELETE FROM sessions WHERE user_id = $1 AND token_hash <> $2`,
		u.ID, auth.HashToken(c.Value)); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

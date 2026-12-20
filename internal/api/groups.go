// Groupes et gestion des comptes.
package api

import (
	"net/http"
	"os"
	"strings"

	"github.com/jackc/pgx/v5"

	"flowcloud/internal/auth"
	"flowcloud/internal/storage"
)

type group struct {
	ID      int64    `json:"id"`
	Name    string   `json:"name"`
	Files   int64    `json:"files"`  // dossier partagé, 0 s'il n'y en a pas
	Photos  int64    `json:"photos"` // photothèque, 0 s'il n'y en a pas
	Members []member `json:"members"`
}

type member struct {
	Username string `json:"username"`
	Role     string `json:"role"`
}

func (s *Server) listGroups(w http.ResponseWriter, r *http.Request, _ user) error {
	ctx := r.Context()
	rows, err := s.DB.Query(ctx, `SELECT g.id, g.name,
		coalesce((SELECT id FROM spaces WHERE group_id = g.id AND kind = 'files'), 0),
		coalesce((SELECT id FROM spaces WHERE group_id = g.id AND kind = 'photos'), 0)
		FROM groups g ORDER BY lower(g.name)`)
	if err != nil {
		return err
	}
	out := []group{}
	var g group
	if _, err := pgx.ForEachRow(rows, []any{&g.ID, &g.Name, &g.Files, &g.Photos}, func() error {
		out = append(out, g)
		return nil
	}); err != nil {
		return err
	}
	for i := range out {
		rows, err := s.DB.Query(ctx, `SELECT u.username, m.role FROM group_members m
			JOIN users u ON u.id = m.user_id WHERE m.group_id = $1 ORDER BY u.username`, out[i].ID)
		if err != nil {
			return err
		}
		if out[i].Members, err = pgx.CollectRows(rows, pgx.RowToStructByPos[member]); err != nil {
			return err
		}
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
	// Le nom sert aussi de nom de dossier.
	if !storage.ValidName(in.Name) || strings.HasPrefix(in.Name, ".") {
		return errBadInput
	}
	var id int64
	if err := s.DB.QueryRow(r.Context(), `INSERT INTO groups (name) VALUES ($1) RETURNING id`, in.Name).Scan(&id); err != nil {
		return err
	}
	return writeJSON(w, http.StatusCreated, map[string]int64{"id": id})
}

// lockGroup charge le groupe et bloque les autres changements le temps de la transaction.
func lockGroup(r *http.Request, tx pgx.Tx) (id int64, name string, err error) {
	if id, err = pathID(r, "id"); err != nil {
		return
	}
	err = tx.QueryRow(r.Context(), `SELECT name FROM groups WHERE id = $1 FOR UPDATE`, id).Scan(&name)
	return
}

// syncGroup recopie les membres du groupe sur ses dossiers.
func syncGroup(r *http.Request, tx pgx.Tx, id int64) error {
	if _, err := tx.Exec(r.Context(), `DELETE FROM members WHERE space_id IN (SELECT id FROM spaces WHERE group_id = $1)`, id); err != nil {
		return err
	}
	_, err := tx.Exec(r.Context(), `INSERT INTO members SELECT s.id, g.user_id, g.role FROM spaces s
		JOIN group_members g ON g.group_id = s.group_id WHERE s.group_id = $1`, id)
	return err
}

// setGroupMember ajoute, modifie ou (rôle vide) retire un membre.
func (s *Server) setGroupMember(w http.ResponseWriter, r *http.Request, _ user) error {
	var in member
	if err := readJSON(w, r, &in); err != nil {
		return err
	}
	err := s.tx(r.Context(), func(tx pgx.Tx) error {
		ctx := r.Context()
		id, _, err := lockGroup(r, tx)
		if err != nil {
			return err
		}
		var userID int64
		if err := tx.QueryRow(ctx, `SELECT id FROM users WHERE username = $1`, in.Username).Scan(&userID); err != nil {
			return err
		}
		switch in.Role {
		case "":
			_, err = tx.Exec(ctx, `DELETE FROM group_members WHERE group_id = $1 AND user_id = $2`, id, userID)
		case "viewer", "editor", "manager":
			_, err = tx.Exec(ctx, `INSERT INTO group_members VALUES ($1, $2, $3)
				ON CONFLICT (group_id, user_id) DO UPDATE SET role = $3`, id, userID, in.Role)
		default:
			return errBadInput
		}
		if err != nil {
			return err
		}
		return syncGroup(r, tx, id)
	})
	if err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

// emptyFolder refuse de retirer un dossier de groupe qui contient quelque chose : rien ne doit
// devenir inaccessible sans qu'on s'en aperçoive.
func (s *Server) emptyFolder(r *http.Request, tx pgx.Tx, spaceID int64, kind, dir string) error {
	entries, err := storage.List(s.Store.SpaceRoot(kind, dir))
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	var trashed bool
	if err := tx.QueryRow(r.Context(), `SELECT EXISTS (SELECT 1 FROM trash WHERE space_id = $1)`, spaceID).Scan(&trashed); err != nil {
		return err
	}
	if len(entries) > 0 || trashed {
		return fail(http.StatusConflict, "ce dossier contient encore des fichiers (ou sa corbeille) : videz-le d'abord")
	}
	return nil
}

// setGroupFolder crée ou retire le dossier partagé ou la photothèque d'un groupe.
func (s *Server) setGroupFolder(w http.ResponseWriter, r *http.Request, _ user) error {
	var in struct {
		Kind    string
		Enabled bool
	}
	if err := readJSON(w, r, &in); err != nil {
		return err
	}
	if in.Kind != "files" && in.Kind != "photos" {
		return errBadInput
	}
	s.tree.Lock()
	defer s.tree.Unlock()
	err := s.tx(r.Context(), func(tx pgx.Tx) error {
		ctx := r.Context()
		id, name, err := lockGroup(r, tx)
		if err != nil {
			return err
		}
		var spaceID int64
		var dir string
		err = tx.QueryRow(ctx, `SELECT id, dir FROM spaces WHERE group_id = $1 AND kind = $2`, id, in.Kind).Scan(&spaceID, &dir)
		exists := err == nil
		if err != nil && err != pgx.ErrNoRows {
			return err
		}
		switch {
		case in.Enabled && !exists:
			dir = "Équipe - " + name
			if _, err := tx.Exec(ctx, `INSERT INTO spaces (kind, name, dir, group_id) VALUES ($1, $2, $3, $4)`,
				in.Kind, name, dir, id); err != nil {
				return err
			}
			if err := os.MkdirAll(s.Store.SpaceRoot(in.Kind, dir), 0o750); err != nil {
				return err
			}
		case !in.Enabled && exists:
			if err := s.emptyFolder(r, tx, spaceID, in.Kind, dir); err != nil {
				return err
			}
			if _, err := tx.Exec(ctx, `DELETE FROM spaces WHERE id = $1`, spaceID); err != nil {
				return err
			}
		}
		return syncGroup(r, tx, id)
	})
	if err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func (s *Server) deleteGroup(w http.ResponseWriter, r *http.Request, _ user) error {
	s.tree.Lock()
	defer s.tree.Unlock()
	err := s.tx(r.Context(), func(tx pgx.Tx) error {
		id, _, err := lockGroup(r, tx)
		if err != nil {
			return err
		}
		rows, err := tx.Query(r.Context(), `SELECT id, kind, dir FROM spaces WHERE group_id = $1`, id)
		if err != nil {
			return err
		}
		type folder struct {
			ID        int64
			Kind, Dir string
		}
		folders, err := pgx.CollectRows(rows, pgx.RowToStructByPos[folder])
		if err != nil {
			return err
		}
		for _, f := range folders {
			if err := s.emptyFolder(r, tx, f.ID, f.Kind, f.Dir); err != nil {
				return err
			}
		}
		_, err = tx.Exec(r.Context(), `DELETE FROM groups WHERE id = $1`, id)
		return err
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
		return fail(http.StatusBadRequest, "pour votre propre compte, utilisez « Changer mon mot de passe »")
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

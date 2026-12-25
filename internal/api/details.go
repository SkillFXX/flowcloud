// Détails d'un élément : propriétés, accès et historique.
package api

import (
	"context"
	"io/fs"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"github.com/jackc/pgx/v5"

	"flowcloud/internal/storage"
)

// record ajoute une ligne à l'historique. Un échec ne doit pas faire échouer l'opération,
// déjà faite sur le disque.
func (s *Server) record(ctx context.Context, space int64, path string, userID int64, action, detail string) {
	if _, err := s.DB.Exec(ctx, `INSERT INTO activity (space_id, path, user_id, action, detail)
		VALUES ($1, $2, nullif($3, 0), $4, $5)`, space, path, userID, action, detail); err != nil {
		log.Print("historique : ", err)
	}
	if userID != 0 && (action == "uploaded" || action == "edited" || action == "created") {
		s.markOpened(ctx, userID, space, path)
		kind := "added"
		if action == "edited" {
			kind = "changed"
		}
		s.notifyChange(ctx, space, path, userID, kind)
	}
}

type event struct {
	User   string    `json:"user"`
	Action string    `json:"action"`
	Detail string    `json:"detail"`
	Path   string    `json:"path"`
	At     time.Time `json:"at"`
}

func (s *Server) details(w http.ResponseWriter, r *http.Request, u user) error {
	ctx := r.Context()
	l, err := s.resolve(r, u, r.URL.Query().Get("path"), false)
	if err != nil {
		return err
	}
	info, err := os.Lstat(l.Full)
	if err != nil {
		return storage.ErrNotFound
	}
	out := struct {
		Dir      bool      `json:"dir"`
		Size     int64     `json:"size"`
		Files    int       `json:"files"`
		Folders  int       `json:"folders"`
		Modified time.Time `json:"modified"`
		Role     string    `json:"role"`
		// Rien de ce qui suit pour le destinataire d'un partage : cela ne le regarde pas.
		Access   []member `json:"access"`
		Activity []event  `json:"activity"`
	}{Dir: info.IsDir(), Size: info.Size(), Modified: info.ModTime(), Role: l.Role, Access: []member{}, Activity: []event{}}
	if out.Dir {
		out.Size = 0
		filepath.WalkDir(l.Full, func(full string, d fs.DirEntry, err error) error {
			if err != nil || full == l.Full {
				return nil
			}
			if d.IsDir() {
				out.Folders++
			} else if fi, err := d.Info(); err == nil && fi.Mode().IsRegular() {
				out.Files++
				out.Size += fi.Size()
			}
			return ctx.Err()
		})
	}
	if !l.Via {
		rows, err := s.DB.Query(ctx, `SELECT u.username, m.role FROM members m JOIN users u ON u.id = m.user_id
			WHERE m.space_id = $1 ORDER BY u.username`, l.Space)
		if err != nil {
			return err
		}
		if out.Access, err = pgx.CollectRows(rows, pgx.RowToStructByPos[member]); err != nil {
			return err
		}
		rows, err = s.DB.Query(ctx, `SELECT coalesce(u.username, ''), a.action, a.detail, a.path, a.at FROM activity a
			LEFT JOIN users u ON u.id = a.user_id WHERE a.space_id = $1 AND a.trash_id IS NULL
			AND (a.path = $2 OR ($3 AND starts_with(a.path, $2 || '/'))) ORDER BY a.at DESC, a.id DESC LIMIT 100`,
			l.Space, l.Path, out.Dir)
		if err != nil {
			return err
		}
		if out.Activity, err = pgx.CollectRows(rows, pgx.RowToStructByPos[event]); err != nil {
			return err
		}
	}
	return writeJSON(w, http.StatusOK, out)
}

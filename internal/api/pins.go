// Dossiers épinglés dans la barre latérale.
package api

import (
	"net/http"
	"os"
	"path"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"
)

type pin struct {
	ID    int64  `json:"id"`
	Space string `json:"space"` // espace, ou partage reçu (« p7 »)
	Path  string `json:"path"`
	Name  string `json:"name"`
}

// listPins ne renvoie que les dossiers encore accessibles : un dossier à la corbeille ou un
// partage retiré disparaît de la barre, et revient s'il est rétabli.
func (s *Server) listPins(w http.ResponseWriter, r *http.Request, u user) error {
	rows, err := s.DB.Query(r.Context(), `SELECT p.id, p.space_id, p.path, coalesce(p.share_id, 0), coalesce(sh.path, '')
		FROM pins p LEFT JOIN shares sh ON sh.id = p.share_id WHERE p.user_id = $1 ORDER BY p.id`, u.ID)
	if err != nil {
		return err
	}
	type row struct {
		ID, Space  int64
		Path       string
		Share      int64
		SharedRoot string
	}
	pins, err := pgx.CollectRows(rows, pgx.RowToStructByPos[row])
	if err != nil {
		return err
	}
	out := []pin{}
	for _, p := range pins {
		view := pin{ID: p.ID, Space: strconv.FormatInt(p.Space, 10), Path: p.Path, Name: path.Base(p.Path)}
		if p.Share != 0 {
			view.Space = "p" + strconv.FormatInt(p.Share, 10)
			sub, inside := strings.CutPrefix(p.Path+"/", p.SharedRoot+"/")
			if !inside {
				continue // sorti du dossier partagé
			}
			view.Path = strings.TrimSuffix(sub, "/")
		}
		r.SetPathValue("space", view.Space)
		l, err := s.resolve(r, u, view.Path, false)
		if err != nil {
			continue
		}
		if info, err := os.Lstat(l.Full); err == nil && info.IsDir() {
			out = append(out, view)
		}
	}
	return writeJSON(w, http.StatusOK, out)
}

func (s *Server) createPin(w http.ResponseWriter, r *http.Request, u user) error {
	var in struct{ Space, Path string }
	if err := readJSON(w, r, &in); err != nil {
		return err
	}
	r.SetPathValue("space", in.Space)
	l, err := s.resolve(r, u, in.Path, false)
	if err != nil {
		return err
	}
	if info, err := os.Lstat(l.Full); err != nil || !info.IsDir() || (l.Path == "" && !l.Via) {
		return errBadInput
	}
	var share *int64
	if id, ok := strings.CutPrefix(in.Space, "p"); ok {
		n, err := strconv.ParseInt(id, 10, 64)
		if err != nil {
			return errBadInput
		}
		share = &n
	}
	if _, err := s.DB.Exec(r.Context(), `INSERT INTO pins (user_id, space_id, share_id, path)
		SELECT $1, $2, $3, $4 WHERE NOT EXISTS (SELECT 1 FROM pins WHERE user_id = $1 AND space_id = $2
		AND share_id IS NOT DISTINCT FROM $3 AND path = $4)`, u.ID, l.Space, share, l.Path); err != nil {
		return err
	}
	w.WriteHeader(http.StatusCreated)
	return nil
}

func (s *Server) deletePin(w http.ResponseWriter, r *http.Request, u user) error {
	id, err := pathID(r, "id")
	if err != nil {
		return err
	}
	if _, err := s.DB.Exec(r.Context(), `DELETE FROM pins WHERE id = $1 AND user_id = $2`, id, u.ID); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

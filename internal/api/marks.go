// Fichiers récents et favoris de chaque personne.
package api

import (
	"context"
	"log"
	"net/http"
	"os"
	"path"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"flowcloud/internal/storage"
)

// mark note qu'une personne vient d'ouvrir ou de modifier un élément (starred nil), ou change son favori.
func (s *Server) mark(ctx context.Context, userID, space int64, p string, starred *bool) error {
	tag, err := s.DB.Exec(ctx, `UPDATE marks SET starred = coalesce($4, starred),
		opened_at = CASE WHEN $4::boolean IS NULL THEN now() ELSE opened_at END
		WHERE user_id = $1 AND space_id = $2 AND path = $3 AND trash_id IS NULL`, userID, space, p, starred)
	if err != nil || tag.RowsAffected() > 0 || (starred != nil && !*starred) {
		return err
	}
	_, err = s.DB.Exec(ctx, `INSERT INTO marks (user_id, space_id, path, starred, opened_at)
		VALUES ($1, $2, $3, coalesce($4, false), CASE WHEN $4::boolean IS NULL THEN now() END)`, userID, space, p, starred)
	return err
}

// markOpened : un échec ne doit pas gêner l'opération qui l'a provoqué.
func (s *Server) markOpened(ctx context.Context, userID, space int64, p string) {
	if err := s.mark(ctx, userID, space, p, nil); err != nil {
		log.Print("recent files: ", err)
	}
}

// setMark : sans « starred », l'élément vient d'être ouvert.
func (s *Server) setMark(w http.ResponseWriter, r *http.Request, u user) error {
	var in struct {
		Path    string
		Starred *bool
	}
	if err := readJSON(w, r, &in); err != nil {
		return err
	}
	l, err := s.resolve(r, u, in.Path, false)
	if err != nil {
		return err
	}
	if _, err := os.Lstat(l.Full); err != nil || l.Path == "" {
		return storage.ErrNotFound
	}
	if err := s.mark(r.Context(), u.ID, l.Space, l.Path, in.Starred); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

// markStarred signale les favoris dans une liste.
func (s *Server) markStarred(ctx context.Context, u user, l location, entries []storage.Entry) error {
	rows, err := s.DB.Query(ctx, `SELECT path FROM marks WHERE user_id = $1 AND space_id = $2 AND starred AND trash_id IS NULL`,
		u.ID, l.Space)
	if err != nil {
		return err
	}
	paths, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return err
	}
	starred := map[string]bool{}
	for _, p := range paths {
		starred[p] = true
	}
	for i := range entries {
		entries[i].Starred = starred[path.Join(l.Path, entries[i].Name)]
	}
	return nil
}

// fileItem est un élément montré hors de son dossier.
type fileItem struct {
	Space    string    `json:"space"` // "12" ou "p7" (partage reçu)
	Where    string    `json:"where"`
	Path     string    `json:"path"`
	Name     string    `json:"name"`
	Dir      bool      `json:"dir"`
	Size     int64     `json:"size"`
	Modified time.Time `json:"modified"`
	Starred  bool      `json:"starred"`
	CanWrite bool      `json:"canWrite"`

	at place
}

// place : l'emplacement réel d'un élément, quel que soit l'accès par lequel on le voit.
type place struct {
	Space int64
	Path  string
}

// starItems signale les favoris parmi des éléments de provenances diverses.
func (s *Server) starItems(ctx context.Context, u user, items []*fileItem) error {
	rows, err := s.DB.Query(ctx, `SELECT space_id, path FROM marks WHERE user_id = $1 AND starred AND trash_id IS NULL`, u.ID)
	if err != nil {
		return err
	}
	places, err := pgx.CollectRows(rows, pgx.RowToStructByPos[place])
	if err != nil {
		return err
	}
	starred := map[place]bool{}
	for _, p := range places {
		starred[p] = true
	}
	for _, it := range items {
		it.Starred = starred[it.at]
	}
	return nil
}

func pointers(list []fileItem) []*fileItem {
	out := make([]*fileItem, len(list))
	for i := range list {
		out[i] = &list[i]
	}
	return out
}

func (s *Server) starResults(ctx context.Context, u user, list []result) error {
	items := make([]*fileItem, len(list))
	for i := range list {
		items[i] = &list[i].fileItem
	}
	return s.starItems(ctx, u, items)
}

// within : ce chemin d'un espace est-il dans cette portion, et sous quel chemin y apparaît-il ?
func (sc scope) within(space int64, p string) (string, bool) {
	if sc.space != space {
		return "", false
	}
	if sc.prefix == "" || p == sc.prefix {
		return strings.TrimPrefix(p, sc.prefix), true
	}
	return strings.CutPrefix(p, sc.prefix+"/")
}

// item retrouve un élément par une des portions accessibles ; faux s'il n'existe plus ou n'est plus accessible.
func item(scopes []scope, space int64, p string) (fileItem, bool) {
	for _, sc := range scopes {
		rel, ok := sc.within(space, p)
		if !ok {
			continue
		}
		full, err := storage.Resolve(sc.root, p)
		if err != nil {
			return fileItem{}, false
		}
		info, err := os.Lstat(full)
		if err != nil {
			return fileItem{}, false
		}
		return fileItem{Space: sc.id, Where: sc.name, Path: rel, Name: path.Base(p), Dir: info.IsDir(),
			Size: info.Size(), Modified: info.ModTime(), CanWrite: sc.write, at: place{space, p}}, true
	}
	return fileItem{}, false
}

func (s *Server) recent(w http.ResponseWriter, r *http.Request, u user) error {
	return s.listMarks(w, r, u, `opened_at IS NOT NULL ORDER BY opened_at DESC LIMIT 200`, 50, false)
}

func (s *Server) favorites(w http.ResponseWriter, r *http.Request, u user) error {
	return s.listMarks(w, r, u, `starred ORDER BY lower(regexp_replace(path, '^.*/', '')) LIMIT 1000`, 1000, true)
}

func (s *Server) listMarks(w http.ResponseWriter, r *http.Request, u user, where string, limit int, dirs bool) error {
	scopes, err := s.scopes(r.Context(), u.ID)
	if err != nil {
		return err
	}
	rows, err := s.DB.Query(r.Context(), `SELECT space_id, path, starred FROM marks
		WHERE user_id = $1 AND trash_id IS NULL AND `+where, u.ID)
	if err != nil {
		return err
	}
	type key struct {
		Space   int64
		Path    string
		Starred bool
	}
	found, err := pgx.CollectRows(rows, pgx.RowToStructByPos[key])
	if err != nil {
		return err
	}
	out := []fileItem{}
	seen := map[key]bool{}
	for _, k := range found {
		it, ok := item(scopes, k.Space, k.Path)
		it.Starred, k.Starred = k.Starred, false
		if !ok || seen[k] || (it.Dir && !dirs) {
			continue
		}
		seen[k] = true
		if out = append(out, it); len(out) == limit {
			break
		}
	}
	return writeJSON(w, http.StatusOK, out)
}

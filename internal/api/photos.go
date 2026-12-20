// Chronologie et fichiers des photothèques.
package api

import (
	"net/http"
	"os"
	"path"
	"time"

	"github.com/jackc/pgx/v5"

	"flowcloud/internal/index"
	"flowcloud/internal/storage"
)

func (s *Server) photoSpace(r *http.Request, u user) (space, error) {
	sp, err := s.spaceFor(r, u, false)
	if err == nil && sp.Kind != "photos" {
		err = storage.ErrNotFound
	}
	return sp, err
}

// timeline donne le nombre d'éléments par mois : de quoi dimensionner toute la page et
// sauter à n'importe quelle date sans rien charger d'autre.
func (s *Server) timeline(w http.ResponseWriter, r *http.Request, u user) error {
	sp, err := s.photoSpace(r, u)
	if err != nil {
		return err
	}
	type month struct {
		Month string `json:"month"`
		Count int    `json:"count"`
	}
	rows, err := s.DB.Query(r.Context(), `SELECT to_char(taken, 'YYYY-MM'), count(*) FROM media
		WHERE space_id = $1 AND status <> 'pending' GROUP BY 1 ORDER BY 1 DESC`, sp.ID)
	if err != nil {
		return err
	}
	months, err := pgx.CollectRows(rows, pgx.RowToStructByPos[month])
	if err != nil {
		return err
	}
	var pending int
	if err := s.DB.QueryRow(r.Context(), `SELECT count(*) FROM media WHERE space_id = $1 AND status = 'pending'`,
		sp.ID).Scan(&pending); err != nil {
		return err
	}
	return writeJSON(w, http.StatusOK, map[string]any{"months": months, "pending": pending})
}

type photo struct {
	ID       int64     `json:"id"`
	Path     string    `json:"path"`
	Video    bool      `json:"video"`
	Taken    time.Time `json:"taken"`
	Width    int       `json:"width"`
	Height   int       `json:"height"`
	Lat      *float64  `json:"lat"`
	Lon      *float64  `json:"lon"`
	Duration float32   `json:"duration"`
	Camera   string    `json:"camera"`
	Version  string    `json:"v"` // change avec le contenu : sert à mettre en cache
}

func (s *Server) monthPhotos(w http.ResponseWriter, r *http.Request, u user) error {
	sp, err := s.photoSpace(r, u)
	if err != nil {
		return err
	}
	start, err := time.Parse("2006-01", r.URL.Query().Get("month"))
	if err != nil {
		return errBadInput
	}
	rows, err := s.DB.Query(r.Context(), `SELECT id, path, video, taken, width, height, lat, lon, duration, camera,
		to_hex(mtime) || '-' || to_hex(size) || '-' || status FROM media
		WHERE space_id = $1 AND status <> 'pending' AND taken >= $2 AND taken < $3
		ORDER BY taken DESC, id DESC`, sp.ID, start, start.AddDate(0, 1, 0))
	if err != nil {
		return err
	}
	out, err := pgx.CollectRows(rows, pgx.RowToStructByPos[photo])
	if err != nil {
		return err
	}
	return writeJSON(w, http.StatusOK, out)
}

// mediaFile sert la vignette, l'aperçu, la vidéo ou l'original d'un élément.
func (s *Server) mediaFile(w http.ResponseWriter, r *http.Request, u user) error {
	id, err := pathID(r, "id")
	if err != nil {
		return err
	}
	var spaceID, inode, size, mtime int64
	var p, dir string
	err = s.DB.QueryRow(r.Context(), `SELECT m.space_id, m.path, m.inode, m.size, m.mtime, s.dir FROM media m
		JOIN spaces s ON s.id = m.space_id
		JOIN members mb ON mb.space_id = m.space_id AND mb.user_id = $2 WHERE m.id = $1`, id, u.ID).
		Scan(&spaceID, &p, &inode, &size, &mtime, &dir)
	if err != nil {
		return err
	}
	full, err := storage.Resolve(s.Store.SpaceRoot("photos", dir), p)
	if err != nil {
		return err
	}
	if info, err := os.Lstat(full); err != nil || storage.Inode(info) != inode {
		return storage.ErrNotFound
	}
	cache := func(suffix string) string { return index.CacheFile(s.Store, spaceID, inode, size, mtime, suffix) }
	file := full
	switch r.PathValue("variant") {
	case "thumb":
		file = cache("s.webp")
	case "preview":
		file = cache("l.webp")
	case "video":
		if _, err := os.Stat(cache("mp4")); err == nil {
			file = cache("mp4")
		}
	case "original":
	default:
		return storage.ErrNotFound
	}
	if file == full {
		return serveFile(w, r, full)
	}
	f, err := os.Open(file)
	if err != nil {
		return storage.ErrNotFound
	}
	defer f.Close()
	if path.Ext(file) == ".webp" {
		w.Header().Set("Content-Type", "image/webp")
		w.Header().Set("Cache-Control", "private, max-age=31536000, immutable")
	} else {
		w.Header().Set("Content-Type", "video/mp4")
		w.Header().Set("Cache-Control", "private, no-cache")
	}
	http.ServeContent(w, r, "", time.Time{}, f)
	return nil
}

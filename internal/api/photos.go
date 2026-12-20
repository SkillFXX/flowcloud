// Chronologie et fichiers des photothèques.
package api

import (
	"encoding/hex"
	"log"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"flowcloud/internal/auth"
	"flowcloud/internal/index"
	"flowcloud/internal/media"
	"flowcloud/internal/storage"
)

func (s *Server) photoSpace(r *http.Request, u user) (space, error) {
	sp, err := s.spaceFor(r, u, false)
	if err == nil && sp.Kind != "photos" {
		err = storage.ErrNotFound
	}
	return sp, err
}

// timeline donne le nombre d'éléments par jour : de quoi dimensionner toute la page et
// sauter à n'importe quelle date sans rien charger d'autre.
func (s *Server) timeline(w http.ResponseWriter, r *http.Request, u user) error {
	sp, err := s.photoSpace(r, u)
	if err != nil {
		return err
	}
	alb, err := albumFilter(r)
	if err != nil {
		return err
	}
	type day struct {
		Day   string `json:"day"`
		Count int    `json:"count"`
	}
	rows, err := s.DB.Query(r.Context(), `SELECT to_char(taken, 'YYYY-MM-DD'), count(*) FROM media
		WHERE space_id = $1`+inAlbum+` GROUP BY 1 ORDER BY 1 DESC`, sp.ID, alb)
	if err != nil {
		return err
	}
	days, err := pgx.CollectRows(rows, pgx.RowToStructByPos[day])
	if err != nil {
		return err
	}
	var pending int
	if err := s.DB.QueryRow(r.Context(), `SELECT count(*) FROM media WHERE space_id = $1 AND status = 'pending'`,
		sp.ID).Scan(&pending); err != nil {
		return err
	}
	return writeJSON(w, http.StatusOK, map[string]any{"days": days, "pending": pending})
}

type photo struct {
	ID          int64     `json:"id"`
	Path        string    `json:"path"`
	Video       bool      `json:"video"`
	Taken       time.Time `json:"taken"`
	Width       int       `json:"width"`
	Height      int       `json:"height"`
	Lat         *float64  `json:"lat"`
	Lon         *float64  `json:"lon"`
	Duration    float32   `json:"duration"`
	Camera      string    `json:"camera"`
	Description string    `json:"description"`
	Writable    bool      `json:"writable"`
	Version     string    `json:"v"`       // change avec le contenu : sert à mettre en cache
	Pending     bool      `json:"pending"` // vignette pas encore prête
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
	alb, err := albumFilter(r)
	if err != nil {
		return err
	}
	rows, err := s.DB.Query(r.Context(), `SELECT `+photoColumns+` FROM media
		WHERE space_id = $1 AND taken >= $3 AND taken < $4`+inAlbum+`
		ORDER BY taken DESC, id DESC`, sp.ID, alb, start, start.AddDate(0, 1, 0))
	if err != nil {
		return err
	}
	return writePhotos(w, rows)
}

// memories : les photos prises ce jour-là les années précédentes. La date est celle de l'appareil
// qui regarde, comme les dates de prise de vue sont celles de l'appareil qui a photographié.
func (s *Server) memories(w http.ResponseWriter, r *http.Request, u user) error {
	sp, err := s.photoSpace(r, u)
	if err != nil {
		return err
	}
	today, err := time.Parse("2006-01-02", r.URL.Query().Get("date"))
	if err != nil {
		return errBadInput
	}
	rows, err := s.DB.Query(r.Context(), `SELECT `+photoColumns+` FROM media
		WHERE space_id = $1 AND status <> 'pending' AND to_char(taken, 'MM-DD') = $2
		AND extract(year FROM taken) < $3 ORDER BY taken DESC, id DESC LIMIT 500`,
		sp.ID, today.Format("01-02"), today.Year())
	if err != nil {
		return err
	}
	return writePhotos(w, rows)
}

// editInfo écrit la date, la position ou la description dans le fichier lui-même.
func (s *Server) editInfo(w http.ResponseWriter, r *http.Request, u user) error {
	var in struct {
		Taken       *string  `json:"taken"` // AAAA-MM-JJTHH:MM
		Position    bool     `json:"position"`
		Lat         *float64 `json:"lat"`
		Lon         *float64 `json:"lon"`
		Description *string  `json:"description"`
	}
	if err := readJSON(w, r, &in); err != nil {
		return err
	}
	edit := media.Edit{Position: in.Position, Lat: in.Lat, Lon: in.Lon, Description: in.Description}
	if in.Taken != nil {
		t, err := time.Parse("2006-01-02T15:04", *in.Taken)
		if err != nil || t.Year() < 1800 {
			return errBadInput
		}
		edit.Taken = &t
	}
	if in.Position && ((in.Lat == nil) != (in.Lon == nil) ||
		(in.Lat != nil && (*in.Lat < -90 || *in.Lat > 90 || *in.Lon < -180 || *in.Lon > 180))) {
		return fail(http.StatusBadRequest, "position invalide")
	}
	if in.Description != nil && (len(*in.Description) > 2000 || strings.ContainsRune(*in.Description, 0)) {
		return errBadInput
	}

	s.tree.Lock()
	defer s.tree.Unlock()
	m, err := s.mediaByID(r, u)
	if err != nil {
		return err
	}
	if m.role == "viewer" {
		return errForbidden
	}
	if !media.Writable(m.path) {
		return fail(http.StatusBadRequest, "ce format ne permet pas de modifier les informations")
	}
	before, err := os.Lstat(m.full)
	if err != nil {
		return err
	}
	var oldHash string
	if err := s.DB.QueryRow(r.Context(), `SELECT hash FROM media WHERE id = $1`, m.id).Scan(&oldHash); err != nil {
		return err
	}
	_, random := auth.NewToken()
	tmp := filepath.Join(s.Store.UploadDir(), "edit-"+hex.EncodeToString(random[:8])+path.Ext(m.path))
	defer os.Remove(tmp)
	if err := media.Write(r.Context(), m.full, tmp, edit); err != nil {
		log.Print(err)
		return fail(http.StatusUnprocessableEntity, "impossible de modifier ce fichier, il est resté intact")
	}
	// L'original n'est remplacé que par un fichier relisible.
	if _, err := media.Read(r.Context(), tmp); err != nil {
		return err
	}
	if err := os.Chmod(tmp, 0o640); err != nil {
		return err
	}
	if err := os.Rename(tmp, m.full); err != nil {
		return err
	}
	after, err := os.Lstat(m.full)
	if err != nil {
		return err
	}
	if _, err := s.DB.Exec(r.Context(), `UPDATE media SET inode = $2, size = $3, mtime = $4, status = 'pending',
		origin = CASE WHEN origin = '' THEN $5 ELSE origin END WHERE id = $1`,
		m.id, storage.Inode(after), after.Size(), after.ModTime().UnixNano(), oldHash); err != nil {
		return err
	}
	if _, err := s.DB.Exec(r.Context(), `UPDATE shares SET inode = $4 WHERE space_id = $1 AND path = $2 AND inode = $3
		AND trash_id IS NULL`, m.space, m.path, storage.Inode(before), storage.Inode(after)); err != nil {
		return err
	}
	if s.Process != nil {
		if err := s.Process(r.Context(), m.id); err != nil {
			return err
		}
	}
	// Le contenu a changé : les albums suivent la nouvelle empreinte.
	err = s.tx(r.Context(), func(tx pgx.Tx) error {
		if _, err := tx.Exec(r.Context(), `INSERT INTO album_items
			SELECT i.album_id, m.hash FROM album_items i JOIN albums a ON a.id = i.album_id
			JOIN media m ON m.id = $1 AND m.space_id = a.space_id
			WHERE i.hash = $2 AND m.hash <> $2 AND m.status <> 'pending' ON CONFLICT DO NOTHING`, m.id, oldHash); err != nil {
			return err
		}
		_, err := tx.Exec(r.Context(), `DELETE FROM album_items i USING albums a
			WHERE a.id = i.album_id AND a.space_id = $1 AND i.hash = $2
			AND NOT EXISTS (SELECT 1 FROM media WHERE space_id = $1 AND hash = $2)
			AND EXISTS (SELECT 1 FROM media WHERE id = $3 AND status <> 'pending')`, m.space, oldHash, m.id)
		return err
	})
	if err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

// geoPhotos liste les éléments situés, pour la carte.
func (s *Server) geoPhotos(w http.ResponseWriter, r *http.Request, u user) error {
	sp, err := s.photoSpace(r, u)
	if err != nil {
		return err
	}
	rows, err := s.DB.Query(r.Context(), `SELECT `+photoColumns+` FROM media
		WHERE space_id = $1 AND status <> 'pending' AND lat IS NOT NULL ORDER BY taken DESC, id DESC`, sp.ID)
	if err != nil {
		return err
	}
	return writePhotos(w, rows)
}

const photoColumns = `id, path, video, taken, width, height, lat, lon, duration, camera,
	description, false, to_hex(mtime) || '-' || to_hex(size) || '-' || status, status = 'pending'`

func writePhotos(w http.ResponseWriter, rows pgx.Rows) error {
	out, err := pgx.CollectRows(rows, pgx.RowToStructByPos[photo])
	if err != nil {
		return err
	}
	for i := range out {
		out[i].Writable = media.Writable(out[i].Path)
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

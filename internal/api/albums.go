// Albums d'une photothèque, et passage d'une photo d'une photothèque à l'autre.
package api

import (
	"errors"
	"io"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"

	"flowcloud/internal/storage"
)

type album struct {
	ID    int64  `json:"id"`
	Name  string `json:"name"`
	Count int    `json:"count"`
	Cover *int64 `json:"cover"` // élément le plus récent
}

func (s *Server) listAlbums(w http.ResponseWriter, r *http.Request, u user) error {
	sp, err := s.photoSpace(r, u)
	if err != nil {
		return err
	}
	rows, err := s.DB.Query(r.Context(), `SELECT a.id, a.name, count(m.id), (array_agg(m.id ORDER BY m.taken DESC))[1]
		FROM albums a
		LEFT JOIN album_items i ON i.album_id = a.id
		LEFT JOIN media m ON m.space_id = a.space_id AND m.hash = i.hash AND m.status <> 'pending'
		WHERE a.space_id = $1 GROUP BY a.id ORDER BY lower(a.name)`, sp.ID)
	if err != nil {
		return err
	}
	out, err := pgx.CollectRows(rows, pgx.RowToStructByPos[album])
	if err != nil {
		return err
	}
	return writeJSON(w, http.StatusOK, out)
}

func albumName(w http.ResponseWriter, r *http.Request) (string, error) {
	var in struct{ Name string }
	if err := readJSON(w, r, &in); err != nil {
		return "", err
	}
	name := strings.TrimSpace(in.Name)
	if name == "" || len(name) > 200 || strings.ContainsRune(name, 0) {
		return "", errBadInput
	}
	return name, nil
}

func (s *Server) createAlbum(w http.ResponseWriter, r *http.Request, u user) error {
	sp, err := s.photoSpace(r, u)
	if err != nil {
		return err
	}
	if sp.Role == "viewer" {
		return errForbidden
	}
	name, err := albumName(w, r)
	if err != nil {
		return err
	}
	var id int64
	if err := s.DB.QueryRow(r.Context(), `INSERT INTO albums (space_id, name) VALUES ($1, $2) RETURNING id`,
		sp.ID, name).Scan(&id); err != nil {
		return err
	}
	return writeJSON(w, http.StatusCreated, map[string]int64{"id": id})
}

// editableAlbum renvoie l'album et son espace si l'utilisateur peut le modifier.
func (s *Server) editableAlbum(r *http.Request, u user) (id, spaceID int64, err error) {
	if id, err = pathID(r, "id"); err != nil {
		return
	}
	var role string
	err = s.DB.QueryRow(r.Context(), `SELECT a.space_id, m.role FROM albums a
		JOIN members m ON m.space_id = a.space_id AND m.user_id = $2 WHERE a.id = $1`, id, u.ID).Scan(&spaceID, &role)
	if err == nil && role == "viewer" {
		err = errForbidden
	}
	return
}

func (s *Server) renameAlbum(w http.ResponseWriter, r *http.Request, u user) error {
	id, _, err := s.editableAlbum(r, u)
	if err != nil {
		return err
	}
	name, err := albumName(w, r)
	if err != nil {
		return err
	}
	if _, err := s.DB.Exec(r.Context(), `UPDATE albums SET name = $2 WHERE id = $1`, id, name); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

// deleteAlbum supprime le regroupement, jamais les photos.
func (s *Server) deleteAlbum(w http.ResponseWriter, r *http.Request, u user) error {
	id, _, err := s.editableAlbum(r, u)
	if err != nil {
		return err
	}
	if _, err := s.DB.Exec(r.Context(), `DELETE FROM albums WHERE id = $1`, id); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

// albumItems ajoute (POST) ou retire (DELETE) des éléments.
func (s *Server) albumItems(w http.ResponseWriter, r *http.Request, u user) error {
	id, spaceID, err := s.editableAlbum(r, u)
	if err != nil {
		return err
	}
	var in struct{ Media []int64 }
	if err := readJSON(w, r, &in); err != nil {
		return err
	}
	query := `INSERT INTO album_items SELECT $1, hash FROM media
		WHERE space_id = $2 AND id = ANY($3) AND hash <> '' ON CONFLICT DO NOTHING`
	if r.Method == http.MethodDelete {
		query = `DELETE FROM album_items WHERE album_id = $1
			AND hash IN (SELECT hash FROM media WHERE space_id = $2 AND id = ANY($3))`
	}
	if _, err := s.DB.Exec(r.Context(), query, id, spaceID, in.Media); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

// albumFilter lit ?album= ; 0 = toute la photothèque.
func albumFilter(r *http.Request) (int64, error) {
	v := r.URL.Query().Get("album")
	if v == "" {
		return 0, nil
	}
	id, err := strconv.ParseInt(v, 10, 64)
	if err != nil || id <= 0 {
		return 0, errBadInput
	}
	return id, nil
}

// inAlbum suppose $1 = espace et $2 = album (ou 0). Un album d'un autre espace ne donne rien.
const inAlbum = ` AND ($2::bigint = 0 OR hash IN (SELECT i.hash FROM album_items i
	JOIN albums a ON a.id = i.album_id WHERE a.id = $2 AND a.space_id = $1))`

type mediaRef struct {
	id, space int64
	path      string
	full      string
	role      string
	root      string
}

// mediaByID vérifie l'accès à un élément et qu'il est toujours en place.
func (s *Server) mediaByID(r *http.Request, u user) (mediaRef, error) {
	var m mediaRef
	id, err := pathID(r, "id")
	if err != nil {
		return m, err
	}
	var dir string
	var inode int64
	err = s.DB.QueryRow(r.Context(), `SELECT m.id, m.space_id, m.path, m.inode, s.dir, mb.role FROM media m
		JOIN spaces s ON s.id = m.space_id
		JOIN members mb ON mb.space_id = m.space_id AND mb.user_id = $2 WHERE m.id = $1`, id, u.ID).
		Scan(&m.id, &m.space, &m.path, &inode, &dir, &m.role)
	if err != nil {
		return m, err
	}
	m.root = s.Store.SpaceRoot("photos", dir)
	if m.full, err = storage.Resolve(m.root, m.path); err != nil {
		return m, err
	}
	if info, err := os.Lstat(m.full); err != nil || storage.Inode(info) != inode {
		return m, storage.ErrNotFound
	}
	return m, nil
}

// transfer copie ou déplace un élément vers une autre photothèque, au même emplacement.
func (s *Server) transfer(w http.ResponseWriter, r *http.Request, u user) error {
	var in struct {
		Space int64
		Move  bool
	}
	if err := readJSON(w, r, &in); err != nil {
		return err
	}
	s.tree.Lock()
	defer s.tree.Unlock()
	m, err := s.mediaByID(r, u)
	if err != nil {
		return err
	}
	if in.Move && m.role == "viewer" {
		return errForbidden
	}
	r.SetPathValue("space", strconv.FormatInt(in.Space, 10))
	dest, err := s.resolve(r, u, m.path, true)
	if err != nil {
		return err
	}
	if dest.Kind != "photos" || dest.Space == m.space {
		return errBadInput
	}
	info, err := os.Stat(m.full)
	if err != nil {
		return err
	}
	// Déplacer chez soi n'occupe rien de plus.
	var sameOwner bool
	if err := s.DB.QueryRow(r.Context(), `SELECT count(DISTINCT owner_id) = 1 FROM spaces WHERE id IN ($1, $2)`,
		m.space, dest.Space).Scan(&sameOwner); err != nil {
		return err
	}
	if !in.Move || !sameOwner {
		if err := s.checkQuota(r.Context(), dest.Space, info.Size()); err != nil {
			return err
		}
	}
	if err := os.MkdirAll(filepath.Dir(dest.Full), 0o750); err != nil {
		return err
	}
	source := m.full
	if !in.Move {
		if source, err = s.copyToTemp(m.full); err != nil {
			return err
		}
		defer os.Remove(source)
	}
	if _, err := s.Store.Place(source, dest.Full); err != nil {
		return err
	}
	if in.Move {
		if _, err := s.DB.Exec(r.Context(), `DELETE FROM media WHERE id = $1`, m.id); err != nil {
			return err
		}
		// Les partages de ce fichier visaient l'ancienne photothèque.
		if _, err := s.DB.Exec(r.Context(), `DELETE FROM shares WHERE space_id = $1 AND path = $2`,
			m.space, m.path); err != nil {
			return err
		}
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

// copyToTemp duplique un fichier dans le dossier d'envoi, en gardant sa date.
func (s *Server) copyToTemp(file string) (string, error) {
	src, err := os.Open(file)
	if err != nil {
		return "", err
	}
	defer src.Close()
	info, err := src.Stat()
	if err != nil {
		return "", err
	}
	// Même extension : les outils de métadonnées s'en servent.
	tmp, err := os.CreateTemp(s.Store.UploadDir(), "copy-*"+path.Ext(file))
	if err != nil {
		return "", err
	}
	_, err = io.Copy(tmp, src)
	err = errors.Join(err, tmp.Chmod(0o640), tmp.Close())
	if err == nil {
		err = os.Chtimes(tmp.Name(), info.ModTime(), info.ModTime())
	}
	if err != nil {
		os.Remove(tmp.Name())
		return "", err
	}
	return tmp.Name(), nil
}

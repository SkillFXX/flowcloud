// Versions précédentes : le contenu d'un fichier est gardé quand FlowCloud le remplace.
package api

import (
	"context"
	"log"
	"net/http"
	"os"
	"path"
	"time"

	"github.com/jackc/pgx/v5"

	"flowcloud/internal/storage"
)

const (
	maxVersions = 20 // par fichier ; au-delà, la plus ancienne s'en va
	// Un éditeur qui enregistre tout seul ne garde qu'une version par séance de travail.
	versionEvery = 10 * time.Minute
)

// overwrite met le fichier temporaire tmp à la place de l, dont l'ancien contenu devient une version, et
// fait suivre les partages (l'inode change). auto : enregistrement venu d'un éditeur. L'appelant tient
// s.tree. Une version impossible à garder n'empêche jamais d'enregistrer.
func (s *Server) overwrite(ctx context.Context, author int64, l location, tmp string, auto bool) (os.FileInfo, error) {
	old, err := os.Lstat(l.Full)
	if err != nil || !old.Mode().IsRegular() {
		return nil, storage.ErrNotFound
	}
	id, err := s.newVersion(ctx, author, l, old, auto)
	if err != nil {
		log.Print("version : ", err)
	}
	kept, err := s.Store.Overwrite(tmp, l.Full, id)
	if id != 0 && (!kept || err != nil) {
		s.DB.Exec(ctx, `DELETE FROM versions WHERE id = $1`, id)
	}
	if err != nil {
		return nil, err
	}
	info, err := os.Lstat(l.Full)
	if err != nil {
		return nil, err
	}
	if _, err := s.DB.Exec(ctx, `UPDATE shares SET inode = $4 WHERE space_id = $1 AND path = $2 AND inode = $3 AND trash_id IS NULL`,
		l.Space, l.Path, storage.Inode(old), storage.Inode(info)); err != nil {
		return nil, err
	}
	s.record(ctx, l.Space, l.Path, author, "edited", "")
	if kept {
		if err := s.trimVersions(ctx, l); err != nil {
			log.Print("versions : ", err)
		}
	}
	return info, nil
}

// newVersion inscrit une version ; zéro s'il n'y a rien à garder.
func (s *Server) newVersion(ctx context.Context, author int64, l location, old os.FileInfo, auto bool) (int64, error) {
	if old.Size() == 0 {
		return 0, nil
	}
	var days int
	if err := s.DB.QueryRow(ctx, `SELECT version_days FROM settings`).Scan(&days); err != nil || days == 0 {
		return 0, err
	}
	if auto {
		var recent bool
		err := s.DB.QueryRow(ctx, `SELECT coalesce((SELECT auto AND user_id IS NOT DISTINCT FROM nullif($3, 0) AND kept_at > now() - $4::interval
			FROM versions WHERE space_id = $1 AND path = $2 AND trash_id IS NULL ORDER BY id DESC LIMIT 1), false)`,
			l.Space, l.Path, author, versionEvery).Scan(&recent)
		if err != nil || recent {
			return 0, err
		}
	}
	var id int64
	err := s.DB.QueryRow(ctx, `INSERT INTO versions (space_id, path, size, modified, user_id, auto)
		VALUES ($1, $2, $3, $4, nullif($5, 0), $6) RETURNING id`, l.Space, l.Path, old.Size(), old.ModTime(), author, auto).Scan(&id)
	return id, err
}

// trimVersions limite le nombre de versions d'un fichier et tient le quota du propriétaire.
func (s *Server) trimVersions(ctx context.Context, l location) error {
	if err := s.deleteVersions(ctx, `space_id = $1 AND path = $2 AND trash_id IS NULL AND id NOT IN
		(SELECT id FROM versions WHERE space_id = $1 AND path = $2 AND trash_id IS NULL ORDER BY id DESC LIMIT $3)`,
		l.Space, l.Path, maxVersions); err != nil {
		return err
	}
	err := s.checkQuota(ctx, l.Space, 0) // retire les plus anciennes si le quota est dépassé
	if err == errQuota {
		err = nil
	}
	return err
}

// deleteVersions supprime les versions qui répondent à une condition, fichiers puis lignes.
func (s *Server) deleteVersions(ctx context.Context, where string, args ...any) error {
	rows, err := s.DB.Query(ctx, `SELECT id FROM versions WHERE `+where, args...)
	if err != nil {
		return err
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[int64])
	if err != nil {
		return err
	}
	for _, id := range ids {
		if err := s.Store.RemoveVersion(id); err != nil {
			return err
		}
		if _, err := s.DB.Exec(ctx, `DELETE FROM versions WHERE id = $1`, id); err != nil {
			return err
		}
	}
	return nil
}

// freeVersions libère au moins need octets chez une personne en retirant ses plus anciennes versions,
// ou ne retire rien si cela ne suffirait pas.
func (s *Server) freeVersions(ctx context.Context, owner, need int64) (bool, error) {
	rows, err := s.DB.Query(ctx, `SELECT v.id, v.size FROM versions v JOIN spaces sp ON sp.id = v.space_id
		WHERE sp.owner_id = $1 ORDER BY v.id`, owner)
	if err != nil {
		return false, err
	}
	var id, size int64
	var ids []int64
	if _, err := pgx.ForEachRow(rows, []any{&id, &size}, func() error {
		if need > 0 {
			ids = append(ids, id)
			need -= size
		}
		return nil
	}); err != nil || need > 0 {
		return false, err
	}
	return true, s.deleteVersions(ctx, `id = ANY($1)`, ids)
}

// versioned résout un fichier dont on peut voir les versions : pas à travers un partage, un ancien
// contenu n'était pas forcément destiné à son destinataire.
func (s *Server) versioned(r *http.Request, u user, write bool) (location, error) {
	l, err := s.resolve(r, u, r.URL.Query().Get("path"), write)
	if err == nil && (l.Via || l.Path == "") {
		err = errForbidden
	}
	return l, err
}

type version struct {
	ID       int64     `json:"id"`
	Size     int64     `json:"size"`
	Modified time.Time `json:"modified"`
	User     string    `json:"user"` // qui l'a remplacée
	Kept     time.Time `json:"kept"`
}

func (s *Server) listVersions(w http.ResponseWriter, r *http.Request, u user) error {
	l, err := s.versioned(r, u, false)
	if err != nil {
		return err
	}
	rows, err := s.DB.Query(r.Context(), `SELECT v.id, v.size, v.modified, coalesce(u.username, ''), v.kept_at
		FROM versions v LEFT JOIN users u ON u.id = v.user_id
		WHERE v.space_id = $1 AND v.path = $2 AND v.trash_id IS NULL ORDER BY v.id DESC`, l.Space, l.Path)
	if err != nil {
		return err
	}
	out, err := pgx.CollectRows(rows, pgx.RowToStructByPos[version])
	if err != nil {
		return err
	}
	return writeJSON(w, http.StatusOK, out)
}

// oneVersion vérifie que la version demandée est bien celle du fichier demandé.
func (s *Server) oneVersion(r *http.Request, u user, write bool) (location, int64, error) {
	l, err := s.versioned(r, u, write)
	if err != nil {
		return l, 0, err
	}
	id, err := pathID(r, "id")
	if err != nil {
		return l, 0, err
	}
	err = s.DB.QueryRow(r.Context(), `SELECT id FROM versions WHERE id = $1 AND space_id = $2 AND path = $3 AND trash_id IS NULL`,
		id, l.Space, l.Path).Scan(&id)
	return l, id, err
}

func (s *Server) versionContent(w http.ResponseWriter, r *http.Request, u user) error {
	l, id, err := s.oneVersion(r, u, false)
	if err != nil {
		return err
	}
	return serveNamed(w, r, s.Store.VersionFile(id), path.Base(l.Path))
}

// restoreVersion remet une version en place ; le contenu actuel devient à son tour une version.
func (s *Server) restoreVersion(w http.ResponseWriter, r *http.Request, u user) error {
	s.tree.Lock()
	defer s.tree.Unlock()
	l, id, err := s.oneVersion(r, u, true)
	if err != nil {
		return err
	}
	ctx := r.Context()
	dir, err := os.MkdirTemp(s.Store.UploadDir(), "version-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	// Une copie : la version reste disponible.
	tmp := dir + "/file"
	if err := copyFile(s.Store.VersionFile(id), tmp); err != nil {
		return err
	}
	now := time.Now()
	os.Chtimes(tmp, now, now)
	if _, err := s.overwrite(ctx, u.ID, l, tmp, false); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func (s *Server) deleteVersion(w http.ResponseWriter, r *http.Request, u user) error {
	_, id, err := s.oneVersion(r, u, true)
	if err != nil {
		return err
	}
	if err := s.deleteVersions(r.Context(), `id = $1`, id); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

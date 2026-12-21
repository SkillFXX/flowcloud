package api

import (
	"context"
	"io"
	"mime"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"flowcloud/internal/storage"
)

// location est un élément du disque auquel l'utilisateur a accès.
type location struct {
	Space int64
	Path  string // relatif à l'espace
	Full  string
	Role  string
	Kind  string
	// Via est renseigné quand l'accès passe par un partage et non par l'espace.
	Via bool
}

// resolve vérifie les droits puis traduit le chemin client en chemin disque. {space} désigne
// soit un espace ("12"), soit un partage reçu ("p7") dont p est alors un sous-chemin.
func (s *Server) resolve(r *http.Request, u user, p string, write bool) (location, error) {
	var l location
	p, err := storage.Clean(p)
	if err != nil {
		return l, err
	}
	if id, ok := strings.CutPrefix(r.PathValue("space"), "p"); ok {
		return s.resolveShare(r, u, id, p, write)
	}
	sp, err := s.spaceFor(r, u, write)
	if err != nil {
		return l, err
	}
	l = location{Space: sp.ID, Path: p, Role: sp.Role, Kind: sp.Kind}
	l.Full, err = storage.Resolve(s.Store.SpaceRoot(sp.Kind, sp.dir), p)
	return l, err
}

func (s *Server) listFiles(w http.ResponseWriter, r *http.Request, u user) error {
	l, err := s.resolve(r, u, r.URL.Query().Get("path"), false)
	if err != nil {
		return err
	}
	entries, err := storage.List(l.Full)
	if err != nil {
		return err
	}
	if !l.Via && l.Role != "viewer" {
		if err := s.markShared(r, l, entries); err != nil {
			return err
		}
	}
	return writeJSON(w, http.StatusOK, entries)
}

// inline : types affichables dans le navigateur sans risque d'exécuter du script.
func inline(t string) bool {
	return t == "application/pdf" || t == "text/plain" || strings.HasPrefix(t, "video/") ||
		strings.HasPrefix(t, "audio/") || (strings.HasPrefix(t, "image/") && t != "image/svg+xml")
}

func (s *Server) content(w http.ResponseWriter, r *http.Request, u user) error {
	l, err := s.resolve(r, u, r.URL.Query().Get("path"), false)
	if err != nil {
		return err
	}
	return serveFile(w, r, l.Full)
}

func serveFile(w http.ResponseWriter, r *http.Request, full string) error {
	f, err := os.Open(full)
	if err != nil {
		return storage.ErrNotFound
	}
	defer f.Close()
	info, err := f.Stat()
	if err == nil && info.IsDir() && r.URL.Query().Get("download") != "" {
		return serveZip(w, r, full)
	}
	if err != nil || !info.Mode().IsRegular() {
		return storage.ErrNotFound
	}
	ctype := mime.TypeByExtension(strings.ToLower(path.Ext(info.Name())))
	base, _, _ := mime.ParseMediaType(ctype)
	disposition := "attachment"
	if inline(base) && r.URL.Query().Get("download") == "" {
		disposition = "inline"
	} else {
		ctype = "application/octet-stream"
	}
	w.Header().Set("Content-Type", ctype)
	w.Header().Set("Content-Disposition", mime.FormatMediaType(disposition, map[string]string{"filename": info.Name()}))
	w.Header().Set("Cache-Control", "private, no-cache")
	http.ServeContent(w, r, "", info.ModTime(), f)
	return nil
}

func (s *Server) makeFolder(w http.ResponseWriter, r *http.Request, u user) error {
	var in struct{ Path string }
	if err := readJSON(w, r, &in); err != nil {
		return err
	}
	l, err := s.resolve(r, u, in.Path, true)
	if err != nil {
		return err
	}
	if err := s.Store.Mkdir(l.Full); err != nil {
		return err
	}
	s.record(r.Context(), l.Space, l.Path, u.ID, "created", "")
	w.WriteHeader(http.StatusCreated)
	return nil
}

func (s *Server) move(w http.ResponseWriter, r *http.Request, u user) error {
	var in struct{ From, To string }
	if err := readJSON(w, r, &in); err != nil {
		return err
	}
	if strings.Trim(in.From, "/") == "" || strings.Trim(in.To, "/") == "" {
		return errBadInput
	}
	s.tree.Lock()
	defer s.tree.Unlock()
	from, err := s.resolve(r, u, in.From, true)
	if err != nil {
		return err
	}
	to, err := s.resolve(r, u, in.To, true)
	if err != nil {
		return err
	}
	if err := s.moveItem(r.Context(), u, from, to); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

// moveItem déplace un élément dans son espace et met à jour tout ce qui le désigne par son chemin.
// L'appelant tient s.tree.
func (s *Server) moveItem(ctx context.Context, u user, from, to location) error {
	if err := s.Store.Move(from.Full, to.Full); err != nil {
		return err
	}
	// Les sessions d'édition aussi, pour enregistrer au bon endroit.
	if _, err := s.DB.Exec(ctx, `UPDATE docs SET path = $3 || substr(path, length($2) + 1)
		WHERE space_id = $1 AND (path = $2 OR starts_with(path, $2 || '/'))`,
		from.Space, from.Path, to.Path); err != nil {
		return err
	}
	// Les partages suivent l'élément déplacé.
	if _, err := s.DB.Exec(ctx, `UPDATE shares SET path = $3 || substr(path, length($2) + 1)
		WHERE space_id = $1 AND trash_id IS NULL AND (path = $2 OR starts_with(path, $2 || '/'))`,
		from.Space, from.Path, to.Path); err != nil {
		return err
	}
	if _, err := s.DB.Exec(ctx, `UPDATE activity SET path = $3 || substr(path, length($2) + 1)
		WHERE space_id = $1 AND trash_id IS NULL AND (path = $2 OR starts_with(path, $2 || '/'))`,
		from.Space, from.Path, to.Path); err != nil {
		return err
	}
	// Les épingles aussi.
	if _, err := s.DB.Exec(ctx, `UPDATE pins SET path = $3 || substr(path, length($2) + 1)
		WHERE space_id = $1 AND (path = $2 OR starts_with(path, $2 || '/'))`, from.Space, from.Path, to.Path); err != nil {
		return err
	}
	s.record(ctx, from.Space, to.Path, u.ID, "moved", from.Path)
	return nil
}

// remove met à la corbeille ; rien n'est détruit ici.
func (s *Server) remove(w http.ResponseWriter, r *http.Request, u user) error {
	p, err := storage.Clean(r.URL.Query().Get("path"))
	if err != nil || p == "" {
		return errBadInput
	}
	s.tree.Lock()
	defer s.tree.Unlock()
	l, err := s.resolve(r, u, p, true)
	if err != nil {
		return err
	}
	if err := s.trashLocation(r.Context(), u, l); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

// trashLocation met un élément à la corbeille. L'appelant tient s.tree.
func (s *Server) trashLocation(ctx context.Context, u user, l location) error {
	info, err := os.Lstat(l.Full)
	if err != nil {
		return storage.ErrNotFound
	}
	var id int64
	err = s.DB.QueryRow(ctx, `INSERT INTO trash (space_id, original_path, is_dir, size)
		VALUES ($1, $2, $3, $4) RETURNING id`, l.Space, l.Path, info.IsDir(), storage.Size(l.Full)).Scan(&id)
	if err != nil {
		return err
	}
	if err := s.Store.Trash(l.Full, id); err != nil {
		s.DB.Exec(ctx, `DELETE FROM trash WHERE id = $1`, id)
		return err
	}
	if _, err := s.DB.Exec(ctx, `DELETE FROM media WHERE space_id = $1 AND (path = $2 OR starts_with(path, $2 || '/'))`,
		l.Space, l.Path); err != nil {
		return err
	}
	// Les partages sont suspendus tant que l'élément est à la corbeille.
	if _, err := s.DB.Exec(ctx, `UPDATE shares SET trash_id = $3
		WHERE space_id = $1 AND trash_id IS NULL AND (path = $2 OR starts_with(path, $2 || '/'))`,
		l.Space, l.Path, id); err != nil {
		return err
	}
	s.record(ctx, l.Space, l.Path, u.ID, "trashed", "")
	_, err = s.DB.Exec(ctx, `UPDATE activity SET trash_id = $3
		WHERE space_id = $1 AND trash_id IS NULL AND (path = $2 OR starts_with(path, $2 || '/'))`,
		l.Space, l.Path, id)
	return err
}

type trashItem struct {
	ID      int64     `json:"id"`
	Path    string    `json:"path"`
	Dir     bool      `json:"dir"`
	Size    int64     `json:"size"`
	Deleted time.Time `json:"deleted"`
}

func (s *Server) listTrash(w http.ResponseWriter, r *http.Request, u user) error {
	sp, err := s.spaceFor(r, u, true)
	if err != nil {
		return err
	}
	rows, err := s.DB.Query(r.Context(), `SELECT id, original_path, is_dir, size, deleted_at FROM trash
		WHERE space_id = $1 ORDER BY deleted_at DESC`, sp.ID)
	if err != nil {
		return err
	}
	defer rows.Close()
	out := []trashItem{}
	for rows.Next() {
		var t trashItem
		if err := rows.Scan(&t.ID, &t.Path, &t.Dir, &t.Size, &t.Deleted); err != nil {
			return err
		}
		out = append(out, t)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	return writeJSON(w, http.StatusOK, out)
}

// trashEntry vérifie que l'élément appartient bien à l'espace demandé.
func (s *Server) trashEntry(r *http.Request, u user) (space, int64, string, error) {
	sp, err := s.spaceFor(r, u, true)
	if err != nil {
		return sp, 0, "", err
	}
	id, err := pathID(r, "id")
	if err != nil {
		return sp, 0, "", err
	}
	var p string
	err = s.DB.QueryRow(r.Context(), `SELECT original_path FROM trash WHERE id = $1 AND space_id = $2`, id, sp.ID).Scan(&p)
	return sp, id, p, err
}

func (s *Server) restore(w http.ResponseWriter, r *http.Request, u user) error {
	s.tree.Lock()
	defer s.tree.Unlock()
	sp, id, p, err := s.trashEntry(r, u)
	if err != nil {
		return err
	}
	root := s.Store.SpaceRoot(sp.Kind, sp.dir)
	target, err := storage.Resolve(root, filepath.ToSlash(p))
	if err != nil {
		return err
	}
	final, err := s.Store.Restore(id, target)
	if err != nil {
		return err
	}
	rel, err := filepath.Rel(root, final)
	if err != nil {
		return err
	}
	err = s.tx(r.Context(), func(tx pgx.Tx) error {
		if _, err := tx.Exec(r.Context(), `UPDATE shares SET path = $3 || substr(path, length($2) + 1), trash_id = NULL
			WHERE trash_id = $1`, id, p, filepath.ToSlash(rel)); err != nil {
			return err
		}
		if _, err := tx.Exec(r.Context(), `UPDATE activity SET path = $3 || substr(path, length($2) + 1), trash_id = NULL
			WHERE trash_id = $1`, id, p, filepath.ToSlash(rel)); err != nil {
			return err
		}
		_, err := tx.Exec(r.Context(), `DELETE FROM trash WHERE id = $1`, id)
		return err
	})
	if err != nil {
		return err
	}
	s.record(r.Context(), sp.ID, filepath.ToSlash(rel), u.ID, "restored", "")
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func (s *Server) purge(w http.ResponseWriter, r *http.Request, u user) error {
	_, id, _, err := s.trashEntry(r, u)
	if err != nil {
		return err
	}
	if err := s.Store.Purge(id); err != nil {
		return err
	}
	if _, err := s.DB.Exec(r.Context(), `DELETE FROM trash WHERE id = $1`, id); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

// emptyTrash supprime définitivement tout ce que contient la corbeille de l'espace.
func (s *Server) emptyTrash(w http.ResponseWriter, r *http.Request, u user) error {
	sp, err := s.spaceFor(r, u, true)
	if err != nil {
		return err
	}
	rows, err := s.DB.Query(r.Context(), `SELECT id FROM trash WHERE space_id = $1`, sp.ID)
	if err != nil {
		return err
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[int64])
	if err != nil {
		return err
	}
	// Un par un : après un échec, la base reste d'accord avec le disque.
	for _, id := range ids {
		if err := s.Store.Purge(id); err != nil {
			return err
		}
		if _, err := s.DB.Exec(r.Context(), `DELETE FROM trash WHERE id = $1`, id); err != nil {
			return err
		}
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

const maxText = 5 << 20

// saveText remplace le contenu d'un fichier texte modifié dans l'éditeur du site.
func (s *Server) saveText(w http.ResponseWriter, r *http.Request, u user) error {
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxText))
	if err != nil {
		return fail(http.StatusRequestEntityTooLarge, "fichier trop gros pour l'éditeur")
	}
	ctx := r.Context()
	target := r.URL.Query().Get("path")
	if _, err := s.resolve(r, u, target, true); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(s.Store.UploadDir(), "text-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	_, werr := tmp.Write(body)
	if cerr := tmp.Close(); werr == nil {
		werr = cerr
	}
	if werr != nil {
		return werr
	}
	if err := os.Chmod(tmp.Name(), 0o640); err != nil {
		return err
	}

	s.tree.Lock()
	defer s.tree.Unlock()
	l, err := s.resolve(r, u, target, true)
	if err != nil {
		return err
	}
	old, err := os.Lstat(l.Full)
	if err != nil || !old.Mode().IsRegular() {
		return storage.ErrNotFound
	}
	if grow := int64(len(body)) - old.Size(); grow > 0 {
		if err := s.checkQuota(ctx, l.Space, grow); err != nil {
			return err
		}
	}
	if err := os.Rename(tmp.Name(), l.Full); err != nil {
		return err
	}
	info, err := os.Lstat(l.Full)
	if err != nil {
		return err
	}
	s.record(ctx, l.Space, l.Path, u.ID, "edited", "")
	// Le remplacement change l'inode : les partages de ce fichier doivent suivre.
	_, err = s.DB.Exec(ctx, `UPDATE shares SET inode = $4 WHERE space_id = $1 AND path = $2 AND inode = $3 AND trash_id IS NULL`,
		l.Space, l.Path, storage.Inode(old), storage.Inode(info))
	if err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

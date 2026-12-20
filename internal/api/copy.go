package api

import (
	"context"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strings"
	"syscall"

	"flowcloud/internal/storage"
)

// Une copie à la fois, comme les extractions : elles se disputent le même disque.
var copySlot = make(chan struct{}, 1)

// resolveIn traduit un chemin dans un autre espace que celui de l'adresse (copier depuis un partage).
func (s *Server) resolveIn(r *http.Request, u user, space, p string, write bool) (location, error) {
	r2 := r.Clone(r.Context())
	r2.SetPathValue("space", space)
	return s.resolve(r2, u, p, write)
}

// copyItem copie un fichier ou un dossier, éventuellement depuis un autre espace ou un partage,
// dans un dossier de l'espace de l'adresse. Le nom est suivi de « (2) » s'il est déjà pris.
func (s *Server) copyItem(w http.ResponseWriter, r *http.Request, u user) error {
	var in struct{ Space, From, To string }
	if err := readJSON(w, r, &in); err != nil {
		return err
	}
	if in.Space == "" {
		in.Space = r.PathValue("space")
	}
	ctx := r.Context()
	select {
	case copySlot <- struct{}{}:
		defer func() { <-copySlot }()
	case <-ctx.Done():
		return ctx.Err()
	}
	src, err := s.resolveIn(r, u, in.Space, in.From, false)
	if err != nil {
		return err
	}
	if src.Path == "" || src.Kind != "files" {
		return errBadInput
	}
	dst, err := s.resolve(r, u, in.To, true)
	if err != nil {
		return err
	}
	if dst.Kind != "files" {
		return errBadInput
	}
	info, err := os.Lstat(src.Full)
	if err != nil || !(info.IsDir() || info.Mode().IsRegular()) {
		return storage.ErrNotFound
	}
	if d, err := os.Lstat(dst.Full); err != nil || !d.IsDir() {
		return storage.ErrNotFound
	}
	// Un dossier ne se copie pas dans lui-même.
	if dst.Full == src.Full || strings.HasPrefix(dst.Full, src.Full+string(filepath.Separator)) {
		return errBadInput
	}
	size := storage.Size(src.Full)
	var disk syscall.Statfs_t
	if err := syscall.Statfs(s.Store.UploadDir(), &disk); err != nil {
		return err
	}
	if free := disk.Bavail * uint64(disk.Bsize); free < diskMargin || uint64(size) > free-diskMargin {
		return fail(http.StatusInsufficientStorage, "pas assez d'espace libre pour copier")
	}
	pending, err := s.reserved(ctx, dst.Space)
	if err != nil {
		return err
	}
	if err := s.checkQuota(ctx, dst.Space, size+pending); err != nil {
		return err
	}
	tmp, err := os.MkdirTemp(s.Store.UploadDir(), "copy-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	if err := os.Chmod(tmp, 0o750); err != nil {
		return err
	}
	name := path.Base(src.Path)
	if err := copyTree(ctx, src.Full, filepath.Join(tmp, name)); err != nil {
		return err
	}

	s.tree.Lock()
	defer s.tree.Unlock()
	if dst, err = s.resolve(r, u, in.To, true); err != nil {
		return err
	}
	final, err := s.Store.Place(filepath.Join(tmp, name), filepath.Join(dst.Full, name))
	if err != nil {
		return err
	}
	s.record(ctx, dst.Space, path.Join(dst.Path, filepath.Base(final)), u.ID, "created", "")
	return writeJSON(w, http.StatusCreated, map[string]string{"name": filepath.Base(final)})
}

// copyTree copie fichiers et dossiers ; liens symboliques et fichiers spéciaux sont ignorés.
func copyTree(ctx context.Context, from, to string) error {
	return filepath.WalkDir(from, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		rel, _ := filepath.Rel(from, p)
		dest := filepath.Join(to, rel)
		switch {
		case d.IsDir():
			return os.Mkdir(dest, 0o750)
		case d.Type().IsRegular():
			return copyFile(p, dest)
		}
		return nil
	})
}

func copyFile(from, to string) error {
	in, err := os.Open(from)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(to, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o640)
	if err != nil {
		return err
	}
	_, err = io.Copy(out, in)
	if cerr := out.Close(); err == nil {
		err = cerr
	}
	if info, serr := os.Stat(from); serr == nil {
		os.Chtimes(to, info.ModTime(), info.ModTime())
	}
	return err
}

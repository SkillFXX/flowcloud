package api

import (
	"archive/zip"
	"context"
	"errors"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strings"
	"syscall"
	"unicode/utf8"

	"golang.org/x/text/encoding/charmap"

	"flowcloud/internal/storage"
)

// Une « bombe » est une petite archive qui se décompresse en des volumes énormes. Au-delà de
// bombFloor, un contenu plus de bombRatio fois plus gros que l'archive est refusé ; les fichiers
// ordinaires dépassent rarement un rapport de 10 à 20.
const (
	maxEntries = 100_000
	bombRatio  = 100
	bombFloor  = 100 << 20
	// Place que l'extraction laisse toujours libre sur le disque.
	diskMargin = 1 << 30
)

var (
	errBadArchive = fail(http.StatusBadRequest, "archive illisible ou invalide")
	errBomb       = fail(http.StatusRequestEntityTooLarge,
		"archive refusée : son contenu est démesuré par rapport à sa taille (bombe de décompression possible)")
	errTooMany = fail(http.StatusRequestEntityTooLarge, "archive refusée : plus de 100 000 éléments")
	errNoRoom  = fail(http.StatusInsufficientStorage, "pas assez d'espace libre pour extraire cette archive")
)

// Une extraction à la fois : deux de front pourraient ensemble dépasser le disque ou le quota.
var extractSlot = make(chan struct{}, 1)

type archiveItem struct {
	file *zip.File
	name string // chemin relatif vérifié
	dir  bool
}

// inspect lit l'index de l'archive et la refuse avant d'écrire quoi que ce soit.
func inspect(z *zip.Reader, archiveSize int64) (items []archiveItem, total uint64, err error) {
	if len(z.File) > maxEntries {
		return nil, 0, errTooMany
	}
	limit := max(uint64(archiveSize)*bombRatio, bombFloor)
	for _, f := range z.File {
		mode := f.Mode()
		// Les liens symboliques et fichiers spéciaux sont ignorés.
		if !mode.IsDir() && !mode.IsRegular() {
			continue
		}
		if f.Flags&1 != 0 {
			return nil, 0, fail(http.StatusBadRequest, "les archives protégées par mot de passe ne sont pas prises en charge")
		}
		if f.Method != zip.Store && f.Method != zip.Deflate {
			return nil, 0, fail(http.StatusBadRequest, "méthode de compression non prise en charge")
		}
		name := f.Name
		if !utf8.ValidString(name) { // ancien codage des archives créées sous Windows
			if name, err = charmap.CodePage850.NewDecoder().String(name); err != nil {
				return nil, 0, errBadArchive
			}
		}
		// Clean refuse « .. » : rien ne peut être écrit hors du dossier d'extraction.
		name, err = storage.Clean(name)
		if err != nil || name == "" {
			return nil, 0, errBadArchive
		}
		// Comparé avant d'additionner : des tailles fantaisistes ne font pas déborder le total.
		if f.UncompressedSize64 > limit-total {
			return nil, 0, errBomb
		}
		total += f.UncompressedSize64
		items = append(items, archiveItem{f, name, mode.IsDir()})
	}
	return items, total, nil
}

// unpack écrit les éléments dans dir, qui est vide et n'appartient qu'à cette extraction.
func unpack(ctx context.Context, items []archiveItem, dir string) error {
	for _, it := range items {
		if err := ctx.Err(); err != nil {
			return err
		}
		full := filepath.Join(dir, filepath.FromSlash(it.name))
		folder := full
		if !it.dir {
			folder = filepath.Dir(full)
		}
		if err := os.MkdirAll(folder, 0o750); err != nil {
			if errors.Is(err, syscall.ENOTDIR) || errors.Is(err, syscall.ENAMETOOLONG) {
				return errBadArchive
			}
			return err
		}
		if it.dir {
			continue
		}
		if err := unpackFile(it.file, full); err != nil {
			return err
		}
	}
	return nil
}

func unpackFile(f *zip.File, full string) error {
	in, err := f.Open()
	if err != nil {
		return errBadArchive
	}
	defer in.Close()
	out, err := os.OpenFile(full, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o640)
	if errors.Is(err, fs.ErrExist) || errors.Is(err, syscall.EISDIR) || errors.Is(err, syscall.ENAMETOOLONG) {
		return errBadArchive // deux entrées du même nom, ou nom trop long
	}
	if err != nil {
		return err
	}
	// Jamais plus que la taille annoncée, sur laquelle portent les contrôles.
	n, err := io.Copy(out, io.LimitReader(in, int64(f.UncompressedSize64)+1))
	if closeErr := out.Close(); err == nil {
		err = closeErr
	}
	if errors.Is(err, syscall.ENOSPC) {
		return errNoRoom
	}
	if err != nil || uint64(n) != f.UncompressedSize64 {
		return errBadArchive
	}
	if !f.Modified.IsZero() {
		os.Chtimes(full, f.Modified, f.Modified)
	}
	return nil
}

// extract décompresse une archive ZIP dans un nouveau dossier, à côté d'elle.
func (s *Server) extract(w http.ResponseWriter, r *http.Request, u user) error {
	var in struct{ Path string }
	if err := readJSON(w, r, &in); err != nil {
		return err
	}
	p, err := storage.Clean(in.Path)
	if err != nil || p == "" || !strings.EqualFold(path.Ext(p), ".zip") {
		return errBadInput
	}
	ctx := r.Context()
	select {
	case extractSlot <- struct{}{}:
		defer func() { <-extractSlot }()
	case <-ctx.Done():
		return ctx.Err()
	}
	l, err := s.resolve(r, u, p, true)
	if err != nil {
		return err
	}
	if l.Kind != "files" {
		return errBadInput
	}
	info, err := os.Lstat(l.Full)
	if err != nil || !info.Mode().IsRegular() {
		return storage.ErrNotFound
	}
	z, err := zip.OpenReader(l.Full)
	if err != nil {
		return errBadArchive
	}
	defer z.Close()
	items, total, err := inspect(&z.Reader, info.Size())
	if err != nil {
		return err
	}
	var disk syscall.Statfs_t
	if err := syscall.Statfs(s.Store.UploadDir(), &disk); err != nil {
		return err
	}
	if free := disk.Bavail * uint64(disk.Bsize); free < diskMargin || total > free-diskMargin {
		return errNoRoom
	}
	pending, err := s.reserved(ctx, l.Space)
	if err != nil {
		return err
	}
	if err := s.checkQuota(ctx, l.Space, int64(total)+pending); err != nil {
		return err
	}
	tmp, err := os.MkdirTemp(s.Store.UploadDir(), "extract-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp) // sans effet une fois le dossier mis en place
	if err := os.Chmod(tmp, 0o750); err != nil {
		return err
	}
	if err := unpack(ctx, items, tmp); err != nil {
		return err
	}

	// L'arborescence a pu changer pendant l'extraction.
	s.tree.Lock()
	defer s.tree.Unlock()
	l, err = s.resolve(r, u, p, true)
	if err != nil {
		return err
	}
	name := path.Base(p)
	name = strings.TrimSpace(name[:len(name)-len(".zip")])
	if !storage.ValidName(name) {
		name = "Archive"
	}
	final, err := s.Store.Place(tmp, filepath.Join(filepath.Dir(l.Full), name))
	if err != nil {
		return err
	}
	s.record(ctx, l.Space, path.Join(path.Dir(l.Path), filepath.Base(final)), u.ID, "created", "")
	return writeJSON(w, http.StatusCreated, map[string]string{"name": filepath.Base(final)})
}

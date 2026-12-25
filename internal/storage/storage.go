// Package storage manipule les fichiers sur le disque. Tout chemin venant d'un client
// passe par Resolve.
package storage

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
)

var (
	ErrBadPath  = errors.New("chemin invalide")
	ErrExists   = errors.New("un élément porte déjà ce nom")
	ErrNotFound = errors.New("introuvable")
)

const internalDir = ".flowcloud"

type Store struct {
	root string
	// Sérialise « vérifier puis renommer » pour ne jamais écraser un fichier.
	mu sync.Mutex
}

type Entry struct {
	Name     string    `json:"name"`
	Dir      bool      `json:"dir"`
	Size     int64     `json:"size"`
	Modified time.Time `json:"modified"`
	Shared   bool      `json:"shared,omitempty"`
	Starred  bool      `json:"starred,omitempty"`
}

// Inode identifie un élément indépendamment de son nom.
func Inode(info fs.FileInfo) int64 {
	if st, ok := info.Sys().(*syscall.Stat_t); ok {
		return int64(st.Ino)
	}
	return 0
}

func New(root string) (*Store, error) {
	abs, err := filepath.Abs(root)
	if err != nil {
		return nil, err
	}
	for _, d := range []string{"files", internalDir + "/uploads", internalDir + "/trash", internalDir + "/versions"} {
		if err := os.MkdirAll(filepath.Join(abs, d), 0o750); err != nil {
			return nil, err
		}
	}
	return &Store{root: abs}, nil
}

// SpaceRoot renvoie le dossier d'un espace. dir vient de la base.
func (s *Store) SpaceRoot(dir string) string { return filepath.Join(s.root, "files", dir) }

// LibraryRoot : dossier d'une ancienne photothèque (voir index.MoveLibraries).
func (s *Store) LibraryRoot(dir string) string { return filepath.Join(s.root, "photos", dir) }

// RemoveLibraries retire le dossier des anciennes photothèques s'il est vide.
func (s *Store) RemoveLibraries() { os.Remove(filepath.Join(s.root, "photos")) }

// CacheDir contient les vignettes d'un espace ; tout peut y être reconstruit.
func (s *Store) CacheDir(space int64) string {
	return filepath.Join(s.root, internalDir, "cache", fmt.Sprint(space))
}

func (s *Store) UploadDir() string { return filepath.Join(s.root, internalDir, "uploads") }

func (s *Store) trashDir(id int64) string {
	return filepath.Join(s.root, internalDir, "trash", fmt.Sprint(id))
}

// ValidName vérifie un nom de fichier ou de dossier isolé.
func ValidName(name string) bool {
	return name != "" && name != "." && name != ".." && name != internalDir &&
		len(name) <= 255 && !strings.ContainsAny(name, "/\\\x00")
}

// Clean normalise un chemin relatif à un espace ("" désigne la racine).
func Clean(p string) (string, error) {
	p = strings.Trim(p, "/")
	if p == "" {
		return "", nil
	}
	for _, part := range strings.Split(p, "/") {
		if !ValidName(part) {
			return "", ErrBadPath
		}
	}
	return p, nil
}

// Resolve transforme un chemin client en chemin disque, en refusant toute sortie de l'espace,
// y compris par un lien symbolique.
func Resolve(spaceRoot, p string) (string, error) {
	rel, err := Clean(p)
	if err != nil {
		return "", err
	}
	full := spaceRoot
	if rel == "" {
		return full, nil
	}
	for _, part := range strings.Split(rel, "/") {
		full = filepath.Join(full, part)
		info, err := os.Lstat(full)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return "", ErrBadPath
		}
		if info.Mode()&fs.ModeSymlink != 0 {
			return "", ErrBadPath
		}
	}
	return full, nil
}

func List(dir string) ([]Entry, error) {
	items, err := os.ReadDir(dir)
	if errors.Is(err, fs.ErrNotExist) || errors.Is(err, syscall.ENOTDIR) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	out := []Entry{}
	for _, it := range items {
		info, err := it.Info()
		if err != nil || it.Type()&fs.ModeSymlink != 0 || !ValidName(it.Name()) {
			continue
		}
		out = append(out, Entry{Name: it.Name(), Dir: it.IsDir(), Size: info.Size(), Modified: info.ModTime()})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Dir != out[j].Dir {
			return out[i].Dir
		}
		return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name)
	})
	return out, nil
}

func exists(p string) bool {
	_, err := os.Lstat(p)
	return err == nil
}

// freeName ajoute " (2)", " (3)"… tant que le nom est pris.
func freeName(target string) string {
	if !exists(target) {
		return target
	}
	dir, name := filepath.Split(target)
	ext := path.Ext(name)
	if ext == name {
		ext = ""
	}
	base := strings.TrimSuffix(name, ext)
	for i := 2; ; i++ {
		c := filepath.Join(dir, fmt.Sprintf("%s (%d)%s", base, i, ext))
		if !exists(c) {
			return c
		}
	}
}

func (s *Store) Mkdir(full string) error {
	err := os.Mkdir(full, 0o750)
	switch {
	case errors.Is(err, fs.ErrExist):
		return ErrExists
	case errors.Is(err, fs.ErrNotExist):
		return ErrNotFound
	}
	return err
}

// Move renomme ou déplace sans jamais écraser.
func (s *Store) Move(from, to string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !exists(from) {
		return ErrNotFound
	}
	if exists(to) {
		return ErrExists
	}
	if strings.HasPrefix(to, from+string(filepath.Separator)) {
		return ErrBadPath
	}
	err := os.Rename(from, to)
	if errors.Is(err, fs.ErrNotExist) {
		return ErrNotFound
	}
	return err
}

// Place range un fichier terminé (upload) sous un nom libre et renvoie le chemin obtenu.
func (s *Store) Place(tmp, target string) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	final := freeName(target)
	return final, os.Rename(tmp, final)
}

// MkdirFree crée un dossier sous un nom libre et renvoie le chemin obtenu.
func (s *Store) MkdirFree(target string) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	final := freeName(target)
	return final, os.Mkdir(final, 0o750)
}

// VersionFile : le contenu d'une version précédente.
func (s *Store) VersionFile(id int64) string {
	return filepath.Join(s.root, internalDir, "versions", strconv.FormatInt(id, 10))
}

// RemoveVersion supprime le contenu d'une version, s'il existe encore.
func (s *Store) RemoveVersion(id int64) error {
	if err := os.Remove(s.VersionFile(id)); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}

// Versions liste les versions présentes sur le disque.
func (s *Store) Versions() []int64 {
	items, _ := os.ReadDir(filepath.Join(s.root, internalDir, "versions"))
	var out []int64
	for _, it := range items {
		if id, err := strconv.ParseInt(it.Name(), 10, 64); err == nil {
			out = append(out, id)
		}
	}
	return out
}

// Overwrite remplace full par tmp. Avec version, l'ancien contenu est gardé sous cet identifiant : par un
// lien, pour que le fichier ne manque à aucun moment, ou par un renommage là où les liens n'existent pas.
func (s *Store) Overwrite(tmp, full string, version int64) (kept bool, err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	file := s.VersionFile(version)
	moved := false
	if version != 0 {
		if kept = os.Link(full, file) == nil; !kept {
			moved = os.Rename(full, file) == nil
			kept = moved
		}
	}
	if err = os.Rename(tmp, full); err != nil && kept {
		if moved {
			os.Rename(file, full)
		} else {
			os.Remove(file)
		}
		kept = false
	}
	return kept, err
}

// Trash déplace un élément dans la corbeille, sous l'identifiant donné.
func (s *Store) Trash(full string, id int64) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	dir := s.trashDir(id)
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return err
	}
	err := os.Rename(full, filepath.Join(dir, filepath.Base(full)))
	if errors.Is(err, fs.ErrNotExist) {
		return ErrNotFound
	}
	return err
}

// Restore remet un élément à sa place (ou à côté si le nom a été repris) et renvoie
// le chemin obtenu.
func (s *Store) Restore(id int64, target string) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := os.MkdirAll(filepath.Dir(target), 0o750); err != nil {
		return "", err
	}
	final := freeName(target)
	if err := os.Rename(filepath.Join(s.trashDir(id), filepath.Base(target)), final); err != nil {
		return "", err
	}
	return final, os.Remove(s.trashDir(id))
}

// Purge supprime définitivement un élément de la corbeille.
func (s *Store) Purge(id int64) error { return os.RemoveAll(s.trashDir(id)) }

// Size additionne la taille d'un fichier ou d'un dossier.
func Size(full string) int64 {
	var n int64
	filepath.WalkDir(full, func(_ string, d fs.DirEntry, err error) error {
		if err == nil && d.Type().IsRegular() {
			if info, err := d.Info(); err == nil {
				n += info.Size()
			}
		}
		return nil
	})
	return n
}

// TrashSize mesure un élément de la corbeille.
func (s *Store) TrashSize(id int64) int64 { return Size(s.trashDir(id)) }

// AvatarFile : la photo de profil d'un compte.
func (s *Store) AvatarFile(id int64) string {
	return filepath.Join(s.root, internalDir, "avatars", strconv.FormatInt(id, 10)+".jpg")
}

// WriteAvatar remplace la photo de profil d'un compte.
func (s *Store) WriteAvatar(id int64, b []byte) error {
	file := s.AvatarFile(id)
	if err := os.MkdirAll(filepath.Dir(file), 0o750); err != nil {
		return err
	}
	if err := os.WriteFile(file+".tmp", b, 0o640); err != nil {
		return err
	}
	return os.Rename(file+".tmp", file)
}

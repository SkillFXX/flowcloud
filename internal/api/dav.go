package api

// WebDAV : « Mes fichiers » et les éléments partagés avec la personne, sous /dav/.
// Les droits, la corbeille, le quota, l'historique et les partages sont ceux de l'interface :
// les opérations passent par les mêmes fonctions (moveItem, trashLocation, checkQuota).

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	"golang.org/x/net/webdav"

	"flowcloud/internal/auth"
	"flowcloud/internal/storage"
)

const (
	davPrefix = "/dav"
	// davShared est le nom par défaut du dossier virtuel des partages reçus ; il suit la langue du
	// compte (clé webdav.shared_folder des traductions).
	davShared  = "Partagés avec moi"
	davAuthTTL = 5 * time.Minute
)

// davCreds garde quelques minutes les identifiants déjà vérifiés : un client WebDAV envoie
// le mot de passe à chaque requête, et le hachage est volontairement lent.
type davCreds struct {
	mu    sync.Mutex
	key   []byte
	seen  map[[32]byte]davSeen
	locks sync.Map // identifiant -> webdav.LockSystem
}

type davSeen struct {
	id      int64
	expires time.Time
}

func (c *davCreds) digest(login, password string) [32]byte {
	if c.key == nil {
		c.key = make([]byte, 32)
		rand.Read(c.key)
	}
	h := sha256.New()
	h.Write(c.key)
	fmt.Fprintf(h, "%d:%s:%s", len(login), login, password)
	var out [32]byte
	copy(out[:], h.Sum(nil))
	return out
}

func (s *Server) davLogin(r *http.Request) (user, error) {
	var u user
	login, password, ok := r.BasicAuth()
	if !ok {
		return u, fail(http.StatusUnauthorized, "identifiants requis")
	}
	login = strings.ToLower(strings.TrimSpace(login))
	c := &s.dav
	c.mu.Lock()
	sum := c.digest(login, password)
	seen, hit := c.seen[sum]
	c.mu.Unlock()
	var id int64
	if hit && time.Now().Before(seen.expires) {
		id = seen.id
	} else {
		key := clientIP(r) + "|" + login
		if s.logins.recent(key) >= 10 {
			return u, fail(http.StatusTooManyRequests, "trop de tentatives, réessayez dans 15 minutes")
		}
		var hash string
		err := s.DB.QueryRow(r.Context(), `SELECT id, password_hash FROM users
			WHERE (lower(email) = $1 OR (email = '' AND username = $1)) AND NOT disabled`, login).Scan(&id, &hash)
		if err != nil {
			hash = unknownHash()
		}
		if !auth.CheckPassword(hash, password) || err != nil {
			s.logins.add(key)
			return u, fail(http.StatusUnauthorized, "identifiants incorrects")
		}
		c.mu.Lock()
		if c.seen == nil || len(c.seen) > 1000 {
			c.seen = map[[32]byte]davSeen{}
		}
		c.seen[sum] = davSeen{id, time.Now().Add(davAuthTTL)}
		c.mu.Unlock()
	}
	// Un compte désactivé ou supprimé entre-temps perd l'accès tout de suite.
	err := s.DB.QueryRow(r.Context(), `SELECT id, username, is_admin FROM users WHERE id = $1 AND NOT disabled`, id).
		Scan(&u.ID, &u.Username, &u.Admin)
	if err != nil {
		return u, fail(http.StatusUnauthorized, "identifiants incorrects")
	}
	return u, nil
}

func (s *Server) davLocks(id int64) webdav.LockSystem {
	ls, _ := s.dav.locks.LoadOrStore(id, webdav.NewMemLS())
	return ls.(webdav.LockSystem)
}

// davServe répond sur /dav/. Il est servi hors de « protect » : les clients WebDAV n'envoient pas
// l'en-tête des pages du site, et l'authentification est celle de la requête (jamais le cookie).
func (s *Server) davServe(w http.ResponseWriter, r *http.Request) {
	// Un fichier ouvert dans un navigateur ne doit jamais pouvoir exécuter de script.
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Content-Security-Policy", "sandbox; default-src 'none'")
	if !s.webdavOn(r.Context()) {
		reply(w, fail(http.StatusNotFound, "WebDAV n'est pas activé"))
		return
	}
	u, err := s.davLogin(r)
	if err != nil {
		var he httpError
		if errors.As(err, &he) && he.code == http.StatusUnauthorized {
			w.Header().Set("WWW-Authenticate", `Basic realm="FlowCloud", charset="UTF-8"`)
		}
		reply(w, err)
		return
	}
	fsys := &davFS{s: s, u: u, r: r}
	if code := fsys.precheck(); code != 0 {
		w.WriteHeader(code)
		return
	}
	h := &webdav.Handler{Prefix: davPrefix, FileSystem: fsys, LockSystem: s.davLocks(u.ID)}
	out := &statusWriter{ResponseWriter: w, code: http.StatusOK}
	h.ServeHTTP(out, r)
	if r.Method != http.MethodGet && r.Method != http.MethodHead && r.Method != http.MethodOptions &&
		r.Method != "PROPFIND" && out.code < 400 {
		s.changed()
	}
}

// davFS est le système de fichiers vu par une personne, pour une requête.
type davFS struct {
	s *Server
	u user
	r *http.Request

	loaded  bool
	ownID   int64
	ownRoot string
	list    []davShare
	shared  string // nom du dossier des partages, dans la langue de la personne
}

type davShare struct {
	name string
	sh   share
}

func (f *davFS) ctx() context.Context { return f.r.Context() }

// load lit une fois par requête l'espace de la personne et ses partages reçus.
func (f *davFS) load() error {
	if f.loaded {
		return nil
	}
	err := f.s.DB.QueryRow(f.ctx(), `SELECT id FROM spaces WHERE owner_id = $1 AND kind = 'files' AND NOT gallery`, f.u.ID).Scan(&f.ownID)
	if err != nil {
		return err
	}
	var language string
	if err := f.s.DB.QueryRow(f.ctx(), `SELECT language FROM users WHERE id = $1`, f.u.ID).Scan(&language); err != nil {
		return err
	}
	f.shared = f.s.sharedFolderName(language)
	req := f.request(fmt.Sprint(f.ownID))
	l, err := f.s.resolve(req, f.u, "", false)
	if err != nil {
		return err
	}
	f.ownRoot = l.Full
	list, err := f.s.shares(f.ctx(), `WHERE `+receivedBy("$1")+` ORDER BY sh.created_at`, f.u.ID)
	if err != nil {
		return err
	}
	taken := map[string]int{}
	for _, sh := range list {
		if sh.State == "active" {
			taken[strings.ToLower(path.Base(sh.Path))]++
		}
	}
	for _, sh := range list {
		if sh.State != "active" {
			continue
		}
		name := path.Base(sh.Path)
		if taken[strings.ToLower(name)] > 1 {
			ext := path.Ext(name)
			name = fmt.Sprintf("%s (%d)%s", strings.TrimSuffix(name, ext), sh.ID, ext)
		}
		f.list = append(f.list, davShare{name, sh})
	}
	f.loaded = true
	return nil
}

// request fabrique la requête que resolve attend : {space} vaut « 12 » (espace) ou « p7 » (partage).
func (f *davFS) request(space string) *http.Request {
	r := f.r.Clone(f.ctx())
	r.SetPathValue("space", space)
	return r
}

type davKind int

const (
	davReal      davKind = iota
	davRoot              // « / »
	davSharedDir         // « /Partagés avec moi »
)

type davNode struct {
	kind      davKind
	loc       location
	shareRoot bool   // la racine d'un partage reçu : on ne la renomme ni ne la supprime
	name      string // nom affiché quand il diffère du disque
	atRoot    bool   // directement dans « Mes fichiers »
}

func split(name string) []string {
	name = path.Clean("/" + name)
	if name == "/" {
		return nil
	}
	return strings.Split(strings.TrimPrefix(name, "/"), "/")
}

// locate traduit un chemin WebDAV en élément, en vérifiant les droits.
func (f *davFS) locate(name string, write bool) (davNode, error) {
	if err := f.load(); err != nil {
		return davNode{}, err
	}
	parts := split(name)
	if len(parts) == 0 {
		return davNode{kind: davRoot}, nil
	}
	if parts[0] == f.shared {
		if _, err := os.Lstat(filepath.Join(f.ownRoot, f.shared)); err != nil { // un vrai dossier du même nom l'emporte
			if len(parts) == 1 {
				return davNode{kind: davSharedDir}, nil
			}
			for _, d := range f.list {
				if d.name != parts[1] {
					continue
				}
				rest := strings.Join(parts[2:], "/")
				l, err := f.s.resolve(f.request(fmt.Sprintf("p%d", d.sh.ID)), f.u, rest, write)
				return davNode{loc: l, shareRoot: rest == "", name: d.name}, err
			}
			return davNode{}, storage.ErrNotFound
		}
	}
	l, err := f.s.resolve(f.request(fmt.Sprint(f.ownID)), f.u, strings.Join(parts, "/"), write)
	return davNode{loc: l, atRoot: len(parts) == 1}, err
}

// davError traduit nos erreurs en celles que la bibliothèque WebDAV sait convertir en code HTTP.
func davError(err error) error {
	var he httpError
	switch {
	case err == nil:
		return nil
	case errors.Is(err, storage.ErrNotFound), errors.Is(err, pgx.ErrNoRows):
		return os.ErrNotExist
	case errors.Is(err, storage.ErrExists):
		return os.ErrExist
	case errors.Is(err, storage.ErrBadPath):
		return os.ErrInvalid
	case errors.As(err, &he) && he.code == http.StatusForbidden:
		return os.ErrPermission
	}
	return err
}

// sharedDir : ce chemin est-il dans le dossier virtuel des partages (et non dans un vrai dossier du même nom) ?
func (f *davFS) sharedDir(parts []string) bool {
	if len(parts) == 0 || parts[0] != f.shared {
		return false
	}
	_, err := os.Lstat(filepath.Join(f.ownRoot, f.shared))
	return err != nil
}

// precheck refuse d'emblée ce qui ne peut pas aboutir, avec le bon code : la bibliothèque
// répond « introuvable » à presque toute erreur d'écriture.
func (f *davFS) precheck() int {
	m := f.r.Method
	if m != http.MethodPut && m != "MKCOL" && m != http.MethodDelete && m != "MOVE" && m != "COPY" {
		return 0
	}
	if err := f.load(); err != nil {
		return http.StatusInternalServerError
	}
	// modifiable : on peut créer, remplacer, déplacer ou supprimer à cet endroit.
	modifiable := func(name string) bool {
		parts := split(name)
		// La racine, le dossier des partages et la racine de chaque partage reçu sont fixes.
		if len(parts) == 0 || (f.sharedDir(parts) && len(parts) <= 2) {
			return false
		}
		_, err := f.locate(name, true)
		return !errors.Is(davError(err), os.ErrPermission)
	}
	name, ok := strings.CutPrefix(f.r.URL.Path, davPrefix)
	if !ok {
		return 0
	}
	if m != "COPY" && !modifiable(name) {
		return http.StatusForbidden
	}
	if m == "MOVE" || m == "COPY" {
		dest := f.r.Header.Get("Destination")
		if i := strings.Index(dest, davPrefix); i >= 0 {
			if v, err := url.PathUnescape(strings.SplitN(dest[i+len(davPrefix):], "?", 2)[0]); err == nil && !modifiable(v) {
				return http.StatusForbidden
			}
		}
	}
	if m == http.MethodPut && f.r.ContentLength > 0 {
		if n, err := f.locate(name, true); err == nil && n.kind == davReal {
			if err := f.s.checkQuota(f.ctx(), n.loc.Space, f.r.ContentLength); err != nil {
				return http.StatusInsufficientStorage
			}
		}
	}
	return 0
}

// info enveloppe un FileInfo pour en changer le nom (racine d'un partage reçu).
type davInfo struct {
	fs.FileInfo
	name string
}

func (i davInfo) Name() string { return i.name }

type virtualDir struct{ name string }

func (v virtualDir) Name() string     { return v.name }
func (virtualDir) Size() int64        { return 0 }
func (virtualDir) Mode() fs.FileMode  { return fs.ModeDir | 0o755 }
func (virtualDir) ModTime() time.Time { return time.Time{} }
func (virtualDir) IsDir() bool        { return true }
func (virtualDir) Sys() any           { return nil }

func (f *davFS) lstat(n davNode) (fs.FileInfo, error) {
	info, err := os.Lstat(n.loc.Full)
	if err != nil {
		return nil, os.ErrNotExist
	}
	if !info.IsDir() && !info.Mode().IsRegular() {
		return nil, os.ErrNotExist // liens et fichiers spéciaux ne sont pas montrés
	}
	if n.name != "" {
		return davInfo{info, n.name}, nil
	}
	return info, nil
}

func (f *davFS) Stat(ctx context.Context, name string) (fs.FileInfo, error) {
	n, err := f.locate(name, false)
	if err != nil {
		return nil, davError(err)
	}
	switch n.kind {
	case davRoot:
		return virtualDir{"/"}, nil
	case davSharedDir:
		return virtualDir{f.shared}, nil
	}
	return f.lstat(n)
}

// entries liste le contenu d'un dossier virtuel ou réel.
func (f *davFS) entries(n davNode) ([]fs.FileInfo, error) {
	var out []fs.FileInfo
	switch n.kind {
	case davSharedDir:
		for _, d := range f.list {
			if info, err := f.lstat(davNode{loc: location{Full: d.sh.full}, name: d.name}); err == nil {
				out = append(out, info)
			}
		}
		return out, nil
	case davRoot:
		n = davNode{loc: location{Full: f.ownRoot}}
		if _, err := os.Lstat(filepath.Join(f.ownRoot, f.shared)); err != nil && len(f.list) > 0 {
			out = append(out, virtualDir{f.shared})
		}
	}
	items, err := os.ReadDir(n.loc.Full)
	if err != nil {
		return nil, err
	}
	for _, it := range items {
		if info, err := it.Info(); err == nil && (info.IsDir() || info.Mode().IsRegular()) {
			out = append(out, info)
		}
	}
	return out, nil
}

func (f *davFS) OpenFile(ctx context.Context, name string, flag int, _ os.FileMode) (webdav.File, error) {
	if flag&(os.O_WRONLY|os.O_RDWR|os.O_CREATE|os.O_TRUNC) != 0 {
		return f.create(name)
	}
	n, err := f.locate(name, false)
	if err != nil {
		return nil, davError(err)
	}
	if n.kind != davReal {
		list, err := f.entries(n)
		if err != nil {
			return nil, err
		}
		return &davDir{info: virtualDir{path.Base(name)}, list: list}, nil
	}
	info, err := f.lstat(n)
	if err != nil {
		return nil, err
	}
	if info.IsDir() {
		list, err := f.entries(n)
		if err != nil {
			return nil, err
		}
		return &davDir{info: info, list: list}, nil
	}
	file, err := os.Open(n.loc.Full)
	if err != nil {
		return nil, os.ErrNotExist
	}
	return &davFile{File: file, info: info}, nil
}

func (f *davFS) Mkdir(ctx context.Context, name string, _ os.FileMode) error {
	n, err := f.locate(name, true)
	if err != nil {
		return davError(err)
	}
	if n.kind != davReal {
		return os.ErrPermission
	}
	f.s.tree.Lock()
	defer f.s.tree.Unlock()
	if err := f.s.Store.Mkdir(n.loc.Full); err != nil {
		return davError(err)
	}
	f.s.record(ctx, n.loc.Space, n.loc.Path, f.u.ID, "created", "")
	return nil
}

func (f *davFS) RemoveAll(ctx context.Context, name string) error {
	n, err := f.locate(name, true)
	if err != nil {
		return davError(err)
	}
	if n.kind != davReal || n.shareRoot {
		return os.ErrPermission
	}
	f.s.tree.Lock()
	defer f.s.tree.Unlock()
	return davError(f.s.trashLocation(ctx, f.u, n.loc))
}

func (f *davFS) Rename(ctx context.Context, oldName, newName string) error {
	from, err := f.locate(oldName, true)
	if err != nil {
		return davError(err)
	}
	to, err := f.locate(newName, true)
	if err != nil {
		return davError(err)
	}
	if from.kind != davReal || to.kind != davReal || from.shareRoot || to.shareRoot {
		return os.ErrPermission
	}
	f.s.tree.Lock()
	defer f.s.tree.Unlock()
	if from.loc.Space == to.loc.Space {
		return davError(f.s.moveItem(ctx, f.u, from.loc, to.loc))
	}
	// D'un espace à l'autre : copie puis corbeille.
	if _, err := os.Lstat(to.loc.Full); err == nil {
		return os.ErrExist
	}
	if err := f.s.checkQuota(ctx, to.loc.Space, storage.Size(from.loc.Full)); err != nil {
		return err
	}
	if err := copyTree(ctx, from.loc.Full, to.loc.Full); err != nil {
		os.RemoveAll(to.loc.Full)
		return err
	}
	f.s.record(ctx, to.loc.Space, to.loc.Path, f.u.ID, "created", "")
	return davError(f.s.trashLocation(ctx, f.u, from.loc))
}

// create ouvre un fichier à écrire : le contenu va dans un fichier temporaire, rangé à la fermeture.
func (f *davFS) create(name string) (webdav.File, error) {
	n, err := f.locate(name, true)
	if err != nil {
		return nil, davError(err)
	}
	if n.kind != davReal || n.shareRoot {
		return nil, os.ErrPermission
	}
	if info, err := os.Lstat(n.loc.Full); err == nil && !info.Mode().IsRegular() {
		return nil, os.ErrInvalid
	}
	if parent, err := os.Lstat(filepath.Dir(n.loc.Full)); err != nil || !parent.IsDir() {
		return nil, os.ErrNotExist
	}
	tmp, err := os.CreateTemp(f.s.Store.UploadDir(), "dav-*")
	if err != nil {
		return nil, err
	}
	w := &davWriter{File: tmp, fs: f, loc: n.loc}
	if f.r.Method == http.MethodPut {
		w.expect = f.r.ContentLength
	}
	return w, nil
}

// davWriter reçoit un fichier envoyé ; rien n'apparaît sur le disque avant qu'il soit complet.
type davWriter struct {
	*os.File
	fs     *davFS
	loc    location
	expect int64 // taille annoncée (-1 : inconnue)
	closed bool
}

func (w *davWriter) Readdir(int) ([]fs.FileInfo, error) { return nil, os.ErrInvalid }
func (w *davWriter) Read([]byte) (int, error)           { return 0, os.ErrInvalid }

func (w *davWriter) Close() error {
	if w.closed {
		return nil
	}
	w.closed = true
	defer os.Remove(w.File.Name())
	info, err := w.File.Stat()
	if cerr := w.File.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return err
	}
	// Une coupure en cours d'envoi ne doit pas laisser un fichier tronqué.
	if w.fs.r.Context().Err() != nil || (w.expect > 0 && info.Size() != w.expect) {
		return io.ErrUnexpectedEOF
	}
	return w.commit(info.Size())
}

func (w *davWriter) commit(size int64) error {
	s, ctx, u := w.fs.s, w.fs.ctx(), w.fs.u
	s.tree.Lock()
	defer s.tree.Unlock()
	l := w.loc
	if err := os.Chmod(w.File.Name(), 0o640); err != nil {
		return err
	}
	old, err := os.Lstat(l.Full)
	switch {
	case err == nil && !old.Mode().IsRegular():
		return os.ErrInvalid
	case err == nil:
		if grow := size - old.Size(); grow > 0 {
			if err := s.checkQuota(ctx, l.Space, grow); err != nil {
				return err
			}
		}
		if err := os.Rename(w.File.Name(), l.Full); err != nil {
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
		return err
	}
	if err := s.checkQuota(ctx, l.Space, size); err != nil {
		return err
	}
	if err := os.Rename(w.File.Name(), l.Full); err != nil {
		return err
	}
	s.record(ctx, l.Space, l.Path, u.ID, "uploaded", "")
	return nil
}

// davFile est un fichier ouvert en lecture.
type davFile struct {
	*os.File
	info fs.FileInfo
}

func (d *davFile) Stat() (fs.FileInfo, error)         { return d.info, nil }
func (d *davFile) Write([]byte) (int, error)          { return 0, os.ErrPermission }
func (d *davFile) Readdir(int) ([]fs.FileInfo, error) { return nil, os.ErrInvalid }

// davDir est un dossier ouvert : sa liste est déjà filtrée.
type davDir struct {
	info fs.FileInfo
	list []fs.FileInfo
}

func (d *davDir) Close() error                   { return nil }
func (d *davDir) Read([]byte) (int, error)       { return 0, os.ErrInvalid }
func (d *davDir) Seek(int64, int) (int64, error) { return 0, os.ErrInvalid }
func (d *davDir) Write([]byte) (int, error)      { return 0, os.ErrPermission }
func (d *davDir) Stat() (fs.FileInfo, error)     { return d.info, nil }
func (d *davDir) Readdir(count int) ([]fs.FileInfo, error) {
	if count <= 0 || count >= len(d.list) {
		out := d.list
		d.list = nil
		return out, nil
	}
	out := d.list[:count]
	d.list = d.list[count:]
	return out, nil
}

// sharedFolderName lit le nom du dossier des partages dans la langue du compte, à défaut en français.
func (s *Server) sharedFolderName(language string) string {
	for _, code := range []string{language, "fr"} {
		if s.Locales == nil || !languageCode.MatchString(code) {
			continue
		}
		raw, err := fs.ReadFile(s.Locales, code+".json")
		if err != nil {
			continue
		}
		var texts map[string]string
		if json.Unmarshal(raw, &texts) == nil {
			if name := strings.TrimSpace(strings.NewReplacer("/", "-", "\\", "-").Replace(texts["webdav.shared_folder"])); name != "" {
				return name
			}
		}
	}
	return davShared
}

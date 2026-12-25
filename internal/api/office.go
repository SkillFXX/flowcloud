// Édition des documents avec OnlyOffice.
package api

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"flowcloud/internal/auth"
	"flowcloud/internal/office"
	"flowcloud/internal/storage"
)

// createDocument crée un document vide sans jamais écraser, et renvoie son nom final.
func (s *Server) createDocument(w http.ResponseWriter, r *http.Request, u user) error {
	var in struct{ Path string }
	if err := readJSON(w, r, &in); err != nil {
		return err
	}
	// Un format bureautique reçoit un modèle vide ; tout autre nom, un fichier vide.
	content, _ := office.Blank(strings.ToLower(strings.TrimPrefix(path.Ext(in.Path), ".")))
	s.tree.Lock()
	defer s.tree.Unlock()
	l, err := s.resolve(r, u, in.Path, true)
	if err != nil {
		return err
	}
	if info, err := os.Stat(filepath.Dir(l.Full)); err != nil || !info.IsDir() {
		return storage.ErrNotFound
	}
	if err := s.checkQuota(r.Context(), l.Space, int64(len(content))); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(s.Store.UploadDir(), "new-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	_, err = tmp.Write(content)
	if err := errors.Join(err, tmp.Chmod(0o640), tmp.Close()); err != nil {
		return err
	}
	final, err := s.Store.Place(tmp.Name(), l.Full)
	if err != nil {
		return err
	}
	s.record(r.Context(), l.Space, path.Join(path.Dir(l.Path), filepath.Base(final)), u.ID, "created", "")
	return writeJSON(w, http.StatusCreated, map[string]string{"name": filepath.Base(final)})
}

// editor renvoie la configuration signée avec laquelle le navigateur ouvre l'éditeur.
func (s *Server) editor(w http.ResponseWriter, r *http.Request, u user) error {
	conf := s.officeConfig(r.Context())
	if officeOn, _, err := s.choices(r.Context()); err != nil {
		return err
	} else if !conf.Enabled() || !officeOn {
		return fail(http.StatusNotFound, "OnlyOffice n'est pas disponible")
	}
	s.tree.Lock()
	defer s.tree.Unlock()
	l, err := s.resolve(r, u, r.URL.Query().Get("path"), false)
	if err != nil {
		return err
	}
	info, err := os.Lstat(l.Full)
	if err != nil || !info.Mode().IsRegular() {
		return storage.ErrNotFound
	}
	ext := strings.ToLower(strings.TrimPrefix(path.Ext(info.Name()), "."))
	kind, editable := office.Kind(ext)
	if kind == "" {
		return fail(http.StatusBadRequest, "format non pris en charge")
	}
	edit := editable && l.Role != "viewer"
	key, err := s.docKey(r, l, info)
	if err != nil {
		return err
	}
	// Le jeton de téléchargement est signé avec un secret dérivé, qu'OnlyOffice ne connaît pas.
	token, err := office.Sign(s.fileSecret(), map[string]any{"key": key, "exp": time.Now().Add(12 * time.Hour).Unix()})
	if err != nil {
		return err
	}
	public := strings.TrimRight(conf.PublicURL, "/") + "/api/onlyoffice"
	mode := "view"
	if edit {
		mode = "edit"
	}
	config := map[string]any{
		"documentType": kind,
		"document": map[string]any{
			"fileType": ext, "key": key, "title": info.Name(),
			"url":         public + "/file?t=" + url.QueryEscape(token),
			"permissions": map[string]any{"edit": edit, "download": true},
		},
		"editorConfig": map[string]any{
			"mode": mode, "lang": "fr",
			"callbackUrl": public + "/callback?key=" + key,
			"user":        map[string]any{"id": strconv.FormatInt(u.ID, 10), "name": s.displayName(r.Context(), u.Username)},
		},
	}
	signed, err := office.Sign(conf.Secret, config)
	if err != nil {
		return err
	}
	config["token"] = signed
	return writeJSON(w, http.StatusOK, map[string]any{"server": strings.TrimRight(conf.URL, "/"), "config": config})
}

func (s *Server) fileSecret() string { return "flowcloud-file:" + s.Office.Secret }

// docKey réutilise la session en cours tant que le fichier n'a pas changé hors de l'éditeur.
func (s *Server) docKey(r *http.Request, l location, info os.FileInfo) (string, error) {
	var key string
	err := s.DB.QueryRow(r.Context(), `SELECT key FROM docs WHERE space_id = $1 AND path = $2 AND inode = $3
		AND size = $4 AND mtime = $5`, l.Space, l.Path, storage.Inode(info), info.Size(), info.ModTime().UnixNano()).Scan(&key)
	if !errors.Is(err, pgx.ErrNoRows) {
		return key, err
	}
	_, hash := auth.NewToken()
	key = hex.EncodeToString(hash[:10])
	if _, err := s.DB.Exec(r.Context(), `DELETE FROM docs WHERE space_id = $1 AND path = $2`, l.Space, l.Path); err != nil {
		return "", err
	}
	_, err = s.DB.Exec(r.Context(), `INSERT INTO docs VALUES ($1, $2, $3, $4, $5, $6)`,
		key, l.Space, l.Path, storage.Inode(info), info.Size(), info.ModTime().UnixNano())
	return key, err
}

type doc struct {
	space int64
	path  string
	inode int64
	dir   string
}

func (s *Server) doc(r *http.Request, key string) (doc, error) {
	var d doc
	err := s.DB.QueryRow(r.Context(), `SELECT d.space_id, d.path, d.inode, sp.dir FROM docs d
		JOIN spaces sp ON sp.id = d.space_id WHERE d.key = $1`, key).Scan(&d.space, &d.path, &d.inode, &d.dir)
	return d, err
}

// current renvoie le chemin disque du document s'il est toujours à sa place.
func (s *Server) current(d doc) (string, bool) {
	full, err := storage.Resolve(s.Store.SpaceRoot(d.dir), d.path)
	if err != nil {
		return "", false
	}
	info, err := os.Lstat(full)
	return full, err == nil && info.Mode().IsRegular() && storage.Inode(info) == d.inode
}

// officeFile sert le document à OnlyOffice, qui n'a pas de session utilisateur.
func (s *Server) officeFile(w http.ResponseWriter, r *http.Request) error {
	var claims struct {
		Key string
		// Sans clé d'édition : un fichier précis, à lire pour en faire la vignette.
		Space int64
		Path  string
		Inode int64
	}
	if !s.officeConfig(r.Context()).Enabled() || office.Verify(s.fileSecret(), r.URL.Query().Get("t"), &claims) != nil {
		return errForbidden
	}
	var d doc
	var err error
	if claims.Key != "" {
		d, err = s.doc(r, claims.Key)
	} else {
		d = doc{space: claims.Space, path: claims.Path, inode: claims.Inode}
		err = s.DB.QueryRow(r.Context(), `SELECT dir FROM spaces WHERE id = $1`, d.space).Scan(&d.dir)
	}
	if err != nil {
		return err
	}
	full, ok := s.current(d)
	if !ok {
		return storage.ErrNotFound
	}
	return serveFile(w, r, full)
}

type callback struct {
	Key    string `json:"key"`
	Status int    `json:"status"`
	URL    string `json:"url"`
	// Users : identifiants des personnes à l'origine de l'enregistrement.
	Users []string `json:"users"`
}

// verifiedCallback n'accepte que ce qui est signé par OnlyOffice, dans le corps ou l'en-tête.
func (s *Server) verifiedCallback(w http.ResponseWriter, r *http.Request) (callback, error) {
	var cb callback
	raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 1<<20))
	if err != nil {
		return cb, errBadInput
	}
	var body struct{ Token string }
	if json.Unmarshal(raw, &body) != nil {
		return cb, errBadInput
	}
	if body.Token != "" {
		err = office.Verify(s.Office.Secret, body.Token, &cb)
	} else {
		var claims struct{ Payload callback }
		err = office.Verify(s.Office.Secret, strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer "), &claims)
		cb = claims.Payload
	}
	if err != nil || cb.Status == 0 || cb.Key == "" || cb.Key != r.URL.Query().Get("key") {
		return cb, errForbidden
	}
	return cb, nil
}

// officeCallback enregistre le document modifié.
// Statuts : 2 = prêt à enregistrer, 6 = enregistrement intermédiaire, 4 = fermé sans changement.
func (s *Server) officeCallback(w http.ResponseWriter, r *http.Request) error {
	if !s.officeConfig(r.Context()).Enabled() {
		return errForbidden
	}
	cb, err := s.verifiedCallback(w, r)
	if err != nil {
		return err
	}
	switch cb.Status {
	case 2, 6:
		if err := s.saveDocument(r, cb); err != nil {
			return err // OnlyOffice signale l'échec à l'utilisateur et garde sa copie
		}
	case 4:
		if _, err := s.DB.Exec(r.Context(), `DELETE FROM docs WHERE key = $1`, cb.Key); err != nil {
			return err
		}
	}
	return writeJSON(w, http.StatusOK, map[string]int{"error": 0})
}

func (s *Server) saveDocument(r *http.Request, cb callback) error {
	tmp, err := os.CreateTemp(s.Store.UploadDir(), "office-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	defer tmp.Close()
	// Téléchargement hors verrou : il peut être long.
	if err := s.officeConfig(r.Context()).Download(r.Context(), cb.URL, tmp); err != nil {
		return err
	}
	if err := tmp.Chmod(0o640); err != nil {
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}

	s.tree.Lock()
	defer s.tree.Unlock()
	d, err := s.doc(r, cb.Key)
	if err != nil {
		return err
	}
	// Les droits ont pu être retirés depuis l'ouverture du document.
	if allowed, err := s.anyMayEdit(r.Context(), cb.Users, d); err != nil {
		return err
	} else if !allowed {
		return errForbidden
	}
	full, ok := s.current(d)
	if !ok {
		// Supprimé ou déplacé hors de FlowCloud pendant l'édition : on ne perd pas le travail.
		name := path.Base(d.path)
		ext := path.Ext(name)
		target, err := storage.Resolve(s.Store.SpaceRoot(d.dir), strings.TrimSuffix(name, ext)+" (récupéré)"+ext)
		if err != nil {
			return err
		}
		if _, err := s.Store.Place(tmp.Name(), target); err != nil {
			return err
		}
		_, err = s.DB.Exec(r.Context(), `DELETE FROM docs WHERE key = $1`, cb.Key)
		return err
	}
	var author int64
	if len(cb.Users) > 0 {
		author, _ = strconv.ParseInt(cb.Users[0], 10, 64)
	}
	// Un compte supprimé entre-temps : la ligne reste, sans nom.
	s.DB.QueryRow(r.Context(), `SELECT coalesce((SELECT id FROM users WHERE id = $1), 0)`, author).Scan(&author)
	info, err := s.overwrite(r.Context(), author, location{Space: d.space, Path: d.path, Full: full}, tmp.Name(), true)
	if err != nil {
		return err
	}
	return s.tx(r.Context(), func(tx pgx.Tx) error {
		if cb.Status == 2 {
			_, err := tx.Exec(r.Context(), `DELETE FROM docs WHERE key = $1`, cb.Key)
			return err
		}
		_, err := tx.Exec(r.Context(), `UPDATE docs SET inode = $2, size = $3, mtime = $4 WHERE key = $1`,
			cb.Key, storage.Inode(info), info.Size(), info.ModTime().UnixNano())
		return err
	})
}

// anyMayEdit : au moins un des auteurs de l'enregistrement peut-il encore modifier ce document ?
// Sans auteur annoncé par OnlyOffice, on enregistre.
func (s *Server) anyMayEdit(ctx context.Context, users []string, d doc) (bool, error) {
	if len(users) == 0 {
		return true, nil
	}
	for _, name := range users {
		id, err := strconv.ParseInt(name, 10, 64)
		if err != nil {
			continue
		}
		var member bool
		if err := s.DB.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM members m JOIN users u ON u.id = m.user_id
			AND NOT u.disabled WHERE m.space_id = $1 AND m.user_id = $2 AND m.role <> 'viewer')`, d.space, id).
			Scan(&member); err != nil {
			return false, err
		}
		if member {
			return true, nil
		}
		shares, err := s.shares(ctx, `WHERE sh.space_id = $1 AND sh.can_write AND `+receivedBy("$2")+`
			AND EXISTS (SELECT 1 FROM users u WHERE u.id = $2 AND NOT u.disabled)`, d.space, id)
		if err != nil {
			return false, err
		}
		for _, sh := range shares {
			// Un document déplacé hors de FlowCloud n'est plus « actif » mais reste couvert.
			if sh.State != "suspended" && sh.State != "expired" && sh.State != "trashed" &&
				(d.path == sh.Path || strings.HasPrefix(d.path, sh.Path+"/")) {
				return true, nil
			}
		}
	}
	return false, nil
}

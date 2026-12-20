// Partages : avec un utilisateur, ou par lien public (toujours en lecture seule).
package api

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"net/http"
	"os"
	"path"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"flowcloud/internal/auth"
	"flowcloud/internal/storage"
)

type share struct {
	ID          int64      `json:"id"`
	SpaceID     int64      `json:"spaceId"`
	SpaceName   string     `json:"spaceName"`
	Path        string     `json:"path"`
	Dir         bool       `json:"dir"`
	CreatedBy   string     `json:"createdBy"`
	Target      string     `json:"target"` // vide = lien public
	Group       bool       `json:"group"`  // Target est un groupe
	Token       string     `json:"token"`
	HasPassword bool       `json:"hasPassword"`
	Expires     *time.Time `json:"expires"`
	CanWrite    bool       `json:"canWrite"`
	// État : "active", "expired", "trashed", "broken" (élément remplacé ou disparu)
	// ou "suspended" (son auteur n'a plus le droit de partager).
	State string `json:"state"`

	inode        int64
	passwordHash string
	trashed      bool
	authorOK     bool
	kind         string
	full         string // chemin disque, renseigné seulement si l'élément est le bon
}

const shareQuery = `SELECT sh.id, sh.space_id, sp.name, sh.path, sh.is_dir, c.username,
	coalesce(t.username, g.name, ''), sh.target_group IS NOT NULL, coalesce(sh.token, ''), sh.password_hash IS NOT NULL, sh.expires_at, sh.can_write,
	sh.inode, coalesce(sh.password_hash, ''), sh.trash_id IS NOT NULL,
	EXISTS (SELECT 1 FROM members m JOIN users a ON a.id = m.user_id AND NOT a.disabled
		WHERE m.space_id = sh.space_id AND m.user_id = sh.created_by AND m.role <> 'viewer'),
	sp.kind, sp.dir
	FROM shares sh
	JOIN spaces sp ON sp.id = sh.space_id
	JOIN users c ON c.id = sh.created_by
	LEFT JOIN users t ON t.id = sh.target_user
	LEFT JOIN groups g ON g.id = sh.target_group `

// receivedBy : condition « ce partage est destiné à l'utilisateur param », seul ou par un groupe.
func receivedBy(param string) string {
	return `(sh.target_user = ` + param + ` OR (sh.created_by <> ` + param + ` AND EXISTS (SELECT 1 FROM group_members gm
		WHERE gm.group_id = sh.target_group AND gm.user_id = ` + param + `)))`
}

// shares charge des partages et calcule leur état réel à partir du disque.
func (s *Server) shares(ctx context.Context, where string, args ...any) ([]share, error) {
	rows, err := s.DB.Query(ctx, shareQuery+where, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []share{}
	for rows.Next() {
		var sh share
		var kind, dir string
		if err := rows.Scan(&sh.ID, &sh.SpaceID, &sh.SpaceName, &sh.Path, &sh.Dir, &sh.CreatedBy, &sh.Target,
			&sh.Group, &sh.Token, &sh.HasPassword, &sh.Expires, &sh.CanWrite, &sh.inode, &sh.passwordHash, &sh.trashed,
			&sh.authorOK, &kind, &dir); err != nil {
			return nil, err
		}
		sh.kind = kind
		s.computeState(&sh, s.Store.SpaceRoot(kind, dir))
		out = append(out, sh)
	}
	return out, rows.Err()
}

func (s *Server) computeState(sh *share, root string) {
	switch {
	case sh.trashed:
		sh.State = "trashed"
		return
	case !sh.authorOK:
		sh.State = "suspended"
		return
	case sh.Expires != nil && time.Now().After(*sh.Expires):
		sh.State = "expired"
		return
	}
	sh.State = "broken"
	full, err := storage.Resolve(root, sh.Path)
	if err != nil {
		return
	}
	info, err := os.Lstat(full)
	if err != nil || info.IsDir() != sh.Dir || storage.Inode(info) != sh.inode {
		return
	}
	sh.State, sh.full = "active", full
}

func (s *Server) resolveShare(r *http.Request, u user, id, p string, write bool) (location, error) {
	var l location
	n, err := strconv.ParseInt(id, 10, 64)
	if err != nil {
		return l, errBadInput
	}
	list, err := s.shares(r.Context(), `WHERE sh.id = $1 AND `+receivedBy("$2"), n, u.ID)
	if err != nil {
		return l, err
	}
	if len(list) == 0 || list[0].State != "active" {
		return l, storage.ErrNotFound
	}
	sh := list[0]
	if write && !sh.CanWrite {
		return l, errForbidden
	}
	l = location{Space: sh.SpaceID, Path: path.Join(sh.Path, p), Role: "viewer", Via: true, Full: sh.full, Kind: sh.kind}
	if sh.CanWrite {
		l.Role = "editor"
	}
	if p != "" {
		if !sh.Dir {
			return l, storage.ErrNotFound
		}
		l.Full, err = storage.Resolve(sh.full, p)
	}
	return l, err
}

// markShared signale dans une liste les éléments qui ont un partage direct.
func (s *Server) markShared(r *http.Request, l location, entries []storage.Entry) error {
	rows, err := s.DB.Query(r.Context(), `SELECT path FROM shares WHERE space_id = $1 AND trash_id IS NULL`, l.Space)
	if err != nil {
		return err
	}
	paths, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return err
	}
	shared := map[string]bool{}
	for _, p := range paths {
		shared[p] = true
	}
	for i := range entries {
		entries[i].Shared = shared[path.Join(l.Path, entries[i].Name)]
	}
	return nil
}

func (s *Server) usernames(w http.ResponseWriter, r *http.Request, u user) error {
	rows, err := s.DB.Query(r.Context(), `SELECT username FROM users WHERE id <> $1 ORDER BY username`, u.ID)
	if err != nil {
		return err
	}
	names, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return err
	}
	return writeJSON(w, http.StatusOK, names)
}

// itemShares liste les partages qui exposent un élément : les siens et ceux des dossiers parents.
func (s *Server) itemShares(w http.ResponseWriter, r *http.Request, u user) error {
	sp, err := s.spaceFor(r, u, true)
	if err != nil {
		return err
	}
	p, err := storage.Clean(r.URL.Query().Get("path"))
	if err != nil || p == "" {
		return errBadInput
	}
	list, err := s.shares(r.Context(), `WHERE sh.space_id = $1 AND sh.trash_id IS NULL
		AND (sh.path = $2 OR starts_with($2, sh.path || '/')) ORDER BY length(sh.path), sh.created_at`, sp.ID, p)
	if err != nil {
		return err
	}
	// Seuls l'auteur et les gestionnaires voient le lien et peuvent le modifier.
	type view struct {
		share
		Inherited bool `json:"inherited"`
		Manage    bool `json:"manage"`
	}
	out := []view{}
	for _, sh := range list {
		v := view{share: sh, Inherited: sh.Path != p, Manage: sp.Role == "manager" || sh.CreatedBy == u.Username}
		if !v.Manage {
			v.Token = ""
		}
		out = append(out, v)
	}
	return writeJSON(w, http.StatusOK, out)
}

type shareSettings struct {
	CanWrite bool    `json:"canWrite"`
	Expires  string  `json:"expires"`  // AAAA-MM-JJ, vide = jamais
	Password *string `json:"password"` // absent = inchangé, vide = sans mot de passe
}

// expiry : le lien reste valable jusqu'à la fin du jour choisi.
func (in shareSettings) expiry() (*time.Time, error) {
	if in.Expires == "" {
		return nil, nil
	}
	d, err := time.ParseInLocation("2006-01-02", in.Expires, time.Local)
	if err != nil {
		return nil, errBadInput
	}
	d = d.AddDate(0, 0, 1)
	if d.Before(time.Now()) {
		return nil, fail(http.StatusBadRequest, "la date d'expiration est passée")
	}
	return &d, nil
}

func (in shareSettings) passwordHash() (*string, error) {
	if in.Password == nil || *in.Password == "" {
		return nil, nil
	}
	if len(*in.Password) < 6 || len(*in.Password) > 200 {
		return nil, fail(http.StatusBadRequest, "mot de passe du lien : 6 caractères minimum")
	}
	h := auth.HashPassword(*in.Password)
	return &h, nil
}

func (s *Server) createShare(w http.ResponseWriter, r *http.Request, u user) error {
	var in struct {
		shareSettings
		Path     string `json:"path"`
		Username string `json:"username"` // personne
		Group    string `json:"group"`    // ou groupe ; les deux vides = lien public
	}
	if err := readJSON(w, r, &in); err != nil {
		return err
	}
	s.tree.Lock()
	defer s.tree.Unlock()
	sp, err := s.spaceFor(r, u, true)
	if err != nil {
		return err
	}
	if sp.Kind == "photos" {
		return fail(http.StatusBadRequest, "les photos se partagent en créant une galerie")
	}
	p, err := storage.Clean(in.Path)
	if err != nil || p == "" {
		return errBadInput
	}
	full, err := storage.Resolve(s.Store.SpaceRoot(sp.Kind, sp.dir), p)
	if err != nil {
		return err
	}
	info, err := os.Lstat(full)
	if err != nil {
		return storage.ErrNotFound
	}
	expires, err := in.expiry()
	if err != nil {
		return err
	}
	var target, targetGroup *int64
	var token, hash *string
	label := in.Username
	if in.Group != "" {
		var id int64
		if err := s.DB.QueryRow(r.Context(), `SELECT id FROM groups WHERE name = $1`, in.Group).Scan(&id); err != nil {
			return err
		}
		var exists bool
		if err := s.DB.QueryRow(r.Context(), `SELECT EXISTS (SELECT 1 FROM shares WHERE space_id = $1 AND path = $2
			AND target_group = $3 AND trash_id IS NULL)`, sp.ID, p, id).Scan(&exists); err != nil {
			return err
		}
		if exists {
			return fail(http.StatusConflict, "déjà partagé avec ce groupe")
		}
		targetGroup, label = &id, "le groupe "+in.Group
	} else if in.Username == "" {
		if in.CanWrite {
			return fail(http.StatusBadRequest, "un lien public est toujours en lecture seule")
		}
		t, _ := auth.NewToken()
		token = &t
		if hash, err = in.passwordHash(); err != nil {
			return err
		}
	} else {
		var id int64
		if err := s.DB.QueryRow(r.Context(), `SELECT id FROM users WHERE username = $1`, in.Username).Scan(&id); err != nil {
			return err
		}
		if id == u.ID {
			return errBadInput
		}
		var exists bool
		if err := s.DB.QueryRow(r.Context(), `SELECT EXISTS (SELECT 1 FROM shares WHERE space_id = $1 AND path = $2
			AND target_user = $3 AND trash_id IS NULL)`, sp.ID, p, id).Scan(&exists); err != nil {
			return err
		}
		if exists {
			return fail(http.StatusConflict, "déjà partagé avec cette personne")
		}
		target = &id
	}
	if _, err := s.DB.Exec(r.Context(), `INSERT INTO shares
		(space_id, path, is_dir, inode, created_by, target_user, token, password_hash, expires_at, can_write, target_group)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)`,
		sp.ID, p, info.IsDir(), storage.Inode(info), u.ID, target, token, hash, expires, in.CanWrite, targetGroup); err != nil {
		return err
	}
	if label == "" {
		label = "un lien public"
	}
	s.record(r.Context(), sp.ID, p, u.ID, "shared", label)
	w.WriteHeader(http.StatusCreated)
	return nil
}

// manageable charge un partage que l'utilisateur peut modifier : le sien tant qu'il est membre
// de l'espace, ou n'importe lequel s'il gère l'espace.
const manageableSQL = `EXISTS (SELECT 1 FROM members m WHERE m.space_id = sh.space_id AND m.user_id = $1
	AND (m.role = 'manager' OR sh.created_by = $1))`

func (s *Server) manageable(r *http.Request, u user) (share, error) {
	id, err := pathID(r, "id")
	if err != nil {
		return share{}, err
	}
	list, err := s.shares(r.Context(), `WHERE sh.id = $2 AND `+manageableSQL, u.ID, id)
	if err != nil {
		return share{}, err
	}
	if len(list) == 0 {
		return share{}, storage.ErrNotFound
	}
	return list[0], nil
}

func (s *Server) myShares(w http.ResponseWriter, r *http.Request, u user) error {
	list, err := s.shares(r.Context(), `WHERE `+manageableSQL+` ORDER BY sp.name, sh.path, sh.created_at`, u.ID)
	if err != nil {
		return err
	}
	return writeJSON(w, http.StatusOK, list)
}

func (s *Server) sharedWithMe(w http.ResponseWriter, r *http.Request, u user) error {
	list, err := s.shares(r.Context(), `WHERE `+receivedBy("$1")+` ORDER BY sh.created_at DESC`, u.ID)
	if err != nil {
		return err
	}
	// Le destinataire ne voit que le nom de l'élément, pas son emplacement chez l'auteur.
	type received struct {
		ID       int64  `json:"id"`
		Name     string `json:"name"`
		Dir      bool   `json:"dir"`
		From     string `json:"from"`
		CanWrite bool   `json:"canWrite"`
	}
	out := []received{}
	for _, sh := range list {
		if sh.State == "active" {
			out = append(out, received{sh.ID, path.Base(sh.Path), sh.Dir, sh.CreatedBy, sh.CanWrite})
		}
	}
	return writeJSON(w, http.StatusOK, out)
}

func (s *Server) updateShare(w http.ResponseWriter, r *http.Request, u user) error {
	var in shareSettings
	if err := readJSON(w, r, &in); err != nil {
		return err
	}
	sh, err := s.manageable(r, u)
	if err != nil {
		return err
	}
	if sh.Target == "" && in.CanWrite {
		return fail(http.StatusBadRequest, "un lien public est toujours en lecture seule")
	}
	expires, err := in.expiry()
	// Laisser telle quelle une date déjà passée ne doit pas bloquer les autres réglages.
	if err != nil && sh.Expires != nil && in.Expires == sh.Expires.Local().AddDate(0, 0, -1).Format("2006-01-02") {
		expires, err = sh.Expires, nil
	}
	if err != nil {
		return err
	}
	hash, err := in.passwordHash()
	if err != nil {
		return err
	}
	keep := sh.Target != "" || in.Password == nil
	if _, err := s.DB.Exec(r.Context(), `UPDATE shares SET can_write = $2, expires_at = $3,
		password_hash = CASE WHEN $4 THEN password_hash ELSE $5 END WHERE id = $1`,
		sh.ID, in.CanWrite, expires, keep, hash); err != nil {
		return err
	}
	s.record(r.Context(), sh.SpaceID, sh.Path, u.ID, "share-updated", sh.Target)
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func (s *Server) deleteShare(w http.ResponseWriter, r *http.Request, u user) error {
	sh, err := s.manageable(r, u)
	if err != nil {
		return err
	}
	if _, err := s.DB.Exec(r.Context(), `DELETE FROM shares WHERE id = $1`, sh.ID); err != nil {
		return err
	}
	s.record(r.Context(), sh.SpaceID, sh.Path, u.ID, "unshared", sh.Target)
	w.WriteHeader(http.StatusNoContent)
	return nil
}

// reactivateShare accepte le fichier actuellement présent au chemin d'un partage rompu
// (restauration de sauvegarde, fichier remplacé hors de l'application).
func (s *Server) reactivateShare(w http.ResponseWriter, r *http.Request, u user) error {
	sh, err := s.manageable(r, u)
	if err != nil {
		return err
	}
	if sh.State != "broken" {
		return errBadInput
	}
	var kind, dir string
	if err := s.DB.QueryRow(r.Context(), `SELECT kind, dir FROM spaces WHERE id = $1`, sh.SpaceID).Scan(&kind, &dir); err != nil {
		return err
	}
	full, err := storage.Resolve(s.Store.SpaceRoot(kind, dir), sh.Path)
	if err != nil {
		return err
	}
	info, err := os.Lstat(full)
	if err != nil || info.IsDir() != sh.Dir {
		return storage.ErrNotFound
	}
	if _, err := s.DB.Exec(r.Context(), `UPDATE shares SET inode = $2 WHERE id = $1`, sh.ID, storage.Inode(info)); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

// --- Accès anonyme par lien ---

func (s *Server) link(r *http.Request) (share, error) {
	list, err := s.shares(r.Context(), `WHERE sh.token = $1`, r.PathValue("token"))
	if err != nil {
		return share{}, err
	}
	if len(list) == 0 || list[0].State != "active" {
		return share{}, fail(http.StatusNotFound, "ce lien n'existe pas ou n'est plus valable")
	}
	return list[0], nil
}

// proof est la valeur du cookie prouvant qu'on a donné le mot de passe actuel du lien.
func (s *Server) proof(sh share) string {
	s.secretKey.Do(func() {
		s.secret = make([]byte, 32)
		rand.Read(s.secret)
	})
	m := hmac.New(sha256.New, s.secret)
	m.Write([]byte(sh.Token + "\x00" + sh.passwordHash))
	return base64.RawURLEncoding.EncodeToString(m.Sum(nil))
}

func (s *Server) unlocked(r *http.Request, sh share) bool {
	if !sh.HasPassword {
		return true
	}
	c, err := r.Cookie("flowcloud_link_" + strconv.FormatInt(sh.ID, 10))
	return err == nil && hmac.Equal([]byte(c.Value), []byte(s.proof(sh)))
}

func (s *Server) publicInfo(w http.ResponseWriter, r *http.Request) error {
	sh, err := s.link(r)
	if err != nil {
		return err
	}
	if !s.unlocked(r, sh) {
		return writeJSON(w, http.StatusOK, map[string]any{"locked": true})
	}
	return writeJSON(w, http.StatusOK, map[string]any{"locked": false, "name": path.Base(sh.Path), "dir": sh.Dir, "from": sh.CreatedBy})
}

func (s *Server) publicUnlock(w http.ResponseWriter, r *http.Request) error {
	var in struct{ Password string }
	if err := readJSON(w, r, &in); err != nil {
		return err
	}
	sh, err := s.link(r)
	if err != nil {
		return err
	}
	key := clientIP(r) + "|lien|" + sh.Token
	if s.logins.recent(key) >= 10 {
		return fail(http.StatusTooManyRequests, "trop de tentatives, réessayez dans 15 minutes")
	}
	if !sh.HasPassword || !auth.CheckPassword(sh.passwordHash, in.Password) {
		s.logins.add(key)
		return fail(http.StatusUnauthorized, "mot de passe incorrect")
	}
	http.SetCookie(w, &http.Cookie{Name: "flowcloud_link_" + strconv.FormatInt(sh.ID, 10), Value: s.proof(sh),
		Path: "/api/public/" + sh.Token, HttpOnly: true, Secure: s.secure(r), SameSite: http.SameSiteLaxMode})
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func (s *Server) publicPath(r *http.Request) (string, error) {
	sh, err := s.link(r)
	if err != nil {
		return "", err
	}
	if !s.unlocked(r, sh) {
		return "", fail(http.StatusUnauthorized, "mot de passe requis")
	}
	p, err := storage.Clean(r.URL.Query().Get("path"))
	if err != nil || strings.HasPrefix(p, "/") {
		return "", storage.ErrBadPath
	}
	if p == "" {
		return sh.full, nil
	}
	if !sh.Dir {
		return "", storage.ErrNotFound
	}
	return storage.Resolve(sh.full, p)
}

func (s *Server) publicFiles(w http.ResponseWriter, r *http.Request) error {
	full, err := s.publicPath(r)
	if err != nil {
		return err
	}
	entries, err := storage.List(full)
	if err != nil {
		return err
	}
	return writeJSON(w, http.StatusOK, entries)
}

func (s *Server) publicContent(w http.ResponseWriter, r *http.Request) error {
	full, err := s.publicPath(r)
	if err != nil {
		return err
	}
	return serveFile(w, r, full)
}

package api

import (
	"context"
	"errors"
	"net/http"
	"os"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"

	"flowcloud/internal/auth"
	"flowcloud/internal/storage"
)

const (
	cookieName = "flowcloud_session"
	sessionTTL = 30 * 24 * time.Hour
)

var notInHandle = regexp.MustCompile(`[^a-z0-9._-]+`)

type credentials struct {
	Email    string `json:"email"`
	Name     string `json:"name"`
	Password string `json:"password"`
	Admin    bool   `json:"admin"`
	// Turnstile : jeton de la vérification anti-robot, quand elle est active.
	Turnstile string `json:"turnstile"`
}

// limiter bloque une adresse après trop d'échecs de connexion.
type limiter struct {
	mu    sync.Mutex
	fails map[string][]time.Time
}

func (l *limiter) recent(key string) int {
	l.mu.Lock()
	defer l.mu.Unlock()
	kept := l.fails[key][:0]
	for _, t := range l.fails[key] {
		if time.Since(t) < 15*time.Minute {
			kept = append(kept, t)
		}
	}
	if l.fails == nil {
		l.fails = map[string][]time.Time{}
	}
	if len(kept) == 0 {
		delete(l.fails, key) // ne pas retenir chaque nom jamais essayé
	} else {
		l.fails[key] = kept
	}
	return len(kept)
}

func (l *limiter) add(key string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.fails == nil {
		l.fails = map[string][]time.Time{}
	}
	l.fails[key] = append(l.fails[key], time.Now())
}

func (s *Server) currentUser(r *http.Request) (user, error) {
	var u user
	c, err := r.Cookie(cookieName)
	if err == nil {
		err = s.DB.QueryRow(r.Context(), `SELECT u.id, u.username, u.is_admin FROM sessions s
			JOIN users u ON u.id = s.user_id WHERE s.token_hash = $1 AND s.expires_at > now() AND NOT u.disabled`,
			auth.HashToken(c.Value)).Scan(&u.ID, &u.Username, &u.Admin)
	}
	if err != nil {
		return u, fail(http.StatusUnauthorized, "non connecté")
	}
	return u, nil
}

func (s *Server) startSession(w http.ResponseWriter, r *http.Request, userID int64) error {
	ctx := r.Context()
	token, hash := auth.NewToken()
	if _, err := s.DB.Exec(ctx, `DELETE FROM sessions WHERE expires_at < now()`); err != nil {
		return err
	}
	if _, err := s.DB.Exec(ctx, `INSERT INTO sessions VALUES ($1, $2, $3)`, hash, userID, time.Now().Add(sessionTTL)); err != nil {
		return err
	}
	http.SetCookie(w, &http.Cookie{Name: cookieName, Value: token, Path: "/", HttpOnly: true,
		Secure: s.secure(r), SameSite: http.SameSiteLaxMode, MaxAge: int(sessionTTL.Seconds())})
	return nil
}

func (s *Server) status(w http.ResponseWriter, r *http.Request) error {
	var configured bool
	if err := s.DB.QueryRow(r.Context(), `SELECT EXISTS (SELECT 1 FROM users)`).Scan(&configured); err != nil {
		return err
	}
	photos, officeOn, contentOn, err := s.choices(r.Context())
	if err != nil {
		return err
	}
	// Un module n'apparaît que s'il est activé et que son service répond.
	out := map[string]any{"configured": configured, "user": nil,
		"office":  officeOn && s.officeState() == stateOK,
		"photos":  photos && s.photosState() == stateOK,
		"content": contentOn && s.contentState(r.Context()) != stateUnconfigured,
		"webdav":  s.webdavOn(r.Context()),
		"draw":    s.drawOn(r.Context()),
		"ai":      s.aiState(r.Context()) == stateOK && s.aiOn(r.Context())}
	if site, _, on := s.turnstile(r.Context()); on {
		out["turnstile"] = site
	}
	if u, err := s.currentUser(r); err == nil {
		var theme, language string
		if err := s.DB.QueryRow(r.Context(), `SELECT theme, language FROM users WHERE id = $1`, u.ID).Scan(&theme, &language); err != nil {
			return err
		}
		out["user"] = map[string]any{"id": u.ID, "username": u.Username, "admin": u.Admin, "theme": theme, "language": language}
	}
	return writeJSON(w, http.StatusOK, out)
}

// newHandle tire de l'adresse un identifiant interne, unique et définitif : il nomme les dossiers
// sur le disque. On se connecte avec l'adresse, qui peut changer.
func newHandle(ctx context.Context, tx pgx.Tx, email string) (string, error) {
	local, _, _ := strings.Cut(strings.ToLower(email), "@")
	base := strings.TrimLeft(notInHandle.ReplaceAllString(local, ""), "._-")
	base = base[:min(len(base), 28)]
	if base == "" {
		base = "compte"
	}
	handle := base
	for n := 2; ; n++ {
		var taken bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM users WHERE username = $1)`, handle).Scan(&taken); err != nil || !taken {
			return handle, err
		}
		handle = base + "-" + strconv.Itoa(n)
	}
}

// addUser crée le compte, son espace personnel et le dossier correspondant.
func (s *Server) addUser(ctx context.Context, tx pgx.Tx, c credentials) (int64, error) {
	p := profile{Name: c.Name, Email: c.Email}
	if err := p.check(); err != nil {
		return 0, err
	}
	if p.Email == "" {
		return 0, fail(http.StatusBadRequest, "adresse e-mail obligatoire")
	}
	if len(c.Password) < 10 || len(c.Password) > 200 {
		return 0, fail(http.StatusBadRequest, "mot de passe : 10 caractères minimum")
	}
	var id, spaceID int64
	handle, err := newHandle(ctx, tx, p.Email)
	if err != nil {
		return 0, err
	}
	err = tx.QueryRow(ctx, `INSERT INTO users (username, email, display_name, password_hash, is_admin)
		VALUES ($1, $2, $3, $4, $5) RETURNING id`,
		handle, p.Email, p.Name, auth.HashPassword(c.Password), c.Admin).Scan(&id)
	if err != nil {
		return 0, err
	}
	err = tx.QueryRow(ctx, `INSERT INTO spaces (kind, name, dir, owner_id) VALUES ('files', 'Mes fichiers', $1, $2) RETURNING id`,
		handle, id).Scan(&spaceID)
	if err != nil {
		return 0, err
	}
	if _, err := tx.Exec(ctx, `INSERT INTO members VALUES ($1, $2, 'manager')`, spaceID, id); err != nil {
		return 0, err
	}
	if !s.photosOn(ctx) {
		return id, os.MkdirAll(s.Store.SpaceRoot("files", handle), 0o750)
	}
	err = tx.QueryRow(ctx, `INSERT INTO spaces (kind, name, dir, owner_id) VALUES ('photos', 'Mes photos', $1, $2) RETURNING id`,
		handle, id).Scan(&spaceID)
	if err != nil {
		return 0, err
	}
	if _, err := tx.Exec(ctx, `INSERT INTO members VALUES ($1, $2, 'manager')`, spaceID, id); err != nil {
		return 0, err
	}
	return id, errors.Join(os.MkdirAll(s.Store.SpaceRoot("files", handle), 0o750),
		os.MkdirAll(s.Store.SpaceRoot("photos", handle), 0o750))
}

// setup crée le premier administrateur, une seule fois, à la première ouverture. Tant qu'il
// n'existe pas, quiconque atteint l'instance peut le créer (choix de simplicité, documenté).
func (s *Server) setup(w http.ResponseWriter, r *http.Request) error {
	var c credentials
	if err := readJSON(w, r, &c); err != nil {
		return err
	}
	c.Admin = true
	var id int64
	err := s.tx(r.Context(), func(tx pgx.Tx) error {
		if _, err := tx.Exec(r.Context(), `LOCK TABLE users IN EXCLUSIVE MODE`); err != nil {
			return err
		}
		var exists bool
		if err := tx.QueryRow(r.Context(), `SELECT EXISTS (SELECT 1 FROM users)`).Scan(&exists); err != nil {
			return err
		}
		if exists {
			return errForbidden
		}
		var err error
		id, err = s.addUser(r.Context(), tx, c)
		return err
	})
	if err != nil {
		return err
	}
	if err := s.startSession(w, r, id); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

var unknownHash = sync.OnceValue(func() string { return auth.HashPassword("compte inconnu") })

func (s *Server) login(w http.ResponseWriter, r *http.Request) error {
	var c credentials
	if err := readJSON(w, r, &c); err != nil {
		return err
	}
	login := strings.ToLower(strings.TrimSpace(c.Email))
	key := clientIP(r) + "|" + login
	if s.logins.recent(key) >= 10 {
		return fail(http.StatusTooManyRequests, "trop de tentatives, réessayez dans 15 minutes")
	}
	if err := s.checkTurnstile(r, c.Turnstile); err != nil {
		return err
	}
	var id int64
	var hash string
	// Un compte créé avant l'adresse obligatoire garde son ancien nom tant qu'il n'en a pas.
	err := s.DB.QueryRow(r.Context(), `SELECT id, password_hash FROM users
		WHERE (lower(email) = $1 OR (email = '' AND username = $1)) AND NOT disabled`, login).Scan(&id, &hash)
	if err != nil {
		hash = unknownHash() // même durée de réponse que le compte existe ou non
	}
	if !auth.CheckPassword(hash, c.Password) || err != nil {
		s.logins.add(key)
		return fail(http.StatusUnauthorized, "identifiants incorrects")
	}
	if err := s.startSession(w, r, id); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func (s *Server) logout(w http.ResponseWriter, r *http.Request) error {
	if c, err := r.Cookie(cookieName); err == nil {
		if _, err := s.DB.Exec(r.Context(), `DELETE FROM sessions WHERE token_hash = $1`, auth.HashToken(c.Value)); err != nil {
			return err
		}
	}
	http.SetCookie(w, &http.Cookie{Name: cookieName, Path: "/", HttpOnly: true,
		Secure: s.secure(r), SameSite: http.SameSiteLaxMode, MaxAge: -1})
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func (s *Server) listUsers(w http.ResponseWriter, r *http.Request, _ user) error {
	rows, err := s.DB.Query(r.Context(), `SELECT id, username, is_admin, disabled, display_name, email, quota, avatar, 0::bigint
		FROM users ORDER BY username`)
	if err != nil {
		return err
	}
	type account struct {
		ID       int64  `json:"id"`
		Username string `json:"username"`
		Admin    bool   `json:"admin"`
		Disabled bool   `json:"disabled"`
		Name     string `json:"name"`
		Email    string `json:"email"`
		Quota    int64  `json:"quota"`
		Avatar   int64  `json:"avatar"`
		Used     int64  `json:"used"`
	}
	users, err := pgx.CollectRows(rows, pgx.RowToStructByPos[account])
	if err != nil {
		return err
	}
	for i := range users {
		if users[i].Used, err = s.usage(r.Context(), users[i].ID); err != nil {
			return err
		}
	}
	return writeJSON(w, http.StatusOK, users)
}

func (s *Server) createUser(w http.ResponseWriter, r *http.Request, _ user) error {
	var c credentials
	if err := readJSON(w, r, &c); err != nil {
		return err
	}
	err := s.tx(r.Context(), func(tx pgx.Tx) error {
		_, err := s.addUser(r.Context(), tx, c)
		return err
	})
	if err != nil {
		return err
	}
	w.WriteHeader(http.StatusCreated)
	return nil
}

type space struct {
	ID       int64  `json:"id"`
	Kind     string `json:"kind"`
	Name     string `json:"name"`
	Personal bool   `json:"personal"`
	Gallery  bool   `json:"gallery"`
	Owner    string `json:"owner"` // auteur d'une galerie
	Role     string `json:"role"`
	dir      string
}

// spaceFor charge l'espace de la requête si l'utilisateur en est membre avec un rôle suffisant.
// Être administrateur ne donne pas accès aux fichiers des autres.
func (s *Server) spaceFor(r *http.Request, u user, write bool) (space, error) {
	var sp space
	id, err := pathID(r, "space")
	if err != nil {
		return sp, err
	}
	err = s.DB.QueryRow(r.Context(), `SELECT s.id, s.kind, s.name, s.owner_id IS NOT NULL AND NOT s.gallery, m.role, s.dir
		FROM spaces s JOIN members m ON m.space_id = s.id AND m.user_id = $2 WHERE s.id = $1`, id, u.ID).
		Scan(&sp.ID, &sp.Kind, &sp.Name, &sp.Personal, &sp.Role, &sp.dir)
	if err != nil {
		return sp, err
	}
	if sp.Kind == "photos" && !s.photosOn(r.Context()) {
		return sp, storage.ErrNotFound
	}
	if write && sp.Role == "viewer" {
		return sp, errForbidden
	}
	return sp, nil
}

func (s *Server) listSpaces(w http.ResponseWriter, r *http.Request, u user) error {
	rows, err := s.DB.Query(r.Context(), `SELECT s.id, s.kind, s.name, s.owner_id IS NOT NULL AND NOT s.gallery, s.gallery,
		CASE WHEN s.gallery THEN o.username ELSE '' END, m.role
		FROM spaces s JOIN members m ON m.space_id = s.id AND m.user_id = $1
		LEFT JOIN users o ON o.id = s.owner_id WHERE NOT ($2 AND s.kind = 'photos')
		ORDER BY s.gallery, lower(s.name)`, u.ID, !s.photosOn(r.Context()))
	if err != nil {
		return err
	}
	defer rows.Close()
	out := []space{}
	for rows.Next() {
		var sp space
		if err := rows.Scan(&sp.ID, &sp.Kind, &sp.Name, &sp.Personal, &sp.Gallery, &sp.Owner, &sp.Role); err != nil {
			return err
		}
		out = append(out, sp)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	return writeJSON(w, http.StatusOK, out)
}

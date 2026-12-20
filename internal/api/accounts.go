package api

import (
	"context"
	"errors"
	"net/http"
	"os"
	"regexp"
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

var usernameRe = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]{1,31}$`)

type credentials struct {
	Username string `json:"username"`
	Password string `json:"password"`
	Admin    bool   `json:"admin"`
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
	l.fails[key] = kept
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
			JOIN users u ON u.id = s.user_id WHERE s.token_hash = $1 AND s.expires_at > now()`,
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
	out := map[string]any{"configured": configured, "user": nil, "office": s.Office.Enabled(), "canSetup": direct(r)}
	if u, err := s.currentUser(r); err == nil {
		out["user"] = u
	}
	return writeJSON(w, http.StatusOK, out)
}

// addUser crée le compte, son espace personnel et le dossier correspondant.
func (s *Server) addUser(ctx context.Context, tx pgx.Tx, c credentials) (int64, error) {
	if !usernameRe.MatchString(c.Username) {
		return 0, fail(http.StatusBadRequest, "nom d'utilisateur : 2 à 32 caractères (a-z, 0-9, . _ -)")
	}
	if len(c.Password) < 10 || len(c.Password) > 200 {
		return 0, fail(http.StatusBadRequest, "mot de passe : 10 caractères minimum")
	}
	var id, spaceID int64
	err := tx.QueryRow(ctx, `INSERT INTO users (username, password_hash, is_admin) VALUES ($1, $2, $3) RETURNING id`,
		c.Username, auth.HashPassword(c.Password), c.Admin).Scan(&id)
	if err != nil {
		return 0, err
	}
	err = tx.QueryRow(ctx, `INSERT INTO spaces (kind, name, dir, owner_id) VALUES ('files', 'Mes fichiers', $1, $2) RETURNING id`,
		c.Username, id).Scan(&spaceID)
	if err != nil {
		return 0, err
	}
	if _, err := tx.Exec(ctx, `INSERT INTO members VALUES ($1, $2, 'manager')`, spaceID, id); err != nil {
		return 0, err
	}
	err = tx.QueryRow(ctx, `INSERT INTO spaces (kind, name, dir, owner_id) VALUES ('photos', 'Mes photos', $1, $2) RETURNING id`,
		c.Username, id).Scan(&spaceID)
	if err != nil {
		return 0, err
	}
	if _, err := tx.Exec(ctx, `INSERT INTO members VALUES ($1, $2, 'manager')`, spaceID, id); err != nil {
		return 0, err
	}
	return id, errors.Join(os.MkdirAll(s.Store.SpaceRoot("files", c.Username), 0o750),
		os.MkdirAll(s.Store.SpaceRoot("photos", c.Username), 0o750))
}

// setup crée le premier administrateur, une seule fois, et seulement depuis le serveur :
// une instance neuve exposée sur Internet ne peut pas être prise par le premier venu.
func (s *Server) setup(w http.ResponseWriter, r *http.Request) error {
	if !direct(r) {
		return fail(http.StatusForbidden, "créez le premier compte depuis le serveur, via http://localhost")
	}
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

func (s *Server) login(w http.ResponseWriter, r *http.Request) error {
	var c credentials
	if err := readJSON(w, r, &c); err != nil {
		return err
	}
	key := clientIP(r) + "|" + strings.ToLower(c.Username)
	if s.logins.recent(key) >= 10 {
		return fail(http.StatusTooManyRequests, "trop de tentatives, réessayez dans 15 minutes")
	}
	var id int64
	var hash string
	err := s.DB.QueryRow(r.Context(), `SELECT id, password_hash FROM users WHERE username = $1`,
		strings.ToLower(c.Username)).Scan(&id, &hash)
	if err != nil || !auth.CheckPassword(hash, c.Password) {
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
	http.SetCookie(w, &http.Cookie{Name: cookieName, Path: "/", MaxAge: -1})
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func (s *Server) listUsers(w http.ResponseWriter, r *http.Request, _ user) error {
	rows, err := s.DB.Query(r.Context(), `SELECT id, username, is_admin FROM users ORDER BY username`)
	if err != nil {
		return err
	}
	users, err := pgx.CollectRows(rows, pgx.RowToStructByPos[user])
	if err != nil {
		return err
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
	err = s.DB.QueryRow(r.Context(), `SELECT s.id, s.kind, s.name, s.owner_id IS NOT NULL, m.role, s.dir
		FROM spaces s JOIN members m ON m.space_id = s.id AND m.user_id = $2 WHERE s.id = $1`, id, u.ID).
		Scan(&sp.ID, &sp.Kind, &sp.Name, &sp.Personal, &sp.Role, &sp.dir)
	if err != nil {
		return sp, err
	}
	if write && sp.Role == "viewer" {
		return sp, errForbidden
	}
	return sp, nil
}

func (s *Server) listSpaces(w http.ResponseWriter, r *http.Request, u user) error {
	rows, err := s.DB.Query(r.Context(), `SELECT s.id, s.kind, s.name, s.owner_id IS NOT NULL, m.role
		FROM spaces s JOIN members m ON m.space_id = s.id AND m.user_id = $1
		ORDER BY (s.owner_id IS NULL), lower(s.name)`, u.ID)
	if err != nil {
		return err
	}
	defer rows.Close()
	out := []space{}
	for rows.Next() {
		var sp space
		if err := rows.Scan(&sp.ID, &sp.Kind, &sp.Name, &sp.Personal, &sp.Role); err != nil {
			return err
		}
		out = append(out, sp)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	return writeJSON(w, http.StatusOK, out)
}

func (s *Server) createSpace(w http.ResponseWriter, r *http.Request, u user) error {
	var in struct{ Name, Kind string }
	if err := readJSON(w, r, &in); err != nil {
		return err
	}
	in.Name = strings.TrimSpace(in.Name)
	if !storage.ValidName(in.Name) || strings.HasPrefix(in.Name, ".") || (in.Kind != "files" && in.Kind != "photos") {
		return errBadInput
	}
	// Le dossier porte le nom de l'espace ; le préfixe évite de heurter un nom d'utilisateur.
	dir := "Équipe - " + in.Name
	err := s.tx(r.Context(), func(tx pgx.Tx) error {
		var id int64
		if err := tx.QueryRow(r.Context(), `INSERT INTO spaces (kind, name, dir) VALUES ($1, $2, $3) RETURNING id`,
			in.Kind, in.Name, dir).Scan(&id); err != nil {
			return err
		}
		if _, err := tx.Exec(r.Context(), `INSERT INTO members VALUES ($1, $2, 'manager')`, id, u.ID); err != nil {
			return err
		}
		return os.MkdirAll(s.Store.SpaceRoot(in.Kind, dir), 0o750)
	})
	if err != nil {
		return err
	}
	w.WriteHeader(http.StatusCreated)
	return nil
}

type member struct {
	Username string `json:"username"`
	Role     string `json:"role"`
}

func (s *Server) listMembers(w http.ResponseWriter, r *http.Request, u user) error {
	sp, err := s.spaceFor(r, u, false)
	if err != nil {
		return err
	}
	rows, err := s.DB.Query(r.Context(), `SELECT u.username, m.role FROM members m
		JOIN users u ON u.id = m.user_id WHERE m.space_id = $1 ORDER BY u.username`, sp.ID)
	if err != nil {
		return err
	}
	out, err := pgx.CollectRows(rows, pgx.RowToStructByPos[member])
	if err != nil {
		return err
	}
	return writeJSON(w, http.StatusOK, out)
}

// setMember ajoute, modifie ou (rôle vide) retire un membre.
func (s *Server) setMember(w http.ResponseWriter, r *http.Request, u user) error {
	sp, err := s.spaceFor(r, u, false)
	if err != nil {
		return err
	}
	if sp.Role != "manager" || sp.Personal {
		return errForbidden
	}
	var in member
	if err := readJSON(w, r, &in); err != nil {
		return err
	}
	err = s.tx(r.Context(), func(tx pgx.Tx) error {
		ctx := r.Context()
		if _, err := tx.Exec(ctx, `SELECT 1 FROM spaces WHERE id = $1 FOR UPDATE`, sp.ID); err != nil {
			return err
		}
		var id int64
		if err := tx.QueryRow(ctx, `SELECT id FROM users WHERE username = $1`, in.Username).Scan(&id); err != nil {
			return err
		}
		switch in.Role {
		case "":
			_, err = tx.Exec(ctx, `DELETE FROM members WHERE space_id = $1 AND user_id = $2`, sp.ID, id)
		case "viewer", "editor", "manager":
			_, err = tx.Exec(ctx, `INSERT INTO members VALUES ($1, $2, $3)
				ON CONFLICT (space_id, user_id) DO UPDATE SET role = $3`, sp.ID, id, in.Role)
		default:
			return errBadInput
		}
		if err != nil {
			return err
		}
		var managed bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM members WHERE space_id = $1 AND role = 'manager')`,
			sp.ID).Scan(&managed); err != nil {
			return err
		}
		if !managed {
			return fail(http.StatusConflict, "il faut garder au moins un gestionnaire")
		}
		return nil
	})
	if err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

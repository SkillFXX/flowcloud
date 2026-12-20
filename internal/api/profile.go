// Profil de l'utilisateur, préférences, photo et annuaire.
package api

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/jpeg"
	_ "image/png" // format accepté
	"io"
	"io/fs"
	"net/http"
	"net/mail"
	"os"
	"regexp"
	"strings"
	"time"
	"unicode"

	"github.com/jackc/pgx/v5"

	"flowcloud/internal/auth"
	"flowcloud/internal/storage"
)

const maxAvatarSide = 1024

type person struct {
	Username string `json:"username"`
	Name     string `json:"name"`   // nom affiché, à défaut l'identifiant interne
	Avatar   int64  `json:"avatar"` // version de la photo, 0 = aucune
}

// people : l'annuaire des comptes actifs, pour afficher les noms et chercher avec qui partager.
func (s *Server) people(w http.ResponseWriter, r *http.Request, _ user) error {
	rows, err := s.DB.Query(r.Context(), `SELECT username, coalesce(nullif(display_name, ''), username), avatar
		FROM users WHERE NOT disabled ORDER BY 2`)
	if err != nil {
		return err
	}
	out, err := pgx.CollectRows(rows, pgx.RowToStructByPos[person])
	if err != nil {
		return err
	}
	return writeJSON(w, http.StatusOK, out)
}

func (s *Server) displayName(ctx context.Context, username string) string {
	name := username
	s.DB.QueryRow(ctx, `SELECT coalesce(nullif(display_name, ''), username) FROM users WHERE username = $1`, username).Scan(&name)
	return name
}

type profile struct {
	Name  string `json:"name"`
	Email string `json:"email"`
}

func (p *profile) check() error {
	p.Name, p.Email = strings.TrimSpace(p.Name), strings.TrimSpace(p.Email)
	if len(p.Name) > 80 || strings.ContainsFunc(p.Name, unicode.IsControl) {
		return fail(http.StatusBadRequest, "nom d'affichage : 80 caractères maximum")
	}
	if p.Email != "" {
		if a, err := mail.ParseAddress(p.Email); err != nil || a.Address != p.Email || len(p.Email) > 200 {
			return fail(http.StatusBadRequest, "adresse e-mail invalide")
		}
	}
	return nil
}

func (s *Server) getProfile(w http.ResponseWriter, r *http.Request, u user) error {
	var out struct {
		profile
		Created time.Time `json:"created"`
		Avatar  int64     `json:"avatar"`
		Quota   int64     `json:"quota"`
		Used    int64     `json:"used"`
		Groups  []string  `json:"groups"`
	}
	if err := s.DB.QueryRow(r.Context(), `SELECT display_name, email, created_at, avatar, quota,
		ARRAY(SELECT g.name FROM groups g JOIN group_members m ON m.group_id = g.id WHERE m.user_id = users.id ORDER BY 1)
		FROM users WHERE id = $1`, u.ID).
		Scan(&out.Name, &out.Email, &out.Created, &out.Avatar, &out.Quota, &out.Groups); err != nil {
		return err
	}
	var err error
	if out.Used, err = s.usage(r.Context(), u.ID); err != nil {
		return err
	}
	return writeJSON(w, http.StatusOK, out)
}

func (s *Server) setProfile(w http.ResponseWriter, r *http.Request, u user) error {
	var in struct {
		profile
		Password string // demandé pour changer l'adresse, qui sert à se connecter
	}
	if err := readJSON(w, r, &in); err != nil {
		return err
	}
	p := in.profile
	if err := p.check(); err != nil {
		return err
	}
	var email, hash string
	if err := s.DB.QueryRow(r.Context(), `SELECT email, password_hash FROM users WHERE id = $1`, u.ID).Scan(&email, &hash); err != nil {
		return err
	}
	if p.Email != email {
		if p.Email == "" {
			return fail(http.StatusBadRequest, "adresse e-mail obligatoire")
		}
		key := clientIP(r) + "|" + u.Username
		if s.logins.recent(key) >= 10 {
			return fail(http.StatusTooManyRequests, "trop de tentatives, réessayez dans 15 minutes")
		}
		if !auth.CheckPassword(hash, in.Password) {
			s.logins.add(key)
			return fail(http.StatusBadRequest, "mot de passe actuel incorrect")
		}
	}
	if _, err := s.DB.Exec(r.Context(), `UPDATE users SET display_name = $2, email = $3 WHERE id = $1`, u.ID, p.Name, p.Email); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

// Une langue est un code court (fr, en, pt-BR) : les traductions elles-mêmes sont dans l'interface.
var languageCode = regexp.MustCompile(`^[a-z]{2,3}(-[A-Za-z0-9]{2,8})?$`)

func (s *Server) setPreferences(w http.ResponseWriter, r *http.Request, u user) error {
	var in struct{ Theme, Language string }
	if err := readJSON(w, r, &in); err != nil {
		return err
	}
	if (in.Theme != "auto" && in.Theme != "light" && in.Theme != "dark") || !languageCode.MatchString(in.Language) {
		return errBadInput
	}
	if _, err := s.DB.Exec(r.Context(), `UPDATE users SET theme = $2, language = $3 WHERE id = $1`, u.ID, in.Theme, in.Language); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

// manageUser : l'administrateur règle le profil et le quota d'un compte, le sien compris.
func (s *Server) manageUser(w http.ResponseWriter, r *http.Request, _ user) error {
	id, err := pathID(r, "id")
	if err != nil {
		return err
	}
	var in struct {
		profile
		Quota int64
	}
	if err := readJSON(w, r, &in); err != nil {
		return err
	}
	if err := in.check(); err != nil {
		return err
	}
	if in.Quota < 0 {
		return errBadInput
	}
	tag, err := s.DB.Exec(r.Context(), `UPDATE users SET display_name = $2, email = coalesce(nullif($3, ''), email), quota = $4
		WHERE id = $1`,
		id, in.Name, in.Email, in.Quota)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return storage.ErrNotFound
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

// setAvatar reçoit une image JPEG ou PNG et la réécrit : rien d'autre que ses pixels n'est gardé.
func (s *Server) setAvatar(w http.ResponseWriter, r *http.Request, u user) error {
	bad := fail(http.StatusBadRequest, "image JPEG ou PNG de 1024 pixels de côté au maximum")
	b, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 5<<20))
	if err != nil {
		return bad
	}
	// Les dimensions d'abord : une petite image peut en déclarer d'énormes.
	cfg, _, err := image.DecodeConfig(bytes.NewReader(b))
	if err != nil || cfg.Width > maxAvatarSide || cfg.Height > maxAvatarSide {
		return bad
	}
	img, _, err := image.Decode(bytes.NewReader(b))
	if err != nil {
		return bad
	}
	var out bytes.Buffer
	if err := jpeg.Encode(&out, img, &jpeg.Options{Quality: 88}); err != nil {
		return err
	}
	if err := s.Store.WriteAvatar(u.ID, out.Bytes()); err != nil {
		return err
	}
	if _, err := s.DB.Exec(r.Context(), `UPDATE users SET avatar = $2 WHERE id = $1`, u.ID, time.Now().UnixMilli()); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func (s *Server) removeAvatar(w http.ResponseWriter, r *http.Request, u user) error {
	if _, err := s.DB.Exec(r.Context(), `UPDATE users SET avatar = 0 WHERE id = $1`, u.ID); err != nil {
		return err
	}
	if err := os.Remove(s.Store.AvatarFile(u.ID)); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func (s *Server) avatar(w http.ResponseWriter, r *http.Request, _ user) error {
	var id int64
	if err := s.DB.QueryRow(r.Context(), `SELECT id FROM users WHERE username = $1 AND avatar <> 0`,
		r.PathValue("username")).Scan(&id); err != nil {
		return storage.ErrNotFound
	}
	// L'adresse porte la version : une nouvelle photo change d'adresse.
	w.Header().Set("Cache-Control", "private, max-age=86400")
	http.ServeFile(w, r, s.Store.AvatarFile(id))
	return nil
}

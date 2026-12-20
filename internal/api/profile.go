// Profil de l'utilisateur et annuaire.
package api

import (
	"context"
	"net/http"
	"net/mail"
	"strings"
	"unicode"

	"github.com/jackc/pgx/v5"
)

type person struct {
	Username string `json:"username"`
	Name     string `json:"name"` // nom affiché, à défaut le nom d'utilisateur
}

// people : l'annuaire des comptes actifs, pour afficher les noms et chercher avec qui partager.
func (s *Server) people(w http.ResponseWriter, r *http.Request, _ user) error {
	rows, err := s.DB.Query(r.Context(), `SELECT username, coalesce(nullif(display_name, ''), username)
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

func (s *Server) getProfile(w http.ResponseWriter, r *http.Request, u user) error {
	var p profile
	if err := s.DB.QueryRow(r.Context(), `SELECT display_name, email FROM users WHERE id = $1`, u.ID).
		Scan(&p.Name, &p.Email); err != nil {
		return err
	}
	return writeJSON(w, http.StatusOK, p)
}

func (s *Server) setProfile(w http.ResponseWriter, r *http.Request, u user) error {
	var p profile
	if err := readJSON(w, r, &p); err != nil {
		return err
	}
	p.Name, p.Email = strings.TrimSpace(p.Name), strings.TrimSpace(p.Email)
	if len(p.Name) > 80 || strings.ContainsFunc(p.Name, unicode.IsControl) {
		return fail(http.StatusBadRequest, "nom d'affichage : 80 caractères maximum")
	}
	if p.Email != "" {
		if a, err := mail.ParseAddress(p.Email); err != nil || a.Address != p.Email || len(p.Email) > 200 {
			return fail(http.StatusBadRequest, "adresse e-mail invalide")
		}
	}
	if _, err := s.DB.Exec(r.Context(), `UPDATE users SET display_name = $2, email = $3 WHERE id = $1`, u.ID, p.Name, p.Email); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

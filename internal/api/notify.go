// Notifications par e-mail : ce qu'on me partage, et ce que les autres changent dans les fichiers partagés.
package api

import (
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"log"
	"net/http"
	netmail "net/mail"
	"net/url"
	"path"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"flowcloud/internal/mail"
)

const (
	shareDelay  = time.Minute      // le temps de partager plusieurs éléments, ou de se raviser
	quietDelay  = 15 * time.Minute // les changements sont annoncés une fois le calme revenu…
	maxDelay    = 3 * time.Hour    // … ou au bout de ce délai
	maxMailRows = 25               // lignes d'un e-mail
)

// mailSettings : l'envoi d'e-mails est activé et renseigné.
func (s *Server) mailConfig(ctx context.Context) (c mail.Config, site string, on bool) {
	err := s.DB.QueryRow(ctx, `SELECT mail, mail_host, mail_port, mail_security, mail_user, mail_password, mail_from, site_url FROM settings`).
		Scan(&on, &c.Host, &c.Port, &c.Security, &c.User, &c.Password, &c.From, &site)
	return c, strings.TrimRight(site, "/"), err == nil && on && c.Host != "" && c.From != ""
}

func (s *Server) mailState(ctx context.Context) string {
	if _, _, on := s.mailConfig(ctx); !on {
		return stateUnconfigured
	}
	if s.mailDown.Load() {
		return stateDown
	}
	return stateOK
}

// notifyShare annonce un nouveau partage à la personne, ou aux membres du groupe.
func (s *Server) notifyShare(ctx context.Context, space int64, p string, actor int64, target, group *int64) {
	if _, _, on := s.mailConfig(ctx); !on || (target == nil && group == nil) {
		return
	}
	if _, err := s.DB.Exec(ctx, `INSERT INTO notifications (user_id, space_id, path, actor_id, kind)
		SELECT u.id, $1, $2, $3, 'shared' FROM users u WHERE u.id <> $3 AND u.mail_shares AND NOT u.disabled AND u.email <> ''
		AND (u.id = $4 OR u.id IN (SELECT user_id FROM group_members WHERE group_id = $5))`, space, p, actor, target, group); err != nil {
		log.Print("notifications : ", err)
	}
}

// notifyChange annonce un fichier ajouté ou modifié à ceux qui y ont accès, sauf à son auteur. Un fichier
// enregistré dix fois n'est annoncé qu'une.
func (s *Server) notifyChange(ctx context.Context, space int64, p string, actor int64, kind string) {
	if _, _, on := s.mailConfig(ctx); !on || actor == 0 {
		return
	}
	if _, err := s.DB.Exec(ctx, `WITH who AS (
			SELECT u.id FROM users u WHERE u.id <> $3 AND u.mail_changes AND NOT u.disabled AND u.email <> ''
			AND (EXISTS (SELECT 1 FROM members m WHERE m.space_id = $1 AND m.user_id = u.id)
				OR EXISTS (SELECT 1 FROM shares sh WHERE sh.space_id = $1 AND sh.trash_id IS NULL
					AND ($2 = sh.path OR starts_with($2, sh.path || '/')) AND `+receivedBy("u.id")+`))),
		known AS (UPDATE notifications n SET last_at = now(), actor_id = $3 FROM who
			WHERE n.user_id = who.id AND n.space_id = $1 AND n.path = $2 AND n.kind <> 'shared' RETURNING n.user_id)
		INSERT INTO notifications (user_id, space_id, path, actor_id, kind)
		SELECT id, $1, $2, $3, $4 FROM who WHERE id NOT IN (SELECT user_id FROM known)`, space, p, actor, kind); err != nil {
		log.Print("notifications : ", err)
	}
}

// MailLoop envoie les notifications arrivées à échéance, jusqu'à l'annulation du contexte.
func (s *Server) MailLoop(ctx context.Context) {
	for {
		wait := 30 * time.Second
		if err := s.sendDue(ctx, time.Now()); err != nil && ctx.Err() == nil {
			log.Print("e-mails : ", err)
			wait = 10 * time.Minute // serveur en panne : ne pas insister
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(wait):
		}
	}
}

func (s *Server) sendDue(ctx context.Context, now time.Time) error {
	c, site, on := s.mailConfig(ctx)
	// Désactivé, ou en panne depuis trop longtemps : une vieille nouvelle n'intéresse plus personne.
	if _, err := s.DB.Exec(ctx, `DELETE FROM notifications WHERE NOT $1 OR last_at < $2`, on, now.Add(-72*time.Hour)); err != nil || !on {
		return err
	}
	rows, err := s.DB.Query(ctx, `SELECT user_id FROM notifications GROUP BY user_id
		HAVING min(first_at) FILTER (WHERE kind = 'shared') <= $1 OR max(last_at) <= $2 OR min(first_at) <= $3`,
		now.Add(-shareDelay), now.Add(-quietDelay), now.Add(-maxDelay))
	if err != nil {
		return err
	}
	users, err := pgx.CollectRows(rows, pgx.RowTo[int64])
	if err != nil {
		return err
	}
	for _, id := range users {
		if err := s.sendDigest(ctx, c, site, id); errors.Is(err, mail.ErrRecipient) {
			log.Printf("e-mail au compte %d : %v", id, err)
		} else if err != nil {
			s.mailDown.Store(true)
			return err
		}
	}
	if len(users) > 0 {
		s.mailDown.Store(false)
	}
	return nil
}

// sendDigest réunit en un e-mail ce qu'une personne n'a pas encore appris. Ses droits sont relus : rien
// n'est dit d'un élément supprimé ou qui ne lui est plus partagé.
func (s *Server) sendDigest(ctx context.Context, c mail.Config, site string, userID int64) error {
	var email, language string
	var disabled, wantShares, wantChanges bool
	if err := s.DB.QueryRow(ctx, `SELECT email, language, disabled, mail_shares, mail_changes FROM users WHERE id = $1`, userID).
		Scan(&email, &language, &disabled, &wantShares, &wantChanges); err != nil {
		return err
	}
	scopes, err := s.scopes(ctx, userID)
	if err != nil {
		return err
	}
	rows, err := s.DB.Query(ctx, `SELECT n.id, n.space_id, n.path, n.kind, coalesce(nullif(u.display_name, ''), u.username)
		FROM notifications n JOIN users u ON u.id = n.actor_id WHERE n.user_id = $1 ORDER BY n.kind = 'shared' DESC, n.id`, userID)
	if err != nil {
		return err
	}
	type pending struct {
		ID, Space         int64
		Path, Kind, Actor string
	}
	list, err := pgx.CollectRows(rows, pgx.RowToStructByPos[pending])
	if err != nil {
		return err
	}
	ids := []int64{}
	var lines []string
	subject := ""
	texts := s.texts(language)
	for _, n := range list {
		ids = append(ids, n.ID)
		it, ok := item(scopes, n.Space, n.Path)
		if !ok || disabled || email == "" || (n.Kind == "shared" && !wantShares) || (n.Kind != "shared" && !wantChanges) {
			continue
		}
		sentence := strings.NewReplacer("{who}", n.Actor, "{name}", strings.Join(strings.Fields(it.Name), " ")).Replace(texts("mail." + n.Kind))
		if subject == "" {
			subject = sentence
		}
		if site != "" {
			sentence += "\n" + site + itemLink(it)
		}
		lines = append(lines, sentence)
	}
	if n := len(lines); n > 0 {
		if n > 1 {
			subject = strings.ReplaceAll(texts("mail.subject"), "{n}", strconv.Itoa(n))
		}
		if n > maxMailRows {
			lines = append(lines[:maxMailRows], strings.ReplaceAll(texts("mail.more"), "{n}", strconv.Itoa(n-maxMailRows)))
		}
		text := strings.Join(lines, "\n\n") + "\n\n-- \n" + texts("mail.footer") + "\n"
		if err := c.Send(ctx, email, subject, text); err != nil && !errors.Is(err, mail.ErrRecipient) {
			return err
		} else if err != nil {
			defer log.Printf("e-mail au compte %d : %v", userID, err)
		}
	}
	_, err = s.DB.Exec(ctx, `DELETE FROM notifications WHERE id = ANY($1)`, ids)
	return err
}

// itemLink : l'adresse d'un élément dans l'interface.
func itemLink(it fileItem) string {
	q := url.Values{"space": {it.Space}, "path": {it.Path}}
	if !it.Dir {
		q.Set("name", it.Name)
		return "/edit?" + q.Encode()
	}
	q.Set("view", "files")
	if strings.HasPrefix(it.Space, "p") {
		q.Set("view", "shared")
	}
	return "/?" + q.Encode()
}

// testMail envoie un message d'essai à l'administrateur qui le demande.
func (s *Server) testMail(w http.ResponseWriter, r *http.Request, u user) error {
	c, _, on := s.mailConfig(r.Context())
	if !on {
		return fail(http.StatusBadRequest, "renseignez le serveur et l'expéditeur")
	}
	var email, language string
	if err := s.DB.QueryRow(r.Context(), `SELECT email, language FROM users WHERE id = $1`, u.ID).Scan(&email, &language); err != nil {
		return err
	}
	if email == "" {
		return fail(http.StatusBadRequest, "votre compte n'a pas d'adresse e-mail")
	}
	text := s.texts(language)("mail.test")
	if err := c.Send(r.Context(), email, text, text+"\n"); err != nil {
		return fail(http.StatusBadGateway, "envoi impossible : "+err.Error())
	}
	s.mailDown.Store(false)
	w.WriteHeader(http.StatusNoContent)
	return nil
}

type mailInput struct {
	Mail         *bool   `json:"mail"`
	MailHost     *string `json:"mailHost"`
	MailPort     *int    `json:"mailPort"`
	MailSecurity *string `json:"mailSecurity"`
	MailUser     *string `json:"mailUser"`
	MailPassword *string `json:"mailPassword"` // vide ou absent : inchangé
	MailFrom     *string `json:"mailFrom"`
	SiteURL      *string `json:"siteURL"`
}

func (in mailInput) check() error {
	if in.MailPort != nil && (*in.MailPort < 1 || *in.MailPort > 65535) {
		return fail(http.StatusBadRequest, "port invalide")
	}
	if v := in.MailSecurity; v != nil && *v != "starttls" && *v != "tls" && *v != "none" {
		return errBadInput
	}
	if v := trimmed(in.MailFrom); v != nil && *v != "" {
		if _, err := netmail.ParseAddress(*v); err != nil {
			return fail(http.StatusBadRequest, "adresse d'expéditeur invalide")
		}
	}
	if v := trimmed(in.SiteURL); v != nil && *v != "" {
		if u, err := url.Parse(*v); err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
			return fail(http.StatusBadRequest, "adresse du site invalide")
		}
	}
	return nil
}

func (s *Server) saveMail(ctx context.Context, in mailInput) error {
	_, err := s.DB.Exec(ctx, `UPDATE settings SET mail = COALESCE($1, mail), mail_host = COALESCE($2, mail_host),
		mail_port = COALESCE($3, mail_port), mail_security = COALESCE($4, mail_security), mail_user = COALESCE($5, mail_user),
		mail_password = COALESCE(nullif($6, ''), mail_password), mail_from = COALESCE($7, mail_from), site_url = COALESCE($8, site_url)`,
		in.Mail, trimmed(in.MailHost), in.MailPort, in.MailSecurity, trimmed(in.MailUser), in.MailPassword, trimmed(in.MailFrom), trimmed(in.SiteURL))
	return err
}

// Chacun choisit ce qu'il reçoit.
type mailChoices struct {
	Shares  bool `json:"shares"`
	Changes bool `json:"changes"`
}

func (s *Server) getMailChoices(w http.ResponseWriter, r *http.Request, u user) error {
	var c mailChoices
	if err := s.DB.QueryRow(r.Context(), `SELECT mail_shares, mail_changes FROM users WHERE id = $1`, u.ID).Scan(&c.Shares, &c.Changes); err != nil {
		return err
	}
	return writeJSON(w, http.StatusOK, c)
}

func (s *Server) setMailChoices(w http.ResponseWriter, r *http.Request, u user) error {
	var c mailChoices
	if err := readJSON(w, r, &c); err != nil {
		return err
	}
	if _, err := s.DB.Exec(r.Context(), `UPDATE users SET mail_shares = $2, mail_changes = $3 WHERE id = $1`, u.ID, c.Shares, c.Changes); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

// texts donne accès aux traductions de l'interface dans une langue ; un texte absent est pris en français.
func (s *Server) texts(language string) func(key string) string {
	var found []map[string]string
	for _, code := range []string{language, "fr"} {
		if s.Locales == nil || !languageCode.MatchString(code) {
			continue
		}
		var texts map[string]string
		if raw, err := fs.ReadFile(s.Locales, path.Base(code)+".json"); err == nil && json.Unmarshal(raw, &texts) == nil {
			found = append(found, texts)
		}
	}
	return func(key string) string {
		for _, texts := range found {
			if v := strings.TrimSpace(texts[key]); v != "" {
				return v
			}
		}
		return ""
	}
}

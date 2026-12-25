package api

import (
	"net/http"
	"slices"
	"strings"

	"flowcloud/internal/index"
)

func (s *Server) getSettings(w http.ResponseWriter, r *http.Request, _ user) error {
	var out struct {
		index.Settings
		Office bool `json:"office"` // modules activés par l'administrateur
		WebDAV bool `json:"webdav"`
		Draw   bool `json:"draw"`
		// Turnstile : la clé secrète n'est jamais renvoyée.
		Turnstile          bool              `json:"turnstile"`
		TurnstileSite      string            `json:"turnstileSite"`
		TurnstileSecretSet bool              `json:"turnstileSecretSet"`
		AI                 bool              `json:"ai"`
		AIProvider         string            `json:"aiProvider"`
		AIURL              string            `json:"aiURL"`
		AIModel            string            `json:"aiModel"`
		AIKeySet           bool              `json:"aiKeySet"`
		Modules            map[string]string `json:"modules"`  // état du service de chaque module
		Services           []string          `json:"services"` // installés avec FlowCloud
		OfficeURL          string            `json:"officeURL"`
		TrashDays          int               `json:"trashDays"`
		VersionDays        int               `json:"versionDays"`
		AISearch           bool              `json:"aiSearch"`
		AIEmbedModel       string            `json:"aiEmbedModel"`
		Mail               bool              `json:"mail"`
		MailHost           string            `json:"mailHost"`
		MailPort           int               `json:"mailPort"`
		MailSecurity       string            `json:"mailSecurity"`
		MailUser           string            `json:"mailUser"`
		MailPasswordSet    bool              `json:"mailPasswordSet"`
		MailFrom           string            `json:"mailFrom"`
		SiteURL            string            `json:"siteURL"`
		Queue              struct {
			Documents int `json:"documents"`
			Failed    int `json:"failed"`
			Meaning   int `json:"meaning"` // documents à préparer pour la recherche par le sens
		} `json:"queue"`
	}
	var err error
	if out.Settings, err = (&index.Indexer{DB: s.DB}).LoadSettings(r.Context()); err != nil {
		return err
	}
	if out.Office, _, err = s.choices(r.Context()); err != nil {
		return err
	}
	out.OfficeURL = s.officeConfig(r.Context()).URL
	out.Services = append([]string{}, s.Services...)
	out.WebDAV = s.webdavOn(r.Context())
	out.Draw = s.drawOn(r.Context())
	err = s.DB.QueryRow(r.Context(), `SELECT turnstile, turnstile_site, turnstile_secret <> '',
		ai, ai_provider, ai_url, ai_model, ai_key <> '', trash_days, version_days FROM settings`).
		Scan(&out.Turnstile, &out.TurnstileSite, &out.TurnstileSecretSet, &out.AI, &out.AIProvider, &out.AIURL, &out.AIModel, &out.AIKeySet, &out.TrashDays, &out.VersionDays)
	if err != nil {
		return err
	}
	if err := s.DB.QueryRow(r.Context(), `SELECT mail, mail_host, mail_port, mail_security, mail_user, mail_password <> '', mail_from, site_url, ai_search, ai_embed_model FROM settings`).
		Scan(&out.Mail, &out.MailHost, &out.MailPort, &out.MailSecurity, &out.MailUser, &out.MailPasswordSet, &out.MailFrom, &out.SiteURL, &out.AISearch, &out.AIEmbedModel); err != nil {
		return err
	}
	out.Modules = s.moduleStates(r.Context())
	q := &out.Queue
	if err := s.DB.QueryRow(r.Context(), `SELECT
		(SELECT count(*) FROM index_files WHERE status = 'pending'),
		(SELECT count(*) FROM index_files WHERE status = 'error'),
		(SELECT count(*) FROM index_files i, settings st WHERE st.ai AND st.ai_search AND st.ai_embed_model <> '' AND i.status = 'done' AND i.content <> '' AND i.embedded <> st.ai_embed_model)`).
		Scan(&q.Documents, &q.Failed, &q.Meaning); err != nil {
		return err
	}
	return writeJSON(w, http.StatusOK, out)
}

func (s *Server) setSettings(w http.ResponseWriter, r *http.Request, _ user) error {
	var in struct {
		index.Settings
		mailInput
		Office          *bool   `json:"office"` // absent : inchangé
		OfficeURL       *string `json:"officeURL"`
		WebDAV          *bool   `json:"webdav"`
		Draw            *bool   `json:"draw"`
		Turnstile       *bool   `json:"turnstile"`
		TurnstileSite   *string `json:"turnstileSite"`
		TurnstileSecret *string `json:"turnstileSecret"` // vide ou absent : inchangé
		AI              *bool   `json:"ai"`
		AIProvider      *string `json:"aiProvider"`
		AIURL           *string `json:"aiURL"`
		AIModel         *string `json:"aiModel"`
		AISearch        *bool   `json:"aiSearch"`
		AIEmbedModel    *string `json:"aiEmbedModel"`
		AIKey           *string `json:"aiKey"` // vide ou absent : inchangé
		TrashDays       *int    `json:"trashDays"`
		VersionDays     *int    `json:"versionDays"`
	}
	if err := readJSON(w, r, &in); err != nil {
		return err
	}
	if in.Documents < 1 || in.Documents > 2 {
		return errBadInput
	}
	for _, days := range []*int{in.TrashDays, in.VersionDays} {
		if days != nil && (*days < 0 || *days > 3650) {
			return errBadInput
		}
	}
	if err := in.mailInput.check(); err != nil {
		return err
	}
	if in.AIProvider != nil && !slices.Contains([]string{"ollama", "gemini", "openai", "custom"}, strings.TrimSpace(*in.AIProvider)) {
		return errBadInput
	}
	if in.AIURL != nil {
		if err := validAIURL(strings.TrimSpace(*in.AIURL)); err != nil {
			return fail(http.StatusBadRequest, err.Error())
		}
	}
	if in.OfficeURL != nil {
		if validAIURL(strings.TrimSpace(*in.OfficeURL)) != nil {
			return fail(http.StatusBadRequest, "adresse d'OnlyOffice invalide")
		}
	}
	for _, l := range strings.Split(in.Languages, "+") {
		if !slices.Contains(index.OCRLanguages, l) {
			return fail(http.StatusBadRequest, "choisissez au moins une langue pour l'OCR")
		}
	}
	if _, err := s.DB.Exec(r.Context(), `UPDATE settings SET content = $1,
		ocr = $2, languages = $3, documents = $4, update_check = $5, office = COALESCE($6, office), webdav = COALESCE($7, webdav),
		turnstile = COALESCE($8, turnstile), turnstile_site = COALESCE($9, turnstile_site),
		turnstile_secret = COALESCE(nullif($10, ''), turnstile_secret), ai = COALESCE($11, ai),
		ai_provider = COALESCE($12, ai_provider), ai_url = COALESCE($13, ai_url), ai_model = COALESCE($14, ai_model),
		ai_key = COALESCE(nullif($15, ''), ai_key), draw = COALESCE($16, draw),
		trash_since = CASE WHEN $17 <> trash_days THEN now() ELSE trash_since END,
		trash_days = COALESCE($17, trash_days), version_days = COALESCE($18, version_days),
		ai_search = COALESCE($19, ai_search), ai_embed_model = COALESCE($20, ai_embed_model),
		office_url = COALESCE($21, office_url)`,
		in.Content, in.OCR, in.Languages, in.Documents, in.UpdateCheck, in.Office, in.WebDAV, in.Turnstile, trimmed(in.TurnstileSite), trimmed(in.TurnstileSecret),
		in.AI, trimmed(in.AIProvider), trimmed(in.AIURL), trimmed(in.AIModel), trimmed(in.AIKey), in.Draw, in.TrashDays, in.VersionDays, in.AISearch, trimmed(in.AIEmbedModel), trimmed(in.OfficeURL)); err != nil {
		return err
	}
	if err := s.saveMail(r.Context(), in.mailInput); err != nil {
		return err
	}
	s.forgetChoices()
	w.WriteHeader(http.StatusNoContent)
	return nil
}

// reindex refait l'analyse de tous les documents, après un changement de langues ou d'OCR.
func (s *Server) reindex(w http.ResponseWriter, r *http.Request, _ user) error {
	if _, err := s.DB.Exec(r.Context(), `UPDATE index_files SET status = 'pending' WHERE status IN ('done', 'error')`); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func trimmed(v *string) *string {
	if v == nil {
		return nil
	}
	t := strings.TrimSpace(*v)
	return &t
}

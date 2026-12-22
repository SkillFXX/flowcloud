package api

import (
	"net/http"
	"runtime"
	"slices"
	"strings"

	"flowcloud/internal/index"
)

func (s *Server) getSettings(w http.ResponseWriter, r *http.Request, _ user) error {
	var out struct {
		index.Settings
		Photos bool `json:"photos"` // modules activés par l'administrateur
		Office bool `json:"office"`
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
		Modules            map[string]string `json:"modules"` // état du service de chaque module
		Cores              int               `json:"cores"`
		Queue              struct {
			Photos    int `json:"photos"`
			Videos    int `json:"videos"`
			Documents int `json:"documents"`
			Failed    int `json:"failed"`
		} `json:"queue"`
	}
	var err error
	if out.Settings, err = (&index.Indexer{DB: s.DB}).LoadSettings(r.Context()); err != nil {
		return err
	}
	if out.Photos, out.Office, _, err = s.choices(r.Context()); err != nil {
		return err
	}
	out.WebDAV = s.webdavOn(r.Context())
	out.Draw = s.drawOn(r.Context())
	err = s.DB.QueryRow(r.Context(), `SELECT turnstile, turnstile_site, turnstile_secret <> '',
		ai, ai_provider, ai_url, ai_model, ai_key <> '' FROM settings`).
		Scan(&out.Turnstile, &out.TurnstileSite, &out.TurnstileSecretSet, &out.AI, &out.AIProvider, &out.AIURL, &out.AIModel, &out.AIKeySet)
	if err != nil {
		return err
	}
	out.Modules = s.moduleStates(r.Context())
	out.Cores = runtime.NumCPU()
	q := &out.Queue
	if err := s.DB.QueryRow(r.Context(), `SELECT
		(SELECT count(*) FROM media WHERE status = 'pending'),
		(SELECT count(*) FROM media WHERE status = 'transcode'),
		(SELECT count(*) FROM index_files WHERE status = 'pending'),
		(SELECT count(*) FROM media WHERE status = 'error') + (SELECT count(*) FROM index_files WHERE status = 'error')`).
		Scan(&q.Photos, &q.Videos, &q.Documents, &q.Failed); err != nil {
		return err
	}
	return writeJSON(w, http.StatusOK, out)
}

func (s *Server) setSettings(w http.ResponseWriter, r *http.Request, _ user) error {
	var in struct {
		index.Settings
		Photos          *bool   `json:"photos"` // absent : inchangé
		Office          *bool   `json:"office"`
		WebDAV          *bool   `json:"webdav"`
		Draw            *bool   `json:"draw"`
		Turnstile       *bool   `json:"turnstile"`
		TurnstileSite   *string `json:"turnstileSite"`
		TurnstileSecret *string `json:"turnstileSecret"` // vide ou absent : inchangé
		AI              *bool   `json:"ai"`
		AIProvider      *string `json:"aiProvider"`
		AIURL           *string `json:"aiURL"`
		AIModel         *string `json:"aiModel"`
		AIKey           *string `json:"aiKey"` // vide ou absent : inchangé
	}
	if err := readJSON(w, r, &in); err != nil {
		return err
	}
	if in.Workers < 1 || in.Workers > 16 || in.Threads < 1 || in.Threads > 256 || in.Documents < 1 || in.Documents > 2 {
		return errBadInput
	}
	if in.AIProvider != nil && !slices.Contains([]string{"ollama", "gemini", "openai", "custom"}, strings.TrimSpace(*in.AIProvider)) {
		return errBadInput
	}
	if in.AIURL != nil {
		if err := validAIURL(strings.TrimSpace(*in.AIURL)); err != nil {
			return fail(http.StatusBadRequest, err.Error())
		}
	}
	for _, l := range strings.Split(in.Languages, "+") {
		if !slices.Contains(index.OCRLanguages, l) {
			return fail(http.StatusBadRequest, "choisissez au moins une langue pour l'OCR")
		}
	}
	if _, err := s.DB.Exec(r.Context(), `UPDATE settings SET workers = $1, threads = $2, transcode = $3, content = $4,
		ocr = $5, languages = $6, documents = $7, update_check = $8, photos = COALESCE($9, photos), office = COALESCE($10, office), webdav = COALESCE($11, webdav),
		turnstile = COALESCE($12, turnstile), turnstile_site = COALESCE($13, turnstile_site),
		turnstile_secret = COALESCE(nullif($14, ''), turnstile_secret), ai = COALESCE($15, ai),
		ai_provider = COALESCE($16, ai_provider), ai_url = COALESCE($17, ai_url), ai_model = COALESCE($18, ai_model),
		ai_key = COALESCE(nullif($19, ''), ai_key), draw = COALESCE($20, draw)`,
		in.Workers, in.Threads, in.Transcode, in.Content, in.OCR, in.Languages, in.Documents, in.UpdateCheck, in.Photos, in.Office, in.WebDAV, in.Turnstile, trimmed(in.TurnstileSite), trimmed(in.TurnstileSecret),
		in.AI, trimmed(in.AIProvider), trimmed(in.AIURL), trimmed(in.AIModel), trimmed(in.AIKey), in.Draw); err != nil {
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

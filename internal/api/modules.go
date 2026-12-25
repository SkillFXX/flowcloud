package api

import (
	"context"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"

	"flowcloud/internal/office"
)

// Modules facultatifs : l'administrateur les active ou non (table settings). Un module activé dont
// le service manque ou ne répond pas est « indisponible » : l'interface le retire et
// l'administration le signale.
const (
	stateOK           = "ok"
	stateUnconfigured = "unconfigured" // il reste un réglage à remplir
	stateMissing      = "missing"      // le service n'est pas installé (voir install.sh)
	stateDown         = "down"         // configuré, mais ne répond pas
)

type moduleCache struct {
	mu      sync.Mutex
	at      time.Time
	office  bool
	content bool
	// officeURL : adresse d'OnlyOffice réglée dans l'administration.
	officeURL *string
	webdav    bool
	draw      bool
	captcha   bool // Turnstile
	site      string
	secret    string
	ai        aiConfig
	probes    map[string]probe
}

type probe struct {
	at time.Time
	ok bool
}

// choices lit les choix de l'administrateur (gardés quelques secondes).
func (s *Server) choices(ctx context.Context) (officeOn, contentOn bool, err error) {
	c := &s.modules
	c.mu.Lock()
	defer c.mu.Unlock()
	if time.Since(c.at) > 3*time.Second || c.at.IsZero() {
		err = s.DB.QueryRow(ctx, `SELECT office, content, webdav, turnstile, turnstile_site, turnstile_secret,
			ai, ai_url, ai_key, ai_model, draw, ai_search, ai_embed_model, office_url FROM settings`).
			Scan(&c.office, &c.content, &c.webdav, &c.captcha, &c.site, &c.secret,
				&c.ai.On, &c.ai.URL, &c.ai.Key, &c.ai.Model, &c.draw, &c.ai.Search, &c.ai.EmbedModel, &c.officeURL)
		if err != nil {
			return true, true, err
		}
		c.at = time.Now()
	}
	return c.office, c.content, nil
}

func (s *Server) forgetChoices() {
	s.modules.mu.Lock()
	s.modules.at = time.Time{}
	s.modules.mu.Unlock()
}

// webdavOn : l'accès WebDAV est activé (désactivé par défaut).
func (s *Server) webdavOn(ctx context.Context) bool {
	if _, _, err := s.choices(ctx); err != nil {
		return false
	}
	s.modules.mu.Lock()
	defer s.modules.mu.Unlock()
	return s.modules.webdav
}

// drawOn : les dessins Excalidraw sont activés (par défaut oui).
func (s *Server) drawOn(ctx context.Context) bool {
	if _, _, err := s.choices(ctx); err != nil {
		return false
	}
	s.modules.mu.Lock()
	defer s.modules.mu.Unlock()
	return s.modules.draw
}

// turnstile renvoie la clé de site et la clé secrète si la vérification est active, complète et non
// désactivée d'urgence (FLOWCLOUD_TURNSTILE=off, pour retrouver l'accès si Cloudflare est injoignable).
func (s *Server) turnstile(ctx context.Context) (site, secret string, on bool) {
	if os.Getenv("FLOWCLOUD_TURNSTILE") == "off" {
		return "", "", false
	}
	if _, _, err := s.choices(ctx); err != nil {
		return "", "", false
	}
	s.modules.mu.Lock()
	defer s.modules.mu.Unlock()
	c := &s.modules
	return c.site, c.secret, c.captcha && c.site != "" && c.secret != ""
}

// reachable répond à un GET sur l'adresse, en gardant le résultat 20 secondes.
func (s *Server) reachable(url string) bool {
	c := &s.modules
	c.mu.Lock()
	if p, ok := c.probes[url]; ok && time.Since(p.at) < 20*time.Second {
		c.mu.Unlock()
		return p.ok
	}
	c.mu.Unlock()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	ok := false
	if req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil); err == nil {
		if res, err := http.DefaultClient.Do(req); err == nil {
			res.Body.Close()
			ok = res.StatusCode < 500
		}
	}
	c.mu.Lock()
	if c.probes == nil {
		c.probes = map[string]probe{}
	}
	c.probes[url] = probe{time.Now(), ok}
	c.mu.Unlock()
	return ok
}

// officeConfig : le secret vient de l'installation (.env), l'adresse des réglages.
func (s *Server) officeConfig(ctx context.Context) office.Config {
	conf := s.Office
	if _, _, err := s.choices(ctx); err != nil {
		return conf
	}
	s.modules.mu.Lock()
	defer s.modules.mu.Unlock()
	if s.modules.officeURL != nil {
		conf.URL = *s.modules.officeURL
	}
	return conf
}

// ImportOfficeURL reprend dans les réglages l'adresse que les anciennes versions lisaient dans .env.
func (s *Server) ImportOfficeURL(ctx context.Context) error {
	if s.Office.URL == "" {
		return nil
	}
	_, err := s.DB.Exec(ctx, `UPDATE settings SET office_url = $1 WHERE office_url IS NULL`, s.Office.URL)
	return err
}

func (s *Server) officeState(ctx context.Context) string {
	conf := s.officeConfig(ctx)
	if conf.Secret == "" || conf.PublicURL == "" {
		return stateMissing
	}
	if conf.URL == "" {
		return stateUnconfigured
	}
	base := strings.TrimRight(conf.InternalURL, "/")
	if base == "" {
		base = strings.TrimRight(conf.URL, "/")
	}
	if !s.reachable(base + "/healthcheck") {
		return stateDown
	}
	return stateOK
}

func (s *Server) contentState(ctx context.Context) string {
	if s.ContentState == nil {
		return stateOK
	}
	return s.ContentState(ctx)
}

// moduleStates : l'état du service de chaque module, indépendamment du choix de l'administrateur.
func (s *Server) moduleStates(ctx context.Context) map[string]string {
	return map[string]string{"office": s.officeState(ctx), "content": s.contentState(ctx), "webdav": stateOK, "draw": stateOK, "mail": s.mailState(ctx), "turnstile": s.turnstileState(ctx), "ai": s.aiState(ctx)}
}

func (s *Server) turnstileState(ctx context.Context) string {
	if _, _, on := s.turnstile(ctx); !on {
		s.modules.mu.Lock()
		defer s.modules.mu.Unlock()
		if s.modules.site == "" || s.modules.secret == "" {
			return stateUnconfigured
		}
	}
	return stateOK
}

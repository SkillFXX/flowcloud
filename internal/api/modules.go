package api

import (
	"context"
	"net/http"
	"os/exec"
	"strings"
	"sync"
	"time"
)

// Modules facultatifs : l'administrateur les active ou non (table settings). Un module activé dont
// le service manque ou ne répond pas est « indisponible » : l'interface le retire et
// l'administration le signale.
const (
	stateOK           = "ok"
	stateUnconfigured = "unconfigured" // service non installé ou non renseigné
	stateDown         = "down"         // configuré, mais ne répond pas
)

type moduleCache struct {
	mu      sync.Mutex
	at      time.Time
	photos  bool
	office  bool
	content bool
	webdav  bool
	probes  map[string]probe
}

type probe struct {
	at time.Time
	ok bool
}

// choices lit les choix de l'administrateur (gardés quelques secondes).
func (s *Server) choices(ctx context.Context) (photos, office, content bool, err error) {
	c := &s.modules
	c.mu.Lock()
	defer c.mu.Unlock()
	if time.Since(c.at) > 3*time.Second || c.at.IsZero() {
		err = s.DB.QueryRow(ctx, `SELECT photos, office, content, webdav FROM settings`).Scan(&c.photos, &c.office, &c.content, &c.webdav)
		if err != nil {
			return true, true, true, err
		}
		c.at = time.Now()
	}
	return c.photos, c.office, c.content, nil
}

func (s *Server) forgetChoices() {
	s.modules.mu.Lock()
	s.modules.at = time.Time{}
	s.modules.mu.Unlock()
}

// webdavOn : l'accès WebDAV est activé (désactivé par défaut).
func (s *Server) webdavOn(ctx context.Context) bool {
	if _, _, _, err := s.choices(ctx); err != nil {
		return false
	}
	s.modules.mu.Lock()
	defer s.modules.mu.Unlock()
	return s.modules.webdav
}

// photosOn : la photothèque est activée (les outils sont vérifiés à part, dans l'administration).
func (s *Server) photosOn(ctx context.Context) bool {
	photos, _, _, err := s.choices(ctx)
	return err != nil || photos
}

func (s *Server) photosState() string {
	for _, tool := range []string{"exiftool", "vipsthumbnail", "ffmpeg"} {
		if _, err := exec.LookPath(tool); err != nil {
			return stateUnconfigured
		}
	}
	return stateOK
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

func (s *Server) officeState() string {
	if !s.Office.Enabled() {
		return stateUnconfigured
	}
	base := strings.TrimRight(s.Office.InternalURL, "/")
	if base == "" {
		base = strings.TrimRight(s.Office.URL, "/")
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
	return map[string]string{"photos": s.photosState(), "office": s.officeState(), "content": s.contentState(ctx), "webdav": stateOK}
}

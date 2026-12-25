package api

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"sync"
	"time"
)

const (
	repository = "SkillFXX/flowcloud"
	githubAPI  = "https://api.github.com"
)

type update struct {
	Available bool   `json:"available"`
	Count     int    `json:"count"` // changements publiés depuis la version installée
	URL       string `json:"url"`
	Current   bool   `json:"current"` // rien de plus récent n'est publié
}

// installedVersion : ce qui est installé, connu même sans vérification des mises à jour.
type installedVersion struct {
	update
	Revision   string `json:"revision"`
	Released   string `json:"released"`
	Repository string `json:"repository"`
}

func (s *Server) installedVersion(u update) installedVersion {
	return installedVersion{update: u, Revision: s.Revision, Released: s.Released, Repository: "https://github.com/" + repository}
}

type updateCache struct {
	mu    sync.Mutex
	value update
	until time.Time
}

// checkUpdate indique à l'administrateur si le dépôt public a avancé. Seul le numéro du commit
// installé est envoyé à GitHub, au plus toutes les six heures.
func (s *Server) checkUpdate(w http.ResponseWriter, r *http.Request, _ user) error {
	var enabled bool
	if err := s.DB.QueryRow(r.Context(), `SELECT update_check FROM settings`).Scan(&enabled); err != nil {
		return err
	}
	if !enabled || s.Revision == "" {
		return writeJSON(w, http.StatusOK, s.installedVersion(update{}))
	}
	c := &s.updates
	c.mu.Lock()
	defer c.mu.Unlock()
	if time.Now().After(c.until) {
		value, err := s.compare(r.Context())
		c.value, c.until = value, time.Now().Add(6*time.Hour)
		if err != nil {
			log.Print("vérification des mises à jour : ", err)
			c.until = time.Now().Add(time.Hour)
		}
	}
	return writeJSON(w, http.StatusOK, s.installedVersion(c.value))
}

func (s *Server) compare(ctx context.Context) (update, error) {
	ctx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	base := s.GitHub
	if base == "" {
		base = githubAPI
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet,
		base+"/repos/"+repository+"/compare/"+s.Revision+"...main?per_page=1", nil)
	if err != nil {
		return update{}, err
	}
	req.Header.Set("User-Agent", "FlowCloud")
	req.Header.Set("Accept", "application/vnd.github+json")
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return update{}, err
	}
	defer res.Body.Close()
	if res.StatusCode == http.StatusNotFound {
		return update{}, nil // version locale, inconnue du dépôt
	}
	if res.StatusCode != http.StatusOK {
		return update{}, errors.New(res.Status)
	}
	var out struct {
		Status  string `json:"status"`
		AheadBy int    `json:"ahead_by"`
	}
	if err := json.NewDecoder(res.Body).Decode(&out); err != nil {
		return update{}, err
	}
	// « ahead » : main est en avance sur la version installée.
	return update{Available: out.Status == "ahead", Current: out.Status == "identical", Count: out.AheadBy,
		URL: "https://github.com/" + repository + "/compare/" + s.Revision + "...main"}, nil
}

package office

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// ErrDocument : le document lui-même ne peut pas être converti (abîmé, protégé, trop gros) ; inutile de
// réessayer, contrairement à une panne.
var ErrDocument = errors.New("document illisible pour OnlyOffice")

// base : adresse par laquelle FlowCloud joint OnlyOffice.
func (c Config) base() string {
	if c.InternalURL != "" {
		return strings.TrimRight(c.InternalURL, "/")
	}
	return strings.TrimRight(c.URL, "/")
}

// FirstPage écrit dans to l'image PNG de la première page d'un document, qu'OnlyOffice télécharge à
// l'adresse source. key identifie ce contenu précis.
func (c Config) FirstPage(ctx context.Context, source, ext, key string, to io.Writer) error {
	ctx, cancel := context.WithTimeout(ctx, 90*time.Second)
	defer cancel()
	body := map[string]any{
		"async": false, "filetype": ext, "key": key, "outputtype": "png", "title": "document." + ext, "url": source,
		// aspect 2 : proportions de la page.
		"thumbnail": map[string]any{"aspect": 2, "first": true, "width": 800, "height": 800},
	}
	// Selon son réglage, OnlyOffice lit le jeton dans l'en-tête (par défaut) ou dans le corps.
	bearer, err := Sign(c.Secret, map[string]any{"payload": body})
	if err != nil {
		return err
	}
	token, err := Sign(c.Secret, body)
	if err != nil {
		return err
	}
	body["token"] = token
	raw, err := json.Marshal(body)
	if err != nil {
		return err
	}
	var res *http.Response
	// Le second chemin est celui des anciennes versions.
	for _, p := range []string{"/converter", "/ConvertService.ashx"} {
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.base()+p, bytes.NewReader(raw))
		if err != nil {
			return err
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Authorization", "Bearer "+bearer)
		req.Header.Set("Accept", "application/json")
		if res, err = http.DefaultClient.Do(req); err != nil {
			return err
		}
		if res.StatusCode != http.StatusNotFound {
			break
		}
		res.Body.Close()
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return errors.New("conversion par OnlyOffice : " + res.Status)
	}
	var out struct {
		EndConvert bool
		FileURL    string `json:"fileUrl"`
		Error      int
	}
	if err := json.NewDecoder(io.LimitReader(res.Body, 1<<20)).Decode(&out); err != nil {
		return err
	}
	switch out.Error {
	case 0:
	case -3, -5, -10: // conversion impossible, mot de passe, trop gros
		return fmt.Errorf("%w (%d)", ErrDocument, out.Error)
	default:
		return fmt.Errorf("conversion par OnlyOffice : erreur %d", out.Error)
	}
	if !out.EndConvert || out.FileURL == "" {
		return errors.New("conversion par OnlyOffice inachevée")
	}
	return c.Download(ctx, out.FileURL, to)
}

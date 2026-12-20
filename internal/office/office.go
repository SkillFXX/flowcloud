// Package office gère ce qui est propre à OnlyOffice : jetons JWT, types de documents et
// téléchargement du fichier modifié.
package office

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

type Config struct {
	URL string // adresse du Document Server, telle que le navigateur la joint
	// InternalURL : adresse par laquelle FlowCloud le joint, si elle diffère (réseau Docker).
	InternalURL string
	Secret      string // secret JWT partagé avec lui
	PublicURL   string // adresse à laquelle il joint FlowCloud
}

func (c Config) Enabled() bool { return c.URL != "" && c.Secret != "" && c.PublicURL != "" }

var b64 = base64.RawURLEncoding

const header = `{"alg":"HS256","typ":"JWT"}`

func mac(secret, data string) []byte {
	m := hmac.New(sha256.New, []byte(secret))
	m.Write([]byte(data))
	return m.Sum(nil)
}

// Sign produit un JWT HS256.
func Sign(secret string, claims any) (string, error) {
	body, err := json.Marshal(claims)
	if err != nil {
		return "", err
	}
	data := b64.EncodeToString([]byte(header)) + "." + b64.EncodeToString(body)
	return data + "." + b64.EncodeToString(mac(secret, data)), nil
}

var ErrToken = errors.New("jeton invalide")

// Verify contrôle la signature (HS256 uniquement) et l'expiration.
func Verify(secret, token string, out any) error {
	parts := strings.Split(token, ".")
	if len(parts) != 3 || secret == "" {
		return ErrToken
	}
	sig, err := b64.DecodeString(parts[2])
	if err != nil || !hmac.Equal(sig, mac(secret, parts[0]+"."+parts[1])) {
		return ErrToken
	}
	head, err1 := b64.DecodeString(parts[0])
	body, err2 := b64.DecodeString(parts[1])
	var h struct{ Alg string }
	if err1 != nil || err2 != nil || json.Unmarshal(head, &h) != nil || h.Alg != "HS256" {
		return ErrToken
	}
	var exp struct{ Exp int64 }
	if json.Unmarshal(body, &exp) != nil || (exp.Exp != 0 && time.Now().Unix() > exp.Exp) {
		return ErrToken
	}
	if json.Unmarshal(body, out) != nil {
		return ErrToken
	}
	return nil
}

// Kind indique le type d'éditeur d'une extension, et si on peut réenregistrer ce format sans
// le convertir.
func Kind(ext string) (kind string, editable bool) {
	switch strings.ToLower(ext) {
	case "docx":
		return "word", true
	case "xlsx":
		return "cell", true
	case "pptx":
		return "slide", true
	case "doc", "odt", "rtf", "txt":
		return "word", false
	case "xls", "ods", "csv":
		return "cell", false
	case "ppt", "odp":
		return "slide", false
	}
	return "", false
}

// Download récupère le document produit par OnlyOffice. Seul le serveur configuré est
// contacté, quelle que soit l'adresse reçue, qui doit désigner l'un de ses deux noms.
func (c Config) Download(ctx context.Context, raw string, to io.Writer) error {
	base, err := url.Parse(c.URL)
	if err != nil {
		return err
	}
	u, err := url.Parse(raw)
	if err != nil {
		return errors.New("adresse de document refusée")
	}
	known := strings.EqualFold(u.Hostname(), base.Hostname())
	if c.InternalURL != "" {
		if base, err = url.Parse(c.InternalURL); err != nil {
			return err
		}
		known = known || strings.EqualFold(u.Hostname(), base.Hostname())
	}
	if !known {
		return errors.New("adresse de document refusée")
	}
	u.Scheme, u.Host = base.Scheme, base.Host
	ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return err
	}
	client := http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	res, err := client.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return errors.New("téléchargement depuis OnlyOffice : " + res.Status)
	}
	_, err = io.Copy(to, res.Body)
	return err
}

package api

// IA : un client « compatible OpenAI » (POST …/chat/completions) qui sert Ollama, Gemini, ChatGPT et
// d'autres. L'administrateur règle l'adresse, la clé et le modèle ; la clé ne ressort jamais.

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"
	"unicode/utf8"

	"flowcloud/internal/storage"
)

type aiConfig struct {
	On              bool
	URL, Key, Model string
	Search          bool // recherche par le sens
	EmbedModel      string
}

// maxSummaryRunes borne le texte envoyé au modèle ; le reste est ignoré, et le résumé le dit.
const maxSummaryRunes = 30000

// aiSlots : peu de requêtes à la fois, un modèle local est vite saturé.
var aiSlots = make(chan struct{}, 2)

func (s *Server) aiConfig(ctx context.Context) aiConfig {
	if _, _, err := s.choices(ctx); err != nil {
		return aiConfig{}
	}
	s.modules.mu.Lock()
	defer s.modules.mu.Unlock()
	c := s.modules.ai
	c.URL = strings.TrimRight(c.URL, "/")
	return c
}

func (s *Server) aiOn(ctx context.Context) bool { return s.aiConfig(ctx).On }

// aiState : le module est-il utilisable ? (adresse et modèle renseignés, service joignable)
func (s *Server) aiState(ctx context.Context) string {
	c := s.aiConfig(ctx)
	if c.URL == "" || c.Model == "" {
		return stateUnconfigured
	}
	if !s.reachable(c.URL + "/models") {
		return stateDown
	}
	return stateOK
}

type chatMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

// chat envoie une conversation et renvoie la réponse du modèle.
func (s *Server) chat(ctx context.Context, c aiConfig, messages []chatMessage) (string, error) {
	body, err := json.Marshal(map[string]any{"model": c.Model, "messages": messages, "temperature": 0.2, "stream": false})
	if err != nil {
		return "", err
	}
	ctx, cancel := context.WithTimeout(ctx, 3*time.Minute)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.URL+"/chat/completions", bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	if c.Key != "" {
		req.Header.Set("Authorization", "Bearer "+c.Key)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return "", fail(http.StatusBadGateway, "le service d'IA ne répond pas")
	}
	defer res.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(res.Body, 4<<20))
	if res.StatusCode != http.StatusOK {
		return "", fail(http.StatusBadGateway, fmt.Sprintf("le service d'IA a refusé la demande (%d)%s", res.StatusCode, upstreamReason(raw)))
	}
	var out struct {
		Choices []struct {
			Message chatMessage `json:"message"`
		} `json:"choices"`
	}
	if json.Unmarshal(raw, &out) != nil || len(out.Choices) == 0 || strings.TrimSpace(out.Choices[0].Message.Content) == "" {
		return "", fail(http.StatusBadGateway, "réponse inattendue du service d'IA")
	}
	return strings.TrimSpace(out.Choices[0].Message.Content), nil
}

// documentText donne le texte d'un fichier : le fichier lui-même s'il est du texte, sinon ce que
// l'analyse du contenu (Tika) en a tiré.
func (s *Server) documentText(ctx context.Context, l location) (string, error) {
	info, err := os.Lstat(l.Full)
	if err != nil || !info.Mode().IsRegular() {
		return "", storage.ErrNotFound
	}
	if info.Size() <= 2<<20 {
		if b, err := os.ReadFile(l.Full); err == nil && !bytes.Contains(b[:min(len(b), 8192)], []byte{0}) && utf8.Valid(b) {
			return string(b), nil
		}
	}
	var text string
	err = s.DB.QueryRow(ctx, `SELECT content FROM index_files WHERE space_id = $1 AND path = $2 AND inode = $3 AND status = 'done'`,
		l.Space, l.Path, storage.Inode(info)).Scan(&text)
	if err != nil || strings.TrimSpace(text) == "" {
		return "", fail(http.StatusUnprocessableEntity, "le contenu de ce fichier n'est pas lisible (analyse du contenu requise)")
	}
	return text, nil
}

// summarize résume un fichier que la personne a le droit de lire.
func (s *Server) summarize(w http.ResponseWriter, r *http.Request, u user) error {
	ctx := r.Context()
	c := s.aiConfig(ctx)
	if !c.On || c.URL == "" || c.Model == "" {
		return fail(http.StatusNotFound, "l'IA n'est pas disponible")
	}
	l, err := s.resolve(r, u, r.URL.Query().Get("path"), false)
	if err != nil {
		return err
	}
	text, err := s.documentText(ctx, l)
	if err != nil {
		return err
	}
	cut := false
	if utf8.RuneCountInString(text) > maxSummaryRunes {
		text, cut = string([]rune(text)[:maxSummaryRunes]), true
	}
	var language string
	s.DB.QueryRow(ctx, `SELECT language FROM users WHERE id = $1`, u.ID).Scan(&language)
	system := "Tu résumes des documents. Réponds de façon claire et concise, en quelques phrases ou une courte liste, " +
		"sans rien inventer. Réponds dans la langue dont le code est « " + cleanCode(language) + " »."
	if cut {
		system += " Le document est tronqué : précise-le."
	}
	select {
	case aiSlots <- struct{}{}:
		defer func() { <-aiSlots }()
	case <-ctx.Done():
		return nil
	}
	summary, err := s.chat(ctx, c, []chatMessage{{"system", system}, {"user", text}})
	if err != nil {
		return err
	}
	s.record(ctx, l.Space, l.Path, u.ID, "summarized", "")
	return writeJSON(w, http.StatusOK, map[string]any{"summary": summary, "truncated": cut})
}

func cleanCode(code string) string {
	if languageCode.MatchString(code) {
		return code
	}
	return "fr"
}

// aiModels liste les modèles proposés par le service configuré (administrateur).
func (s *Server) aiModels(w http.ResponseWriter, r *http.Request, _ user) error {
	c := s.aiConfig(r.Context())
	if c.URL == "" {
		return fail(http.StatusBadRequest, "renseignez d'abord l'adresse du service")
	}
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.URL+"/models", nil)
	if err != nil {
		return err
	}
	if c.Key != "" {
		req.Header.Set("Authorization", "Bearer "+c.Key)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return fail(http.StatusBadGateway, "le service d'IA ne répond pas")
	}
	defer res.Body.Close()
	var out struct {
		Data []struct{ ID string }
	}
	if res.StatusCode != http.StatusOK || json.NewDecoder(io.LimitReader(res.Body, 4<<20)).Decode(&out) != nil {
		return fail(http.StatusBadGateway, "liste des modèles indisponible")
	}
	names := []string{}
	for _, m := range out.Data {
		names = append(names, strings.TrimPrefix(m.ID, "models/"))
	}
	return writeJSON(w, http.StatusOK, names)
}

// validAIURL : une adresse http(s) sans identifiants ni paramètres.
func validAIURL(v string) error {
	if v == "" {
		return nil
	}
	u, err := url.Parse(v)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return errors.New("adresse du service d'IA invalide")
	}
	return nil
}

// upstreamReason extrait le motif d'un refus du service d'IA (objet ou liste d'objets « error »), sans le reste.
func upstreamReason(raw []byte) string {
	var one struct{ Error struct{ Message string } }
	var many []struct{ Error struct{ Message string } }
	msg := ""
	if json.Unmarshal(raw, &one) == nil {
		msg = one.Error.Message
	} else if json.Unmarshal(raw, &many) == nil && len(many) > 0 {
		msg = many[0].Error.Message
	}
	msg = strings.Join(strings.Fields(msg), " ")
	if msg == "" {
		return ""
	}
	if r := []rune(msg); len(r) > 200 {
		msg = string(r[:200]) + "…"
	}
	return " : " + msg
}

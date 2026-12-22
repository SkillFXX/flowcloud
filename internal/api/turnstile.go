package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const turnstileVerify = "https://challenges.cloudflare.com/turnstile/v0/siteverify"

// checkTurnstile vérifie le jeton de la vérification anti-robot, quand elle est active.
func (s *Server) checkTurnstile(r *http.Request, token string) error {
	_, secret, on := s.turnstile(r.Context())
	if !on {
		return nil
	}
	refused := fail(http.StatusBadRequest, "vérification anti-robot refusée, réessayez")
	if token == "" || len(token) > 4096 {
		return refused
	}
	endpoint := s.TurnstileURL
	if endpoint == "" {
		endpoint = turnstileVerify
	}
	ctx, cancel := context.WithTimeout(r.Context(), 8*time.Second)
	defer cancel()
	form := url.Values{"secret": {secret}, "response": {token}, "remoteip": {clientIP(r)}}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, strings.NewReader(form.Encode()))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return fail(http.StatusBadGateway, "vérification anti-robot injoignable")
	}
	defer res.Body.Close()
	var out struct{ Success bool }
	if json.NewDecoder(http.MaxBytesReader(nil, res.Body, 1<<16)).Decode(&out) != nil || !out.Success {
		return refused
	}
	return nil
}

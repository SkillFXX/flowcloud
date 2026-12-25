package api

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestUpdateCheck(t *testing.T) {
	calls := 0
	github := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		if r.URL.Path != "/repos/SkillFXX/flowcloud/compare/abc123...main" {
			t.Errorf("adresse : %s", r.URL.Path)
		}
		io.WriteString(w, `{"status":"ahead","ahead_by":3}`)
	}))
	defer github.Close()
	newClient, _ := setupTest(t, func(s *Server) { s.Revision, s.GitHub = "abc123", github.URL })
	admin := newClient()
	admin.want(204, "POST", "/api/setup", map[string]any{"email": "admin@test.fr", "password": "test-password-123"})
	for range 2 {
		if out := admin.want(200, "GET", "/api/update", nil); !strings.Contains(out, `"available":true,"count":3`) || !strings.Contains(out, `"revision":"abc123"`) || !strings.Contains(out, `"repository":"https://github.com/`) {
			t.Errorf("mise à jour : %s", out)
		}
	}
	if calls != 1 {
		t.Errorf("%d appels à GitHub, la réponse doit être gardée", calls)
	}
}

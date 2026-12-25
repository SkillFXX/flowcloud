package api

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/coder/websocket"
)

func TestLiveDraw(t *testing.T) {
	newClient, data := setupTest(t)
	alice, bob := newClient(), newClient()
	const pw = "test-password-123"
	alice.want(204, "POST", "/api/setup", map[string]any{"email": "alice@test.fr", "password": pw})
	alice.want(201, "POST", "/api/users", map[string]any{"email": "bob@test.fr", "password": pw})
	bob.want(204, "POST", "/api/login", map[string]any{"email": "bob@test.fr", "password": pw})
	os.WriteFile(filepath.Join(data, "files", "alice", "d.excalidraw"), []byte("{}"), 0o640)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	dial := func(c client, url, origin string) (*websocket.Conn, int) {
		h := http.Header{}
		if origin != "" {
			h.Set("Origin", origin)
		}
		conn, res, err := websocket.Dial(ctx, c.base+url, &websocket.DialOptions{HTTPClient: c.http, HTTPHeader: h})
		if err != nil {
			if res == nil {
				t.Fatal(err)
			}
			return nil, res.StatusCode
		}
		t.Cleanup(func() { conn.CloseNow() })
		return conn, 101
	}
	next := func(c *websocket.Conn, kind string) (m liveMessage) {
		t.Helper()
		for {
			_, raw, err := c.Read(ctx)
			if err != nil {
				t.Fatalf("en attente de %s : %v", kind, err)
			}
			m = liveMessage{}
			json.Unmarshal(raw, &m)
			if m.Type == kind {
				return m
			}
			if m.Type == "scene" {
				t.Fatalf("dessin inattendu : %s", raw)
			}
		}
	}
	say := func(c *websocket.Conn, s string) {
		t.Helper()
		if err := c.Write(ctx, websocket.MessageText, []byte(s)); err != nil {
			t.Fatal(err)
		}
	}
	own := "/api/spaces/1/draw?path=d.excalidraw"
	if _, code := dial(bob, own, ""); code != 404 {
		t.Errorf("bob sans partage : %d", code)
	}
	if _, code := dial(newClient(), own, ""); code != 401 {
		t.Errorf("anonyme : %d", code)
	}
	if _, code := dial(alice, own, "https://pirate.test"); code != 403 {
		t.Errorf("autre site : %d", code)
	}

	// Alice pilote ; bob, en lecture, reçoit mais n'envoie rien.
	alice.want(201, "POST", "/api/spaces/1/shares", map[string]any{"path": "d.excalidraw", "username": "bob"})
	a, _ := dial(alice, own, alice.base)
	next(a, "welcome")
	if !next(a, "peers").Leader {
		t.Error("la première à écrire doit piloter")
	}
	b, _ := dial(bob, "/api/spaces/p1/draw?path=", "")
	me := next(b, "welcome").ID
	if m := next(b, "peers"); m.Leader || len(m.Peers) != 2 {
		t.Errorf("bob : %+v", m)
	}
	if m := next(a, "join"); m.ID != me {
		t.Errorf("arrivée : %+v", m)
	}
	next(a, "peers")
	say(b, `{"type":"scene","data":"piraté"}`)
	say(a, `{"type":"scene","data":"trait"}`)
	if m := next(b, "scene"); string(m.Data) != `"trait"` {
		t.Errorf("reçu : %s", m.Data)
	}

	// Un second onglet d'alice prend la suite quand le premier est caché, puis quand il se ferme.
	a2, _ := dial(alice, own, "")
	if next(a2, "peers").Leader {
		t.Error("un seul pilote")
	}
	say(a, `{"type":"away","away":true}`)
	if !next(a2, "peers").Leader {
		t.Error("l'onglet visible doit piloter")
	}
	say(a2, `{"type":"away","away":true}`)
	next(a2, "peers")
	a2.CloseNow()
	for !next(a, "peers").Leader {
	}
}

package api

import (
	"bufio"
	"context"
	"io"
	"mime/quotedprintable"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"flowcloud/web"
)

// fakeSMTP garde les messages reçus, par destinataire.
type fakeSMTP struct {
	mu   sync.Mutex
	got  map[string][]string
	port int
}

func newSMTP(t *testing.T) *fakeSMTP {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { l.Close() })
	f := &fakeSMTP{got: map[string][]string{}, port: l.Addr().(*net.TCPAddr).Port}
	go func() {
		for {
			c, err := l.Accept()
			if err != nil {
				return
			}
			go f.serve(c)
		}
	}()
	return f
}

func (f *fakeSMTP) serve(c net.Conn) {
	defer c.Close()
	r := bufio.NewReader(c)
	say := func(s string) { io.WriteString(c, s+"\r\n") }
	say("220 essai")
	to := ""
	for {
		line, err := r.ReadString('\n')
		if err != nil {
			return
		}
		switch cmd := strings.ToUpper(line); {
		case strings.HasPrefix(cmd, "RCPT"):
			if to = line[strings.Index(line, "<")+1 : strings.Index(line, ">")]; to == "refuse@test.fr" {
				say("550 inconnu")
				continue
			}
			say("250 ok")
		case strings.HasPrefix(cmd, "DATA"):
			say("354 oui")
			var b strings.Builder
			for {
				l, err := r.ReadString('\n')
				if err != nil {
					return
				}
				if l == ".\r\n" {
					break
				}
				b.WriteString(l)
			}
			head, body, _ := strings.Cut(b.String(), "\r\n\r\n")
			text, _ := io.ReadAll(quotedprintable.NewReader(strings.NewReader(body)))
			f.mu.Lock()
			f.got[to] = append(f.got[to], head+"\n\n"+strings.ReplaceAll(string(text), "\r\n", "\n"))
			f.mu.Unlock()
			say("250 reçu")
		case strings.HasPrefix(cmd, "QUIT"):
			say("221 au revoir")
			return
		default:
			say("250 ok")
		}
	}
}

func (f *fakeSMTP) take(to string) []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := f.got[to]
	delete(f.got, to)
	return out
}

func TestNotifications(t *testing.T) {
	var server *Server
	newClient, data := setupTest(t, func(s *Server) { server = s; s.Locales = web.Locales() })
	alice, bob := newClient(), newClient()
	smtp := newSMTP(t)
	ctx := context.Background()
	const pw = "test-password-123"
	alice.want(204, "POST", "/api/setup", map[string]any{"email": "alice@test.fr", "password": pw})
	for _, e := range []string{"bob@test.fr", "refuse@test.fr"} {
		alice.want(201, "POST", "/api/users", map[string]any{"email": e, "password": pw})
	}
	bob.want(204, "POST", "/api/login", map[string]any{"email": "bob@test.fr", "password": pw})
	bob.want(204, "PUT", "/api/account/preferences", map[string]any{"theme": "auto", "language": "en"})
	root := filepath.Join(data, "files", "alice")
	os.MkdirAll(filepath.Join(root, "Secret", "Projet"), 0o750)
	os.WriteFile(filepath.Join(root, "Secret", "Projet", "plan.md"), []byte("un"), 0o640)
	send := func(later time.Duration) {
		t.Helper()
		if err := server.sendDue(ctx, time.Now().Add(later)); err != nil {
			t.Fatal(err)
		}
	}
	share := func(who string) {
		t.Helper()
		alice.want(201, "POST", "/api/spaces/1/shares", map[string]any{"path": "Secret/Projet", "username": who, "canWrite": true})
	}

	alice.want(400, "POST", "/api/mail/test", nil)
	bob.want(403, "POST", "/api/mail/test", nil)
	conf := map[string]any{"mail": true, "mailHost": "127.0.0.1", "mailPort": smtp.port, "mailSecurity": "none",
		"mailFrom": "FlowCloud <cloud@test.fr>", "mailPassword": "tres-secret", "siteURL": "https://cloud.test/"}
	alice.want(400, "PUT", "/api/settings", with(map[string]any{"mailFrom": "pas une adresse"}))
	alice.want(204, "PUT", "/api/settings", with(conf))
	if out := alice.want(200, "GET", "/api/settings", nil); strings.Contains(out, "tres-secret") || !strings.Contains(out, `"mailPasswordSet":true`) {
		t.Errorf("réglages : %s", out)
	}
	alice.want(204, "POST", "/api/mail/test", nil)
	if got := smtp.take("alice@test.fr"); len(got) != 1 || !strings.Contains(got[0], "FlowCloud peut envoyer") {
		t.Errorf("essai : %q", got)
	}

	// Partage : annoncé après une minute, dans la langue du compte, sans dévoiler le dossier parent. Un
	// destinataire refusé par le serveur n'empêche pas les autres.
	share("refuse")
	share("bob")
	send(0)
	if got := smtp.take("bob@test.fr"); len(got) != 0 {
		t.Errorf("trop tôt : %q", got)
	}
	send(2 * time.Minute)
	got := smtp.take("bob@test.fr")
	if len(got) != 1 || !strings.Contains(got[0], "alice shared “Projet” with you") || !strings.Contains(got[0], "https://cloud.test/?path=&space=p2&view=shared") || strings.Contains(got[0], "Secret") {
		t.Fatalf("partage : %q", got)
	}
	// Modifications : un seul e-mail pour plusieurs enregistrements, jamais à leur auteur.
	bob.want(204, "PUT", "/api/spaces/p2/text?path=plan.md", "deux")
	bob.want(204, "PUT", "/api/spaces/p2/text?path=plan.md", "trois")
	send(2 * time.Minute)
	if got := smtp.take("alice@test.fr"); len(got) != 0 {
		t.Errorf("avant le calme : %q", got)
	}
	send(20 * time.Minute)
	if got := smtp.take("alice@test.fr"); len(got) != 1 || strings.Count(got[0], "bob a modifié « plan.md »") != 1 {
		t.Errorf("modification : %q", got)
	}
	if got := smtp.take("bob@test.fr"); len(got) != 0 {
		t.Errorf("l'auteur ne s'écrit pas : %q", got)
	}
	// Partage retiré avant l'envoi, ou notifications coupées : rien ne part.
	alice.want(204, "PUT", "/api/spaces/1/text?path=Secret/Projet/plan.md", "quatre")
	alice.want(204, "DELETE", "/api/shares/2", nil)
	send(20 * time.Minute)
	share("bob")
	bob.want(204, "PUT", "/api/account/mail", map[string]any{"shares": true, "changes": false})
	send(2 * time.Minute)
	smtp.take("bob@test.fr")
	alice.want(204, "PUT", "/api/spaces/1/text?path=Secret/Projet/plan.md", "cinq")
	send(20 * time.Minute)
	if got := smtp.take("bob@test.fr"); len(got) != 0 {
		t.Errorf("rien n'était attendu : %q", got)
	}
}

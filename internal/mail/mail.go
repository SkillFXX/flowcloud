// Package mail envoie des e-mails en texte simple par un serveur SMTP.
package mail

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/tls"
	"encoding/hex"
	"errors"
	"fmt"
	"mime"
	"mime/quotedprintable"
	"net"
	"net/mail"
	"net/smtp"
	"strconv"
	"strings"
	"time"
)

type Config struct {
	Host     string
	Port     int
	Security string // starttls (exigé), tls (dès la connexion) ou none
	User     string
	Password string
	From     string // « adresse » ou « Nom <adresse> »
}

// ErrRecipient : le serveur refuse ce destinataire ou ce message ; les autres peuvent passer.
var ErrRecipient = errors.New("message refusé")

// Send envoie un message à une seule adresse.
func (c Config) Send(ctx context.Context, to, subject, text string) error {
	from, err := mail.ParseAddress(c.From)
	if err != nil {
		return errors.New("adresse d'expéditeur invalide")
	}
	rcpt, err := mail.ParseAddress(to)
	if err != nil {
		return fmt.Errorf("%w : adresse invalide", ErrRecipient)
	}
	msg, err := message(from, rcpt, subject, text)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	addr := net.JoinHostPort(c.Host, strconv.Itoa(c.Port))
	secure := &tls.Config{ServerName: c.Host, MinVersion: tls.VersionTLS12}
	var conn net.Conn
	if c.Security == "tls" {
		conn, err = (&tls.Dialer{Config: secure}).DialContext(ctx, "tcp", addr)
	} else {
		conn, err = (&net.Dialer{}).DialContext(ctx, "tcp", addr)
	}
	if err != nil {
		return err
	}
	defer conn.Close()
	deadline, _ := ctx.Deadline()
	conn.SetDeadline(deadline)
	client, err := smtp.NewClient(conn, c.Host)
	if err != nil {
		return err
	}
	defer client.Close()
	if c.Security == "starttls" {
		if ok, _ := client.Extension("STARTTLS"); !ok {
			return errors.New("ce serveur ne propose pas STARTTLS")
		}
		if err := client.StartTLS(secure); err != nil {
			return err
		}
	}
	if c.User != "" {
		// PlainAuth refuse d'envoyer le mot de passe en clair, sauf vers la machine elle-même.
		auth := smtp.PlainAuth("", c.User, c.Password, c.Host)
		if ok, methods := client.Extension("AUTH"); ok && !strings.Contains(methods, "PLAIN") && strings.Contains(methods, "LOGIN") {
			auth = &loginAuth{c.User, c.Password}
		}
		if err := client.Auth(auth); err != nil {
			return err
		}
	}
	if err := client.Mail(from.Address); err != nil {
		return err
	}
	if err := client.Rcpt(rcpt.Address); err != nil {
		return fmt.Errorf("%w : %v", ErrRecipient, err)
	}
	w, err := client.Data()
	if err != nil {
		return err
	}
	if _, err := w.Write(msg); err != nil {
		return err
	}
	if err := w.Close(); err != nil {
		return fmt.Errorf("%w : %v", ErrRecipient, err)
	}
	client.Quit() // le message est déjà accepté
	return nil
}

func message(from, to *mail.Address, subject, text string) ([]byte, error) {
	id := make([]byte, 12)
	rand.Read(id)
	_, domain, _ := strings.Cut(from.Address, "@")
	var b bytes.Buffer
	// Un nom de fichier peut contenir un retour à la ligne : il ne doit pas créer d'en-tête.
	subject = strings.Join(strings.Fields(subject), " ")
	for _, h := range [][2]string{{"From", from.String()}, {"To", to.String()}, {"Subject", mime.QEncoding.Encode("utf-8", subject)},
		{"Date", time.Now().Format(time.RFC1123Z)}, {"Message-ID", "<" + hex.EncodeToString(id) + "@" + domain + ">"},
		{"Auto-Submitted", "auto-generated"}, {"MIME-Version", "1.0"},
		{"Content-Type", "text/plain; charset=utf-8"}, {"Content-Transfer-Encoding", "quoted-printable"}} {
		b.WriteString(h[0] + ": " + h[1] + "\r\n")
	}
	b.WriteString("\r\n")
	q := quotedprintable.NewWriter(&b)
	if _, err := q.Write([]byte(strings.ReplaceAll(text, "\n", "\r\n"))); err != nil {
		return nil, err
	}
	return b.Bytes(), q.Close()
}

// loginAuth : la méthode LOGIN, la seule de certains serveurs.
type loginAuth struct{ user, password string }

func (a *loginAuth) Start(server *smtp.ServerInfo) (string, []byte, error) {
	if !server.TLS {
		return "", nil, errors.New("connexion non chiffrée")
	}
	return "LOGIN", nil, nil
}

func (a *loginAuth) Next(challenge []byte, more bool) ([]byte, error) {
	if !more {
		return nil, nil
	}
	switch strings.ToLower(strings.TrimSpace(string(challenge))) {
	case "username:":
		return []byte(a.user), nil
	case "password:":
		return []byte(a.password), nil
	}
	return nil, errors.New("demande inattendue du serveur")
}

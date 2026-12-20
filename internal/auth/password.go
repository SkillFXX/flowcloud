// Package auth gère les mots de passe et les jetons de session.
package auth

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"strings"

	"golang.org/x/crypto/argon2"
)

const (
	argonTime    = 2
	argonMemory  = 19 * 1024
	argonThreads = 1
)

var b64 = base64.RawStdEncoding

// Chaque calcul prend 19 Mo : en limiter le nombre simultané évite qu'une rafale de
// connexions sature la mémoire.
var slots = make(chan struct{}, 4)

func derive(password string, salt []byte) []byte {
	slots <- struct{}{}
	defer func() { <-slots }()
	return argon2.IDKey([]byte(password), salt, argonTime, argonMemory, argonThreads, 32)
}

func HashPassword(password string) string {
	salt := random(16)
	key := derive(password, salt)
	return b64.EncodeToString(salt) + "$" + b64.EncodeToString(key)
}

func CheckPassword(hash, password string) bool {
	s, k, ok := strings.Cut(hash, "$")
	if !ok {
		return false
	}
	salt, err1 := b64.DecodeString(s)
	want, err2 := b64.DecodeString(k)
	if err1 != nil || err2 != nil {
		return false
	}
	got := derive(password, salt)
	return subtle.ConstantTimeCompare(got, want) == 1
}

// NewToken renvoie un jeton aléatoire et l'empreinte à stocker.
func NewToken() (string, []byte) {
	t := base64.RawURLEncoding.EncodeToString(random(32))
	return t, HashToken(t)
}

func HashToken(t string) []byte {
	h := sha256.Sum256([]byte(t))
	return h[:]
}

func random(n int) []byte {
	b := make([]byte, n)
	rand.Read(b) // ne renvoie jamais d'erreur depuis Go 1.24
	return b
}

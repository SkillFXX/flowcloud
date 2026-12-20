package api

import "testing"

func TestEmailAccounts(t *testing.T) {
	newClient, _ := setupTest(t)
	admin, bob := newClient(), newClient()
	const pw = "test-password-123"
	admin.want(400, "POST", "/api/setup", map[string]any{"password": pw})
	admin.want(204, "POST", "/api/setup", map[string]any{"email": "Jean.Dupont@test.fr", "name": "Jean", "password": pw})
	// Deux adresses au même début : deux dossiers distincts. Une adresse ne sert qu'une fois.
	admin.want(201, "POST", "/api/users", map[string]any{"email": "jean.dupont@autre.fr", "password": pw})
	admin.want(409, "POST", "/api/users", map[string]any{"email": "jean.dupont@TEST.fr", "password": pw})
	bob.want(204, "POST", "/api/login", map[string]any{"email": "JEAN.DUPONT@autre.fr", "password": pw})
	// L'identifiant interne ne sert pas à se connecter.
	newClient().want(401, "POST", "/api/login", map[string]any{"email": "jean.dupont", "password": pw})

	// Changer d'adresse demande le mot de passe ; on ne peut ni la vider ni prendre celle d'un autre.
	bob.want(400, "PUT", "/api/account", map[string]any{"email": "bob@test.fr"})
	bob.want(400, "PUT", "/api/account", map[string]any{"email": "", "password": pw})
	bob.want(409, "PUT", "/api/account", map[string]any{"email": "jean.dupont@test.fr", "password": pw})
	bob.want(204, "PUT", "/api/account", map[string]any{"email": "bob@test.fr", "password": pw})
	bob.want(204, "PUT", "/api/account", map[string]any{"email": "bob@test.fr", "name": "Bob"})
	newClient().want(204, "POST", "/api/login", map[string]any{"email": "bob@test.fr", "password": pw})
	newClient().want(401, "POST", "/api/login", map[string]any{"email": "jean.dupont@autre.fr", "password": pw})
}

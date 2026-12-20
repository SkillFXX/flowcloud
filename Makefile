# Développement. Pour installer FlowCloud, voir README.md (compose.yaml).
DEV = docker compose -f compose.dev.yaml
TEST_DB = postgres://flowcloud:flowcloud-dev-only@127.0.0.1:5433/flowcloud_test?sslmode=disable

tika:
	$(DEV) up -d tika
db:
	$(DEV) up -d --wait db
web:
	cd web && npm install && npm run build && touch build/.gitkeep
tools:
	docker build -q -t flowcloud-tools -f Dockerfile.dev .
# Le binaire est construit ici puis exécuté dans le conteneur qui a les outils photo et vidéo.
run: db tika web tools
	CGO_ENABLED=0 go build -o flowcloud ./cmd/flowcloud
	HOST_UID=$$(id -u) HOST_GID=$$(id -g) $(DEV) run --rm app
test: db tools
	-$(DEV) exec -T db createdb -U flowcloud flowcloud_test 2>/dev/null
	FLOWCLOUD_TEST_DB='$(TEST_DB)' CGO_ENABLED=0 go test -exec $(CURDIR)/dev/in-tools.sh ./cmd/... ./internal/...
# Vérifie les fichiers de langue de l'interface (voir CONTRIBUTING.md).
locales:
	python3 dev/locales.py
.PHONY: tika db web tools run test locales

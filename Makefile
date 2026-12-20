TEST_DB = postgres://flowcloud:flowcloud-dev-only@127.0.0.1:5433/flowcloud_test?sslmode=disable

tika:
	docker compose up -d tika
db:
	docker compose up -d --wait db
web:
	cd web && npm install && npm run build && touch build/.gitkeep
tools:
	docker build -q -t flowcloud-tools -f Dockerfile.dev .
# Le binaire est construit ici puis exécuté dans le conteneur qui a les outils photo et vidéo.
run: db tika web tools
	CGO_ENABLED=0 go build -o flowcloud ./cmd/flowcloud
	HOST_UID=$$(id -u) HOST_GID=$$(id -g) docker compose run --rm app
test: db tools
	-docker compose exec -T db createdb -U flowcloud flowcloud_test 2>/dev/null
	FLOWCLOUD_TEST_DB='$(TEST_DB)' CGO_ENABLED=0 go test -exec $(CURDIR)/dev/in-tools.sh ./cmd/... ./internal/...
.PHONY: tika db web tools run test

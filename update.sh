#!/bin/sh
# Met à jour une installation Docker : sauvegarde la base, récupère le code, reconstruit, relance.
set -eu
cd "$(dirname "$0")"

echo "Sauvegarde de la base…"
(umask 077 && docker compose exec -T db pg_dump -U flowcloud -Fc flowcloud >sauvegarde-avant-mise-a-jour.dump)

git pull --ff-only
# Tika est devenu facultatif (profil « tika ») : une installation existante le garde.
if [ -f .env ] && ! grep -q '^TIKA_URL=' .env && ! grep -q '^COMPOSE_PROFILES=.*tika' .env; then
	if grep -q '^COMPOSE_PROFILES=' .env; then
		sed -i 's/^COMPOSE_PROFILES=\(.*\)$/COMPOSE_PROFILES=\1,tika/; s/^COMPOSE_PROFILES=,/COMPOSE_PROFILES=/' .env
	else
		echo 'COMPOSE_PROFILES=tika' >>.env
	fi
	echo "Profil « tika » ajouté à .env (recherche dans le contenu conservée)."
fi
docker compose build app

# OnlyOffice enregistre les documents ouverts avant d'être relancé.
if [ -n "$(docker compose ps -q onlyoffice 2>/dev/null)" ]; then
	echo "Enregistrement des documents ouverts…"
	docker compose exec -T onlyoffice documentserver-prepare4shutdown.sh >/dev/null || true
fi

docker compose up -d
# Relancés pour relire leur configuration et sortir de l'arrêt préparé.
if [ -n "$(docker compose ps -q tika 2>/dev/null)" ]; then
	docker compose restart tika
fi
if [ -n "$(docker compose ps -q onlyoffice 2>/dev/null)" ]; then
	docker compose restart onlyoffice
fi
echo "FlowCloud est à jour."

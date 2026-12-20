#!/bin/sh
# Met à jour une installation Docker : sauvegarde la base, récupère le code, reconstruit, relance.
set -eu
cd "$(dirname "$0")"

echo "Sauvegarde de la base…"
(umask 077 && docker compose exec -T db pg_dump -U flowcloud -Fc flowcloud >sauvegarde-avant-mise-a-jour.dump)

git pull --ff-only
docker compose build app

# OnlyOffice enregistre les documents ouverts avant d'être relancé.
if [ -n "$(docker compose ps -q onlyoffice 2>/dev/null)" ]; then
	echo "Enregistrement des documents ouverts…"
	docker compose exec -T onlyoffice documentserver-prepare4shutdown.sh >/dev/null || true
fi

docker compose up -d
# Relancés pour relire leur configuration et sortir de l'arrêt préparé.
docker compose restart tika
if [ -n "$(docker compose ps -q onlyoffice 2>/dev/null)" ]; then
	docker compose restart onlyoffice
fi
echo "FlowCloud est à jour."

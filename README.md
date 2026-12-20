# FlowCloud

Cloud personnel auto-hébergé pour la famille et les amis : fichiers, partages, édition de documents
avec OnlyOffice, recherche dans le contenu (avec OCR) et photothèque.

Vos fichiers restent des fichiers ordinaires dans des dossiers. La base de données ne retient que ce
qui les entoure : comptes, groupes, partages, albums, corbeille, index de recherche.

> Projet jeune : aucun audit de sécurité n'a encore été fait. Gardez des sauvegardes.

## Ce qu'il faut

- un serveur Linux avec Docker et Docker Compose (dans un conteneur LXC Proxmox, activer « nesting ») ;
- quelques Go libres pour les images, et de la mémoire : la lecture des documents (Tika) peut
  utiliser jusqu'à 1,5 Go ;
- pour l'accès depuis l'extérieur, un reverse proxy avec HTTPS ;
- facultatif : un serveur OnlyOffice Document Server.

## Installation

Dans le dossier de FlowCloud :

```bash
cp .env.example .env
```

Compléter `.env`. `DB_PASSWORD` est obligatoire :

```bash
openssl rand -hex 24
```

`PUID` et `PGID` sont ceux de l'utilisateur à qui appartiendront les fichiers (`id -u`, `id -g`).
Créer ensuite le dossier des données (`DATA_DIR`) à son nom **avant le premier lancement**, sinon
Docker le crée au nom de `root` et FlowCloud ne peut pas y écrire :

```bash
sudo install -d -o "$(id -u)" -g "$(id -g)" /srv/flowcloud-data
```

Lancer (la première fois, la construction prend plusieurs minutes) :

```bash
docker compose up -d --build
```

Ouvrir `http://adresse-du-serveur:8090` et **créer tout de suite le compte administrateur** : tant
qu'il n'existe pas, la première personne qui ouvre la page devient administrateur. Ne publiez le
site sur Internet qu'ensuite.

## Accès depuis l'extérieur

Faire pointer le reverse proxy (HTTPS) vers le port 8090. Il doit transmettre `X-Forwarded-Proto`
et `X-Forwarded-For` (Nginx Proxy Manager le fait) et accepter des requêtes d'au moins 10 Mo : les
fichiers sont envoyés par morceaux de 8 Mo.

## OnlyOffice

Renseigner les trois variables dans `.env` :

- `ONLYOFFICE_URL` : adresse du Document Server ;
- `ONLYOFFICE_JWT_SECRET` : son secret JWT ;
- `FLOWCLOUD_PUBLIC_URL` : adresse de FlowCloud, que le Document Server doit pouvoir joindre.

Puis `docker compose up -d`.

## Sauvegarde

Il faut **les deux** : le dossier des données et la base. Sans la base, les fichiers sont intacts
mais comptes, partages et albums sont perdus.

```bash
docker compose exec -T db pg_dump -U flowcloud -Fc flowcloud > flowcloud.dump
```

Puis copier `flowcloud.dump`, `.env` et le dossier `DATA_DIR` ailleurs que sur ce serveur.
Pour une copie parfaitement cohérente, arrêter FlowCloud pendant la sauvegarde
(`docker compose stop app`, puis `docker compose start app`).

## Restauration

Remettre `.env` et le dossier des données, puis, dans l'ordre :

```bash
docker compose up -d --wait db
```

```bash
docker compose exec -T db pg_restore -U flowcloud -d flowcloud --clean --if-exists < flowcloud.dump
```

```bash
docker compose up -d --build
```

## Mise à jour

1. Faire une sauvegarde.
2. Mettre la nouvelle version dans un **nouveau dossier** et y copier `.env`.
3. Depuis ce dossier : `docker compose up -d --build`.

La base et les fichiers sont conservés : la base appartient au projet Docker `flowcloud`, quel que
soit le dossier, et les fichiers restent dans `DATA_DIR` (à garder en dehors du code). La base
s'adapte toute seule au démarrage. Pour revenir en arrière, restaurer la sauvegarde avec
l'ancienne version.

## En cas de problème

```bash
docker compose logs --tail 100 app
```

- « permission denied » au démarrage : le dossier des données n'appartient pas à `PUID:PGID`.
- La recherche ne trouve pas un document : OnlyOffice n'enregistre que quelques secondes après sa
  fermeture ; un fichier déposé à la main sur le disque est détecté en moins de 10 minutes.

## Développement

`make db`, `make run` (http://localhost:8090) et `make test` utilisent `compose.dev.yaml`.

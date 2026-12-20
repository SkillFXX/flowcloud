# FlowCloud

Cloud personnel auto-hébergé pour la famille et les amis : fichiers, partages, édition de documents
avec OnlyOffice, recherche dans le contenu (avec OCR) et photothèque.

Vos fichiers restent des fichiers ordinaires dans des dossiers. La base de données ne retient que ce
qui les entoure : comptes, groupes, partages, albums, corbeille, index de recherche.

> Projet jeune : aucun audit de sécurité n'a encore été fait. Gardez des sauvegardes.

## Ce qu'il faut

- un serveur Linux avec Docker et Docker Compose (dans un conteneur LXC Proxmox, activer « nesting ») ;
- une dizaine de Go libres pour les images ;
- de la mémoire : environ 1 Go au repos lors de nos essais, davantage à l'usage (OCR, édition).
  Prévoyez 4 Go ;
- pour l'accès depuis l'extérieur, un reverse proxy avec HTTPS.

## Installation

```bash
git clone https://github.com/SkillFXX/flowcloud.git
```

Puis, dans le dossier `flowcloud` :

```bash
cp .env.example .env
```

Compléter `.env`. `DB_PASSWORD` est obligatoire :

```bash
openssl rand -hex 24
```

FlowCloud tourne avec l'utilisateur `PUID:PGID` (1000 par défaut), à qui doit appartenir le dossier
des données (`DATA_DIR`). Le créer **avant le premier lancement**, avec les mêmes numéros que dans
`.env`, sinon FlowCloud ne peut pas y écrire et redémarre en boucle :

```bash
sudo install -d -o 1000 -g 1000 /srv/flowcloud-data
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

## OnlyOffice (édition des documents)

OnlyOffice est installé avec FlowCloud. Il reste à renseigner deux lignes dans `.env` :

- `ONLYOFFICE_JWT_SECRET` : un secret nouveau (`openssl rand -hex 32`) ;
- `ONLYOFFICE_URL` : son adresse **vue par le navigateur**. Sur le réseau local,
  `http://adresse-du-serveur:8091`. Depuis Internet, il lui faut son propre nom de domaine en HTTPS
  (par exemple `bureau.exemple.fr`), que le reverse proxy envoie vers le port 8091, avec la prise en
  charge des WebSockets. Un FlowCloud en HTTPS ne peut pas ouvrir un OnlyOffice en HTTP.

FlowCloud et OnlyOffice se parlent par le réseau interne de Docker : il n'y a rien d'autre à régler.
Son premier démarrage prend une ou deux minutes.

**Utiliser un OnlyOffice existant :** dans `.env`, laisser `COMPOSE_PROFILES` vide, donner son
adresse et son secret, ajouter `ONLYOFFICE_INTERNAL_URL=` (vide) et mettre dans
`FLOWCLOUD_PUBLIC_URL` l'adresse à laquelle il peut joindre FlowCloud.

**Sans édition :** laisser `COMPOSE_PROFILES`, `ONLYOFFICE_URL` et `ONLYOFFICE_JWT_SECRET` vides.

## Processeur et traitements

Les traitements en arrière-plan attendent leur tour dans la base : un redémarrage ne perd rien.

- Photos et vidéos : **Paramètres → Administration → Maintenance** règle le nombre traitées en même
  temps, les cœurs par tâche (par défaut la moitié de ceux du serveur), la conversion des vidéos et
  l'analyse des documents. On y voit aussi la file d'attente.
- OCR : il tourne dans le conteneur `tika`, un document à la fois. `OCR_THREADS` (1 par défaut) et
  `TIKA_CPUS` (0 = sans limite) dans `.env`, puis `docker compose up -d`.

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
2. Récupérer la nouvelle version : `git pull` dans le dossier `flowcloud`.
3. Fermer les documents ouverts, puis faire enregistrer OnlyOffice :
   `docker compose exec onlyoffice documentserver-prepare4shutdown.sh`.
4. `docker compose up -d --build`.

La base et les fichiers sont conservés : la base appartient au projet Docker `flowcloud`, quel que
soit le dossier du code, et les fichiers restent dans `DATA_DIR` (à garder en dehors du code). La base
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

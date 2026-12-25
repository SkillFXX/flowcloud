<p align="center"><img src="web/static/favicon.svg" width="96" alt="Logo de FlowCloud"></p>

# FlowCloud

Cloud personnel auto-hébergé pour la famille et les amis : fichiers, partages, édition de documents
avec OnlyOffice et recherche dans le contenu (avec OCR).

Vos fichiers restent des fichiers ordinaires dans des dossiers. La base de données ne retient que ce
qui les entoure : comptes, groupes, partages, corbeille, index de recherche.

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
./install.sh
```

Le script demande le dossier des fichiers, le port et les services voulus, puis installe tout. Rien n'est obligatoire :
sans service, FlowCloud tourne seul avec sa base. La construction prend plusieurs minutes la première fois.

Ouvrir `http://adresse-du-serveur:8090` et **créer tout de suite le compte administrateur** : tant
qu'il n'existe pas, la première personne qui ouvre la page devient administrateur. Ne publiez le
site sur Internet qu'ensuite.

**Plus tard :** relancer `./install.sh` pour mettre à jour, ajouter ou retirer des services, ou changer le port.

**Sans le script :** copier `.env.example` en `.env`, le remplir, créer le dossier `DATA_DIR` au nom de `PUID:PGID`, puis
`docker compose up -d --build`.

## Accès depuis l'extérieur

Faire pointer le reverse proxy (HTTPS) vers le port 8090. Il doit transmettre `X-Forwarded-Proto`
et `X-Forwarded-For` (Nginx Proxy Manager le fait) et accepter des requêtes d'au moins 10 Mo : les
fichiers sont envoyés par morceaux de 8 Mo. Pour dessiner à plusieurs en direct, il doit aussi laisser passer les
WebSockets (« Websockets Support » dans Nginx Proxy Manager) ; sans elles, chacun dessine seul.

## Services et fonctions

Deux endroits, deux rôles :

- **`./install.sh`** (fichier `.env`) : ce qui est **installé** sur le serveur ;
- **Administration**, dans le site : ce qui est **activé**, et tous les réglages.

| Fonction | À installer |
|---|---|
| Édition des documents et leurs vignettes | OnlyOffice |
| Recherche dans le contenu, OCR | Tika |
| Intelligence artificielle | Ollama, ou rien avec un service distant (Gemini, ChatGPT, compatible OpenAI) |
| Dessins, WebDAV, e-mails, anti-robot | rien |

Une fonction dont le service manque est cachée pour tout le monde. Désactiver une fonction ne supprime rien, mais
n'arrête pas son service : pour libérer sa mémoire, le retirer avec `./install.sh`. Les données du service sont gardées.

**Anti-robot (Cloudflare Turnstile) :** clé de site et clé secrète du tableau de bord Cloudflare. Si Cloudflare est injoignable,
plus personne ne peut se connecter : mettre `FLOWCLOUD_TURNSTILE=off` dans `.env` et lancer `docker compose up -d`.

**Intelligence artificielle :** le module résume un fichier (menu d'un fichier → « Résumer »), à partir du texte du
fichier ou de celui qu'a extrait Tika. L'administrateur choisit le fournisseur (Ollama, Google Gemini, OpenAI ou
tout service compatible OpenAI), l'adresse, la clé d'API et le modèle. Pour une IA locale, installer Ollama
avec `./install.sh`, qui propose aussi les modèles. Avec un service distant, le contenu des fichiers résumés lui est envoyé.

**Recherche par le sens** (facultative, dans le module IA) : retrouve un document par son sujet, sans ses mots exacts. Elle
demande le module de recherche dans le contenu et un modèle d'« embeddings » : `bge-m3` pour Ollama
(`docker compose exec ollama ollama pull bge-m3`), `gemini-embedding-001` pour Gemini, `text-embedding-3-small` pour OpenAI.
Le texte de **tous** les documents est envoyé au service choisi : avec un service distant, il sort de chez vous.

**Notifications par e-mail :** l'administrateur donne un serveur SMTP, un expéditeur et l'adresse du site, puis s'envoie un
essai. Chacun reçoit alors ce qu'on partage avec lui et les changements dans les fichiers partagés (regroupés), et choisit
ce qu'il veut dans Paramètres → Préférences.

**Vignettes des documents :** avec OnlyOffice, les documents, tableurs et présentations ont un aperçu de leur première page.
Ils sont préparés en arrière-plan, un à la fois.

## Corbeille et versions précédentes

La corbeille se vide toute seule après 30 jours. Un fichier remplacé ou modifié dans FlowCloud garde ses versions
précédentes pendant 30 jours (20 au plus par fichier) : menu du fichier → Détails → Versions. Les deux durées se règlent dans
Administration → Stockage. Les versions comptent dans le quota, mais les plus anciennes s'effacent d'elles-mêmes si
la place manque. Une modification faite directement sur le disque ne crée pas de version.

## Installer l'application

FlowCloud s'installe comme une application, sur ordinateur et sur téléphone. Il faut être en HTTPS.

- Edge, Chrome : Paramètres → Préférences → « Installer FlowCloud », ou le menu du navigateur.
- iPhone, iPad : dans Safari, Partager → « Sur l'écran d'accueil ».

Les fichiers restent en ligne : sans connexion, ils ne s'ouvrent pas.

## WebDAV

Désactivé par défaut. Une fois activé (Administration → Connexion et accès), chacun monte ses fichiers
sur son ordinateur ou son téléphone à l'adresse `https://votre-domaine/dav/` (ou `http://adresse-du-serveur:8090/dav/`) :

- identifiant : l'adresse e-mail du compte ; mot de passe : celui du compte ;
- la racine est « Mes fichiers », avec en plus un dossier **Partagés avec moi** (les dossiers et fichiers que
  d'autres ont partagés, en lecture ou en modification selon le partage). Son nom suit la langue du compte (« Shared with me » en anglais, `webdav.shared_folder` dans les traductions) ;
- supprimer envoie à la corbeille, le quota s'applique, et l'historique et les partages suivent comme sur le site ;
- Windows (« Connecter un lecteur réseau ») n'accepte le mot de passe en clair que sur HTTPS, sauf réglage du
  registre ; macOS (Finder → Se connecter au serveur), Nextcloud, rclone, Cyberduck et les clients mobiles conviennent.

Derrière un reverse proxy, laisser passer les méthodes `PROPFIND`, `MKCOL`, `MOVE`, `COPY`, `LOCK`… et ne pas
limiter la taille des envois (nginx : `client_max_body_size 0;` et `proxy_request_buffering off;`).

## OnlyOffice (édition des documents)

L'installer avec `./install.sh`, puis enregistrer son adresse **vue par le navigateur** dans Administration → Documents :

- sur le réseau local, `http://adresse-du-serveur:8091` ;
- depuis Internet, il lui faut son propre nom de domaine en HTTPS (par exemple `bureau.exemple.fr`), que le reverse proxy
  envoie vers le port 8091, avec la prise en charge des WebSockets. Un FlowCloud en HTTPS ne peut pas ouvrir un OnlyOffice en HTTP.

FlowCloud et OnlyOffice se parlent par le réseau interne de Docker : il n'y a rien d'autre à régler.
Son premier démarrage prend une ou deux minutes.

**Utiliser un OnlyOffice existant :** ne pas l'installer avec le script. Dans `.env`, donner son secret
(`ONLYOFFICE_JWT_SECRET`) et l'adresse à laquelle il peut joindre FlowCloud (`FLOWCLOUD_PUBLIC_URL`), lancer
`docker compose up -d`, puis enregistrer son adresse dans l'administration.

**Sans édition :** voir « Modules » ci-dessus.

## Processeur et traitements

Les traitements en arrière-plan attendent leur tour dans la base : un redémarrage ne perd rien.
Tout se règle dans **Administration → Recherche** : lecture des
documents, OCR et ses langues. On y voit aussi la file d'attente.

## Sauvegarde

Il faut **les deux** : le dossier des données et la base. Sans la base, les fichiers sont intacts
mais comptes et partages sont perdus.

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

Quand une version plus récente est publiée, l'administrateur en est prévenu en bas de la barre
latérale (désactivable dans Administration → Mises à jour). Sur le serveur, dans le dossier de FlowCloud :

```bash
./install.sh update
```

Le script sauvegarde la base (dans `sauvegardes/`, les trois dernières sont gardées), récupère le code avec git, fait
enregistrer les documents ouverts, reconstruit et relance. La base et les fichiers sont conservés ; la base s'adapte toute
seule au démarrage. Pour revenir en arrière, restaurer la sauvegarde avec l'ancienne version. `./update.sh` fait la même chose.

**Depuis une version avec photothèque :** FlowCloud ne gère plus les photos à part (des outils comme
[Immich](https://immich.app) le font mieux). Au premier démarrage, « Mes photos » devient le dossier `Photos`
de « Mes fichiers » et les galeries y deviennent des sous-dossiers, partagés avec les mêmes personnes. Les
albums ne sont pas repris. Si un compte n'a pas pu être repris, ses photos restent dans `photos/` (dossier des données),
la raison est dans les journaux et FlowCloud réessaie à chaque démarrage.

L'avis et le script supposent une installation faite avec `git clone`. Avec une copie de l'archive,
remplacer le dossier par un clone et y remettre le fichier `.env`.

## En cas de problème

```bash
docker compose logs --tail 100 app
```

- « permission denied » au démarrage : le dossier des données n'appartient pas à `PUID:PGID`.
- La recherche ne trouve pas un document : OnlyOffice n'enregistre que quelques secondes après sa
  fermeture ; un fichier déposé à la main sur le disque est détecté en moins de 10 minutes.
- Un résultat de recherche n'ouvre pas le PDF à la bonne page : il a été analysé par une ancienne version. Dans
  Administration → Recherche, « Réanalyser tous les documents ».
- Pas de vignette pour les documents bureautiques : vérifier dans les journaux qu'OnlyOffice accepte le secret (erreur -8 : secret différent).

## Langues

L'interface est en français et en anglais (partiel). Ajouter ou corriger une langue se fait dans un simple
fichier JSON, sans programmer : voir [CONTRIBUTING.md](CONTRIBUTING.md).

## Développement

`make db`, `make run` (http://localhost:8090) et `make test` utilisent `compose.dev.yaml`.

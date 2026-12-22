# FlowCloud

Cloud personnel auto-hébergé (famille et amis). Échanges, interface et documentation en français ;
identifiants de code en anglais.

## Façon de travailler
- Commiter au fil du développement (demandé par l'utilisateur).
- Avant une décision structurante ou risquée pour la suite, s'arrêter et demander.

## Décisions
- Stack : Go (un seul binaire), SvelteKit en SPA statique, PostgreSQL. Pas de Rust.
- Les fichiers restent en clair sur le disque, qui fait foi. La base ne contient que comptes,
  droits, corbeille (plus tard : index de recherche, albums).
- Un « espace » = un dossier racine + des membres. Deux types : `files` et `photos`,
  bien séparés dans l'interface. Le mot « espace » n'apparaît pas côté Photos.
  Côté fichiers, chaque personne a son dossier ; il n'y a pas de dossiers d'équipe.
- Un groupe est une liste de personnes (créée par l'administrateur), pas un propriétaire de
  dossiers : chacun partage autant de dossiers qu'il veut avec un groupe ou des personnes.
  Pas de dossier de groupe dans la barre latérale ; on y épingle les dossiers voulus (`pins`).
- Photos : « Mes photos » ne se partage jamais. On crée des galeries (`spaces.gallery`), partagées
  par leur auteur avec des personnes ou des groupes, en lecture ou en ajout (`gallery_shares`,
  recopié dans `members`). Les fichiers des photothèques n'ont pas de partage individuel.
- Quota par personne (facultatif, réglé par l'administrateur) : son dossier, « Mes photos », les galeries
  qu'elle a créées et leurs corbeilles. Il bloque les envois et copies, jamais un enregistrement
  OnlyOffice (le travail en cours serait perdu).
- Un compte se désactive, il ne se supprime pas.
- L'historique (`activity`) suit les fichiers déplacés ; il ignore les changements faits sur le disque.
- Pas de synchronisation téléphone ni de client mobile ; site responsive avec upload facile.
- Métadonnées photo écrites dans les fichiers (sidecar .xmp pour RAW et certaines vidéos).
- OnlyOffice pour l'édition collaborative.
- Partages : avec une personne (lecture ou modification) ou par lien public (lecture seule,
  mot de passe et expiration facultatifs). Visibles et gérables sur chaque fichier et dossier,
  héritage compris. Un destinataire ne peut pas repartager.
- Un partage vise chemin + inode : toute opération qui déplace ou remplace un fichier dans
  l'application doit mettre à jour `shares` (sinon le partage se rompt).

## Interface
- Inspirée de Cloudreve : barre latérale, bouton « Nouveau », cartes avec aperçu, thèmes sombre et clair.
- Roboto (interface), Outfit (marque et titres), icônes Lucide, couleurs dans `web/src/app.css`.
  Logo : `web/static/favicon.svg`. Pas d'émojis comme icônes.
- Barre latérale : « Mes fichiers » et les dossiers épinglés, puis « Galeries » (dont « Mes photos »).
- La roue dentée ouvre « Paramètres » (mon compte ; administration en second onglet).
- Partage : une barre de recherche (personne ou groupe), la liste des accès avec « Lire » ou
  « Modifier », et le lien public à part. L'e-mail sert à se connecter et peut changer (mot de passe exigé) ;
  `users.username` est un identifiant interne définitif, tiré de l'adresse, qui nomme les dossiers
  sur le disque et n'est pas montré. L'annuaire ne montre pas les adresses aux autres.
- « Rescanner » n'existe que dans l'administration. Un envoi (fichiers ou photos) a le même suivi
  en bas à droite ; une vignette pas encore prête est un squelette animé, sans compteur.
- Les fichiers s'ouvrent dans la même fenêtre (`/edit`), avec une flèche de retour. Un fichier qui n'est
  ni bureautique, ni image, ni vidéo, ni PDF est ouvert dans l'éditeur de code (CodeMirror, coloration
  selon l'extension, Ctrl+S) s'il est du texte UTF-8 de moins de 2 Mio (`PUT /spaces/{space}/text`).
- Raccourcis de l'explorateur : Ctrl+A, Ctrl+C/X/V (copier-coller entre dossiers, espaces et partages ;
  couper = déplacer, dans un même espace), Suppr, F2, Entrée, Échap ; Ctrl+F ou « / » : recherche.
  Sélection à la souris par zone. Copies et extractions passent par la liste en bas à droite.
- La recherche peut se limiter au dossier affiché et ses sous-dossiers (`in`, `inpath`).
- Stockage affiché : ce que la personne occupe, sur ce qu'elle occupe plus l'espace libre du disque
  (ou son quota).

## Modules facultatifs
- Photothèque, édition (OnlyOffice) et contenu/OCR (Tika) s'activent à chaud dans Administration → Maintenance
  → Modules (`settings.photos/office/content`). Un module activé dont le service manque ou ne répond pas est
  « indisponible » (affiché ainsi dans l'administration, caché ailleurs). Désactiver ne supprime rien.
- FlowCloud doit fonctionner sans chacun, sans erreur ni bouton inutile. OnlyOffice et Tika sont aussi des
  profils de `compose.yaml` (`COMPOSE_PROFILES`) ; sans Tika, `TIKA_URL=off`.
- Turnstile (connexion) : clés dans `settings` (la clé secrète ne sort jamais du serveur), vérifié dans `login`
  (`turnstile.go`) ; WebDAV (Basic) n'est pas concerné ; `FLOWCLOUD_TURNSTILE=off` coupe la vérification en secours.
- Dessins : module `settings.draw` (activé par défaut, rien à installer). Excalidraw (React, `@excalidraw/excalidraw`) est dans
  `web/src/lib/excalidraw.js`, chargé à la demande par `Drawing.svelte` pour les fichiers `.excalidraw` (JSON, enregistré tout seul
  par `PUT /spaces/{space}/text`, donc limité à 2 Mio). Polices servies par FlowCloud (`scripts/copy-excalidraw-assets.mjs`, sans
  la police chinoise Xiaolai). Pas de collaboration en temps réel pour le moment.
- Module IA (`internal/api/ai.go`, `settings.ai*`) : un seul client « compatible OpenAI » (Ollama, Gemini, ChatGPT, autre ;
  clé jamais renvoyée au navigateur). Première fonction : résumer un fichier (`POST /spaces/{space}/summary`). Recherche par
  le sens (embeddings, pgvector) et photos : plus tard. Profil compose facultatif `ollama`.
- Quatrième module : WebDAV (`settings.webdav`, désactivé par défaut), sans service à installer.
- `/api/status` donne `office`, `photos`, `content`, `webdav` (activé ET disponible) ; l'interface les lit dans `features`
  (`api.js`). Toute fonction dépendant d'un service doit s'y brancher (`internal/api/modules.go`).
  `update.sh` garde Tika aux installations existantes.

## WebDAV
- `/dav/` (`internal/api/dav.go`, `golang.org/x/net/webdav`), hors du filtre `protect` : authentification Basic à chaque
  requête (e-mail + mot de passe du compte, choix de l'utilisateur ; verrou de tentatives partagé avec la connexion,
  vérifications gardées 5 min), jamais le cookie. Réponses `Content-Security-Policy: sandbox` pour qu'un fichier ouvert
  dans un navigateur ne s'exécute pas.
- Racine = « Mes fichiers » + dossier virtuel « Partagés avec moi », nommé dans la langue du compte (clé `webdav.shared_folder`, lue
  dans les traductions embarquées ; changer de langue le renomme chez les clients). Pas de photos ni de galeries. Un dossier par espace (comme OpenCloud) n'est pas prévu.
- Il passe par `moveItem`, `trashLocation` et `checkQuota` (les mêmes que l'interface) : toute nouvelle opération sur
  les fichiers doit rester partagée, sinon le WebDAV la contourne. Les envois vont d'abord dans `.flowcloud/uploads`
  et ne sont rangés qu'une fois complets.

## OnlyOffice et exposition
- Configuration dans `.env` (ignoré par git, ne jamais afficher le secret).
- En production, `compose.yaml` installe un OnlyOffice propre à FlowCloud ; en interne : `ONLYOFFICE_INTERNAL_URL`.
- Édition : docx, xlsx, pptx. Les autres formats bureautiques sont en lecture seule.
- Le premier compte (administrateur) se crée par un formulaire à la première ouverture, depuis
  n'importe où : demandé par l'utilisateur, à créer dès l'installation.

## Recherche
- Texte et OCR par Apache Tika 4 (conteneur `tika`, langues dans `tika-config.json` : les en-têtes
  HTTP de langue sont ignorés). Recherche plein texte dans PostgreSQL (config `fc_fr`).
- `internal/index` reflète le disque (rescan après chaque modification et toutes les 10 min).
  Tout résultat est revérifié sur le disque avant d'être renvoyé.

## Traductions
- Fichiers plats `web/src/locales/<code>.json` (clé → texte), `fr.json` fait référence ; chargés par
  `i18n.svelte.js` (`t('cle', {variables})`, pluriels `cle.one`/`cle.other`). Une clé manquante s'affiche en
  français. La langue est un choix du compte (`users.language`, code court). Changer de langue reconstruit
  l'interface (`{#key}` dans `+layout.svelte`). Jamais de phrase en dur dans l'interface.
- `python3 dev/locales.py` (`make locales`) vérifie ; `CONTRIBUTING.md` explique comment contribuer.
- Les messages d'erreur du serveur (Go) restent en français pour le moment.

## Photothèque
- File d'attente dans PostgreSQL (colonnes `status`), pas de Redis. Tous les réglages de traitement,
  OCR compris, sont à chaud dans la table `settings` (administration → Maintenance), pas dans `.env`.
  Tika les reçoit à chaque requête (`allowPerRequestConfig`, Tika non exposé) ; `numClients: 2`.
- Mise à jour : comparaison du commit installé avec `main` sur GitHub ; `update.sh`. Pas de bouton
  qui reconstruit (il faudrait donner le socket Docker à l'application).
- Un envoi déjà présent dans la photothèque est ignoré : `media.hash`, ou `media.origin` (empreinte
  d'origine, gardée quand on modifie les informations).
- Outils (ExifTool, libvips, FFmpeg) dans l'image `flowcloud-tools` (`Dockerfile.dev`) : `make run`
  et `make test` passent par elle.
- Chronologie groupée par jour (les petites journées d'un mois partagent une ligne), frise des années
  à droite, cadres « il y a N ans » (même jour et mois). Les ronds de sélection n'apparaissent qu'au
  survol ou pendant une sélection (demandé par l'utilisateur).
- Fichiers déposés à la main ou via le site (`AAAA/MM` selon la date de prise de vue), dans
  `data/photos/<nom>/`. Miniatures et vidéos converties dans `data/.flowcloud/cache/`.
- Pas de reprise des albums Immich pour le moment.
- Albums rattachés à l'empreinte du contenu (`media.hash`), pas à l'identifiant ni au chemin.
- Date, position et description écrites dans le fichier (copie vérifiée puis remplacement).
  Pas de sidecar .xmp pour l'instant : avi, mkv, webm, mts, 3gp et gif ne sont pas modifiables.
- Carte : Leaflet, fonds OpenStreetMap.
- Restent à faire : partage de galeries ou d'albums par lien public, sidecars .xmp.

## Feuille de route
1. Comptes, espaces, explorateur, upload, corbeille
2. Partages et OnlyOffice
3. Recherche dans le contenu (OCR)
4. Photothèque : chronologie (virtualisée dès le départ, saut à une date), albums, carte, vidéos
5. Plus tard : reconnaissance faciale

## Commandes
- Production : `compose.yaml` + `Dockerfile` + `.env.example`, documentés dans `README.md`.
  Développement : `compose.dev.yaml` + `Dockerfile.dev`, via `make`.
- `make db` : PostgreSQL de développement (port 5433)
- `make run` : construit l'interface et lance le serveur (conteneur d'outils) sur http://localhost:8090
- `make test` : tests Go (vide la base `flowcloud_test`)

## Disque (`FLOWCLOUD_DATA`, défaut `./data`)
- `files/<nom>/`, `photos/<nom>/` : contenu des espaces
- `.flowcloud/{uploads,trash}/` : interne (même système de fichiers, pour des renommages atomiques)

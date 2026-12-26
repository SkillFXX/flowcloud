# FlowCloud

Cloud personnel auto-hébergé (famille et amis). Échanges avec l'utilisateur en français. En anglais, pour un public plus large :
README, CONTRIBUTING, site (`docs/`), scripts, fichiers de configuration, journaux du serveur et identifiants de code. L'interface est
traduite (`fr.json` de référence). Ce fichier et les commentaires du code existant restent en français.

## Façon de travailler
- Commiter au fil du développement (demandé par l'utilisateur).
- Avant une décision structurante ou risquée pour la suite, s'arrêter et demander.

## Décisions
- Stack : Go (un seul binaire), SvelteKit en SPA statique, PostgreSQL. Pas de Rust.
- Les fichiers restent en clair sur le disque, qui fait foi. La base ne contient que comptes,
  droits, corbeille et index de recherche.
- Un « espace » = un dossier racine + des membres. Chaque personne a le sien ; il n'y a pas de dossiers d'équipe.
- Pas de photothèque : retirée (choix de l'utilisateur), Immich le fait mieux. Les anciennes sont reprises au démarrage dans
  « Mes fichiers/Photos » (`index.MoveLibraries`), galeries comprises (partages). Les photos y sont des fichiers ordinaires.
- Un groupe est une liste de personnes (créée par l'administrateur), pas un propriétaire de
  dossiers : chacun partage autant de dossiers qu'il veut avec un groupe ou des personnes.
  Pas de dossier de groupe dans la barre latérale ; on y épingle les dossiers voulus (`pins`).
- Quota par personne (facultatif, réglé par l'administrateur) : son dossier et sa corbeille. Il bloque les envois et copies, jamais un enregistrement
  OnlyOffice (le travail en cours serait perdu).
- Un compte se désactive, il ne se supprime pas.
- L'historique (`activity`) suit les fichiers déplacés ; il ignore les changements faits sur le disque.
- Pas de synchronisation téléphone ni de client mobile ; site responsive avec upload facile.
- OnlyOffice pour l'édition collaborative.
- Partages : avec une personne (lecture ou modification) ou par lien public (lecture seule,
  mot de passe et expiration facultatifs). Visibles et gérables sur chaque fichier et dossier,
  héritage compris. Un destinataire ne peut pas repartager.
- Un partage vise chemin + inode : toute opération qui déplace ou remplace un fichier dans
  l'application doit mettre à jour `shares` (sinon le partage se rompt).

- Remplacer un fichier passe toujours par `overwrite` (`versions.go`) : il garde l'ancien contenu (`versions`,
  `.flowcloud/versions/<id>`), fait suivre les partages et écrit l'historique. Une version par séance de 10 min pour les éditeurs.
  Les destinataires d'un partage ne voient pas les versions. Le quota reprend d'abord la place des vieilles versions.
- Une table qui désigne un élément par son chemin s'ajoute à `pathTables` (`files.go`) pour suivre déplacements et corbeille.
- Ménage toutes les heures (`housekeep.go`) : corbeille et versions trop vieilles. `trash_since` donne un délai entier quand la durée change.

## Interface
- Inspirée de Cloudreve : barre latérale, bouton « Nouveau », cartes avec aperçu, thèmes sombre et clair.
- Roboto (interface), Outfit (marque et titres), icônes Lucide, couleurs dans `web/src/app.css`.
  Logo : `web/static/favicon.svg`. Pas d'émojis comme icônes.
- Toute liste de fichiers passe par `FileList.svelte` (liste ou grille, miniatures, menu, sélection facultative) sous un `PageHead.svelte` :
  explorateur, recherche, récents, favoris, stockage, partages, corbeille, lien public. Une page ne donne que ses éléments et ses `actions`
  (`items.js` pour les éléments hors de leur dossier). Ne pas créer d'autre présentation. Le choix liste/grille est commun (`listing`).
- Les filtres de recherche s'ouvrent dans une fenêtre ; ceux en cours s'affichent en étiquettes à retirer.
- Barre latérale : « Mes fichiers », « Récents », « Favoris » (`marks`) et les dossiers épinglés, puis les partages et la corbeille.
- La roue dentée ouvre « Paramètres » (mon compte). L'administration est une page à part (`view=admin`, barre latérale) :
  vue d'ensemble, puis des rubriques groupées (Personnes, Fonctions, Système). `Admin.svelte` tient tous les réglages et la barre
  « Modifications non enregistrées » ; `AdminSettings.svelte` affiche une rubrique ; un module = un `ModuleCard` (interrupteur, état, réglages).
  Tout nouveau réglage va dans la rubrique de sa fonction, sans phrase d'aide.
- Partage : une barre de recherche (personne ou groupe), la liste des accès avec « Lire » ou
  « Modifier », et le lien public à part. L'e-mail sert à se connecter et peut changer (mot de passe exigé) ;
  `users.username` est un identifiant interne définitif, tiré de l'adresse, qui nomme les dossiers
  sur le disque et n'est pas montré. L'annuaire ne montre pas les adresses aux autres.
- « Rescanner » n'existe que dans l'administration. Les envois sont suivis
  en bas à droite (`Transfers.svelte` : réductible, temps restant, se ferme seul sauf échec) ; une vignette pas encore prête est un squelette animé, sans compteur.
- Les fichiers s'ouvrent dans la même fenêtre (`/edit`), avec une flèche de retour. Un fichier qui n'est
  ni bureautique, ni image, ni vidéo, ni PDF est ouvert dans l'éditeur de code (CodeMirror, coloration
  selon l'extension, Ctrl+S) s'il est du texte UTF-8 de moins de 2 Mio (`PUT /spaces/{space}/text`).
- Raccourcis de l'explorateur : Ctrl+A, Ctrl+C/X/V (copier-coller entre dossiers, espaces et partages ;
  couper = déplacer, dans un même espace), Suppr, F2, Entrée, Échap ; Ctrl+F ou « / » : recherche.
  Sélection à la souris par zone. Copies et extractions passent par la liste en bas à droite.
- Recherche (`search.go`) : un seul classement pour tous les espaces (nom exact, début du nom, nom, mots partagés entre le nom et son
  dossier, contenu). Le contenu d'un dossier ne sort pas parce que le dossier porte le mot cherché (filtre « Dossier » pour cela).
  Sans résultat : noms proches (`pg_trgm`), signalés par `near`.
- La recherche peut se limiter au dossier affiché et ses sous-dossiers (`in`, `inpath`).
- La carte « Stockage » ouvre le détail (`usage.go`) : par type, plus gros fichiers, doublons (recherche lancée à la demande).
- Stockage affiché : ce que la personne occupe, sur ce qu'elle occupe plus l'espace libre du disque
  (ou son quota).

## Modules facultatifs
- Édition (OnlyOffice) et contenu/OCR (Tika) s'activent à chaud dans Administration
  → Fonctions (`settings.office/content`). Un module activé dont le service manque ou ne répond pas est
  indisponible (« Non installé », « À configurer » ou « Ne répond pas » dans l'administration, caché ailleurs). Désactiver ne supprime rien.
- **`.env` = ce qui est installé (rempli par `install.sh`), administration = ce qui est activé et réglé.** Un nouveau réglage va dans
  `settings`, pas dans `.env`, sauf si un autre conteneur en a besoin (secret OnlyOffice). Installation minimale par défaut.
- FlowCloud doit fonctionner sans chacun, sans erreur ni bouton inutile. Services facultatifs = profils de `compose.yaml` ; l'application les
  connaît par `FLOWCLOUD_SERVICES` (`cmd/flowcloud/env.go`). États : `missing` (non installé), `unconfigured`, `down`, `ok`.
  Désactiver un module n'arrête pas son conteneur : l'administration le dit et renvoie à `install.sh`.
- `install.sh` (sh, sans dépendance) : installer, modifier les services, mettre à jour (`update`). Un nouveau service s'ajoute à `SERVICES`
  et `describe`. Retirer un profil ne l'arrête pas (`up -d` l'ignore) : `set_services` le fait. Après `git pull`, il se relance lui-même.
- Turnstile (connexion) : clés dans `settings` (la clé secrète ne sort jamais du serveur), vérifié dans `login`
  (`turnstile.go`) ; WebDAV (Basic) n'est pas concerné ; `FLOWCLOUD_TURNSTILE=off` coupe la vérification en secours.
- Dessins : module `settings.draw` (activé par défaut, rien à installer). Excalidraw (React, `@excalidraw/excalidraw`) est dans
  `web/src/lib/excalidraw.js`, chargé à la demande par `Drawing.svelte` pour les fichiers `.excalidraw` (JSON, enregistré tout seul
  par `PUT /spaces/{space}/text`, donc limité à 2 Mio). Polices servies par FlowCloud (`scripts/copy-excalidraw-assets.mjs`, sans
  la police chinoise Xiaolai). À plusieurs en direct : `live.go` relaie (WebSocket) sans lire le dessin, `live.js` et `excalidraw.js` fusionnent ;
  un seul participant (« pilote ») enregistre ; sans WebSocket, chacun dessine seul.
  Excalidraw fige d'anciens paquets : `overrides` dans `web/package.json` impose les versions corrigées (à revoir quand Excalidraw évolue).
- Module IA (`internal/api/ai.go`, `settings.ai*`) : un seul client « compatible OpenAI » (Ollama, Gemini, ChatGPT, autre ;
  clé jamais renvoyée au navigateur). Première fonction : résumer un fichier (`POST /spaces/{space}/summary`). Recherche par
  le sens (`meaning.go`, `settings.ai_search`) : vecteurs dans `chunks`, comparés en Go. Pas de pgvector : inutile à cette échelle, et il
  faudrait changer l'image de la base. Profil compose facultatif `ollama`.
- E-mails (`notify.go`, `internal/mail`, `settings.mail*`) : partages reçus et changements, regroupés dans `notifications` ; droits relus à
  l'envoi ; textes `mail.*` dans les traductions, langue du compte. Mot de passe SMTP jamais renvoyé.
- Vignettes bureautiques (`thumbs.go`, `office/convert.go`) : première page convertie par OnlyOffice ; seule une erreur du document est mémorisée.
  `ThumbLoop` les prépare à l'avance, un document à la fois.
- Application installable (PWA) : `web/static/manifest.json`, `web/static/icons`, `service-worker.js`, `pwa.svelte.js`. Le service worker ne garde
  ni fichiers ni interface (pas de version périmée) : il montre seulement une page « injoignable », écrite dans la langue du compte.
- WebDAV (`settings.webdav`, désactivé par défaut), sans service à installer.
- `/api/status` donne `office`, `content`, `webdav`, `draw`, `ai`, `mail`, `meaning` (activé ET disponible) ; l'interface les lit dans `features`
  (`api.js`). Toute fonction dépendant d'un service doit s'y brancher (`internal/api/modules.go`).

## WebDAV
- `/dav/` (`internal/api/dav.go`, `golang.org/x/net/webdav`), hors du filtre `protect` : authentification Basic à chaque
  requête (e-mail + mot de passe du compte, choix de l'utilisateur ; verrou de tentatives partagé avec la connexion,
  vérifications gardées 5 min), jamais le cookie. Réponses `Content-Security-Policy: sandbox` pour qu'un fichier ouvert
  dans un navigateur ne s'exécute pas.
- Racine = « Mes fichiers » + dossier virtuel « Partagés avec moi », nommé dans la langue du compte (clé `webdav.shared_folder`, lue
  dans les traductions embarquées ; changer de langue le renomme chez les clients). Un dossier par espace (comme OpenCloud) n'est pas prévu.
- Il passe par `moveItem`, `trashLocation` et `checkQuota` (les mêmes que l'interface) : toute nouvelle opération sur
  les fichiers doit rester partagée, sinon le WebDAV la contourne. Les envois vont d'abord dans `.flowcloud/uploads`
  et ne sont rangés qu'une fois complets.

## OnlyOffice et exposition
- Secret dans `.env` (ignoré par git, ne jamais l'afficher) ; adresse pour le navigateur dans l'administration (`settings.office_url`).
- En production, `compose.yaml` installe un OnlyOffice propre à FlowCloud ; en interne : `ONLYOFFICE_INTERNAL_URL`.
- Édition : docx, xlsx, pptx. Les autres formats bureautiques sont en lecture seule.
- Le premier compte (administrateur) se crée par un formulaire à la première ouverture, depuis
  n'importe où : demandé par l'utilisateur, à créer dès l'installation.

## Recherche
- Texte et OCR par Apache Tika 4 (conteneur `tika`, langues dans `tika-config.json` : les en-têtes
  HTTP de langue sont ignorés). Recherche plein texte dans PostgreSQL (config `fc_fr`).
- Le texte d'un PDF garde ses sauts de page (`\f`, `pages.go`) pour l'ouvrir à la page trouvée.
- `internal/index` reflète le disque (rescan après chaque modification et toutes les 10 min).
  Tout résultat est revérifié sur le disque avant d'être renvoyé.

## Traductions
- Fichiers plats `web/src/locales/<code>.json` (clé → texte), `fr.json` fait référence ; chargés par
  `i18n.svelte.js` (`t('cle', {variables})`, pluriels `cle.one`/`cle.other`). Une clé manquante s'affiche en
  français. La langue est un choix du compte (`users.language`, code court). Changer de langue reconstruit
  l'interface (`{#key}` dans `+layout.svelte`). Jamais de phrase en dur dans l'interface.
- `python3 dev/locales.py` (`make locales`) vérifie ; `CONTRIBUTING.md` explique comment contribuer.
- Les messages d'erreur du serveur (Go) restent en français pour le moment.

## Traitements et mises à jour
- Les réglages de traitement, OCR compris, sont à chaud dans la table `settings` (administration), pas dans `.env`.
  Tika les reçoit à chaque requête (`allowPerRequestConfig`, Tika non exposé) ; `numClients: 2`.
- Mise à jour : comparaison du commit installé avec `main` sur GitHub ; `install.sh update`. Pas de bouton
  qui reconstruit (il faudrait donner le socket Docker à l'application).
- Vignettes (images, vidéos, PDF) : libvips et FFmpeg, dans l'image `flowcloud-tools` (`Dockerfile.dev`) : `make run`
  et `make test` passent par elle. Cache dans `data/.flowcloud/cache/`.

## Feuille de route
1. Comptes, espaces, explorateur, upload, corbeille
2. Partages et OnlyOffice
3. Recherche dans le contenu (OCR)
4. Améliorer la partie fichiers (organisation, recherche, collaboration)

## Commandes
- Production : `compose.yaml` + `Dockerfile` + `.env.example`, documentés dans `README.md`.
  Développement : `compose.dev.yaml` + `Dockerfile.dev`, via `make`.
- `make db` : PostgreSQL de développement (port 5433)
- `make run` : construit l'interface et lance le serveur (conteneur d'outils) sur http://localhost:8090
- `make test` : tests Go (vide la base `flowcloud_test`)

## Disque (`FLOWCLOUD_DATA`, défaut `./data`)
- `files/<nom>/` : contenu des espaces
- `.flowcloud/{uploads,trash,versions}/` : interne (même système de fichiers, pour des renommages atomiques)

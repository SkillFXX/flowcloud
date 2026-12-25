#!/bin/sh
# FlowCloud : installer, ajouter ou retirer des services, mettre à jour.
#   ./install.sh          installe, ou ouvre le menu si FlowCloud est déjà installé
#   ./install.sh update   met à jour sans poser de question
set -eu
cd "$(dirname "$0")"

SERVICES="onlyoffice tika ollama"

describe() {
	case $1 in
	onlyoffice) echo "OnlyOffice : modifier les documents Word, Excel et PowerPoint (4,3 Go de disque)" ;;
	tika) echo "Tika       : chercher dans le contenu des documents, avec OCR (2,1 Go de disque, jusqu'à 1,5 Go de mémoire)" ;;
	ollama) echo "Ollama     : IA locale, pour les résumés et la recherche par le sens (plusieurs Go, processeur très sollicité)" ;;
	esac
}

fail() {
	echo "Erreur : $*" >&2
	exit 1
}

# Les commandes Docker ne doivent pas lire les réponses destinées à ce script.
dc() { docker compose "$@" </dev/null; }

# ask « question » « valeur par défaut » : la réponse est dans $answer.
ask() {
	if [ -n "$2" ]; then printf '%s [%s] : ' "$1" "$2"; else printf '%s : ' "$1"; fi
	read -r answer || { echo; exit 1; }
	answer=${answer:-$2}
}

confirm() {
	ask "$1 (o/n)" "$2"
	case $answer in [oOyY]*) return 0 ;; esac
	return 1
}

# --- Fichier .env ---

env_get() { [ -f .env ] && sed -n "s/^$1=//p" .env | tail -n 1 || true; }

env_write() { # lit le nouveau contenu ; garde le propriétaire et les droits
	cp -p .env .env.tmp
	cat >.env.tmp
	mv .env.tmp .env
}

env_del() {
	(umask 077 && grep -v "^$1=" .env >.env.new) || true
	env_write <.env.new
	rm -f .env.new
}

env_set() {
	(umask 077 && KEY=$1 VALUE=$2 awk '
		index($0, ENVIRON["KEY"] "=") == 1 { if (!done) print ENVIRON["KEY"] "=" ENVIRON["VALUE"]; done = 1; next }
		{ print }
		END { if (!done) print ENVIRON["KEY"] "=" ENVIRON["VALUE"] }' .env >.env.new)
	env_write <.env.new
	rm -f .env.new
}

secret() { od -An -N32 -tx1 /dev/urandom | tr -d ' \n'; }

# --- Services facultatifs ---

installed() { env_get COMPOSE_PROFILES | tr ',' ' '; }

contains() { case " $1 " in *" $2 "*) return 0 ;; esac; return 1; }

running() { [ -n "$(dc ps -q --status running "$1" 2>/dev/null)" ]; }

# choose « services cochés » : le choix est dans $chosen.
choose() {
	chosen=$1
	while :; do
		echo
		echo "Services facultatifs (un numéro pour cocher ou décocher, Entrée pour valider)"
		n=0
		for s in $SERVICES; do
			n=$((n + 1))
			if contains "$chosen" "$s"; then box="[x]"; else box="[ ]"; fi
			echo "  $n $box $(describe "$s")"
		done
		ask "Numéro" ""
		[ -n "$answer" ] || break
		n=0 next=""
		for s in $SERVICES; do
			n=$((n + 1))
			if contains "$chosen" "$s"; then on=1; else on=0; fi
			if [ "$answer" = "$n" ]; then on=$((1 - on)); fi
			if [ $on = 1 ]; then next="$next $s"; fi
		done
		chosen=$next
	done
}

save_office_documents() {
	if running onlyoffice; then
		echo "Enregistrement des documents ouverts…"
		dc exec -T onlyoffice documentserver-prepare4shutdown.sh >/dev/null 2>&1 || true
	fi
}

# set_services « services » : arrête ce qui est retiré, puis écrit .env. Les données des services sont gardées.
set_services() {
	for s in $(installed); do
		if contains "$SERVICES" "$s" && ! contains "$1" "$s"; then
			if [ "$s" = onlyoffice ]; then save_office_documents; fi
			echo "Arrêt de $s…"
			dc --profile "$s" rm -s -f "$s" >/dev/null
			if [ "$s" = onlyoffice ]; then env_del ONLYOFFICE_JWT_SECRET; fi
		fi
	done
	# Un profil ajouté à la main, que ce script ne connaît pas, reste.
	list=$(echo "$1" | xargs)
	for s in $(installed); do
		if ! contains "$SERVICES" "$s"; then list="$list $s"; fi
	done
	env_set COMPOSE_PROFILES "$(echo "$list" | xargs | tr ' ' ',')"
	if contains "$list" tika && [ "$(env_get TIKA_URL)" = off ]; then env_del TIKA_URL; fi # ancien réglage
	if contains "$list" onlyoffice && [ -z "$(env_get ONLYOFFICE_JWT_SECRET)" ]; then
		env_set ONLYOFFICE_JWT_SECRET "$(secret)"
	fi
}

pull_models() {
	echo
	echo "Modèles conseillés pour un ordinateur sans carte graphique :"
	echo "  bge-m3    recherche par le sens (1,2 Go)"
	echo "  llama3.2  résumés (2 Go)"
	confirm "Les télécharger maintenant ?" o || return 0
	i=0
	until dc exec -T ollama ollama list >/dev/null 2>&1; do
		i=$((i + 1))
		[ $i -lt 30 ] || { echo "Ollama ne répond pas."; return 0; }
		sleep 2
	done
	for m in bge-m3 llama3.2; do
		dc exec -T ollama ollama pull "$m" || echo "$m n'a pas pu être téléchargé. À relancer : docker compose exec ollama ollama pull $m"
	done
}

# --- Démarrage ---

port() { p=$(env_get FLOWCLOUD_PORT); echo "${p:-8090}"; }

address() {
	ip=$(hostname -I 2>/dev/null | awk '{print $1}')
	echo "${ip:-adresse-du-serveur}"
}

answers() {
	if command -v curl >/dev/null; then
		curl -fsS -m 3 -o /dev/null "http://127.0.0.1:$(port)/api/status" 2>/dev/null
	elif command -v wget >/dev/null; then
		wget -q -T 3 -O /dev/null "http://127.0.0.1:$(port)/api/status" 2>/dev/null
	else
		running app
	fi
}

wait_ready() {
	echo "Attente de FlowCloud…"
	i=0
	until answers; do
		i=$((i + 1))
		if [ $i -ge 60 ]; then
			dc logs --tail 20 app
			fail "FlowCloud ne répond pas (journaux ci-dessus)."
		fi
		sleep 2
	done
}

# Après une installation ou un changement de services : ce qu'il reste à faire dans le site. $1 : services ajoutés.
next_steps() {
	if contains "$1" onlyoffice; then
		echo "- OnlyOffice : Administration → Documents, enregistrer son adresse (http://$(address):8091, ou son domaine HTTPS)."
		echo "  Son premier démarrage prend une ou deux minutes."
	fi
	if contains "$1" ollama; then
		echo "- Ollama : Administration → Intelligence artificielle, activer le module, choisir Ollama et les modèles."
	fi
}

# --- Actions ---

install_new() {
	echo "Installation de FlowCloud"
	echo
	while :; do
		ask "Dossier des fichiers" "$(d=$(env_get DATA_DIR); echo "${d:-/srv/flowcloud-data}")"
		data=$answer
		case $data in
		*[\"\'\\\$#\`]*) echo "Ce nom contient un caractère non accepté." ;;
		/*) break ;;
		*) echo "Donner un chemin complet, qui commence par /." ;;
		esac
	done
	while :; do
		ask "Port du site" "$(port)"
		case $answer in
		*[!0-9]*) ;;
		*) if [ "$answer" -ge 1 ] && [ "$answer" -le 65535 ]; then break; fi ;;
		esac
		echo "Un nombre entre 1 et 65535."
	done
	site_port=$answer
	choose "$(installed)"
	echo
	echo "Fichiers : $data"
	echo "Site     : http://$(address):$site_port"
	echo "Services : $(echo "${chosen:-}" | xargs | sed 's/^$/aucun/')"
	confirm "Installer ?" o || exit 0

	# Les fichiers appartiennent à un utilisateur ordinaire : celui du dossier s'il existe, sinon le vôtre, ou 1000.
	uid=$(id -u) gid=$(id -g)
	if [ "$uid" = 0 ]; then uid=1000 gid=1000; fi
	if [ -d "$data" ] && [ "$(stat -c %u "$data")" != 0 ]; then
		uid=$(stat -c %u "$data") gid=$(stat -c %g "$data")
	elif [ "$(id -u)" = 0 ]; then
		install -d -o "$uid" -g "$gid" "$data"
	elif ! mkdir -p "$data" 2>/dev/null || [ ! -w "$data" ]; then
		sudo install -d -o "$uid" -g "$gid" "$data"
	fi

	if [ ! -f .env ]; then (umask 077 && cp .env.example .env); fi
	chmod 600 .env
	env_set DATA_DIR "$data"
	env_set PUID "$uid"
	env_set PGID "$gid"
	env_set FLOWCLOUD_PORT "$site_port"
	zone=$(cat /etc/timezone 2>/dev/null || readlink /etc/localtime 2>/dev/null | sed 's|.*zoneinfo/||' || true)
	if [ -n "$zone" ]; then env_set TZ "$zone"; fi
	set_services "$chosen"
	# En dernier : sa présence veut dire que l'installation a été réglée.
	env_set DB_PASSWORD "$(secret)"

	echo
	echo "Construction (plusieurs minutes la première fois)…"
	dc build app
	dc up -d
	wait_ready
	if contains "$chosen" ollama; then pull_models; fi
	echo
	echo "FlowCloud est installé : http://$(address):$site_port"
	echo "- Créer tout de suite le compte administrateur : la première personne qui ouvre la page le devient."
	next_steps "$chosen"
	echo "Pour modifier l'installation ou mettre à jour : ./install.sh"
}

change_services() {
	before=$(installed)
	choose "$before"
	added="" removed=""
	for s in $SERVICES; do
		if contains "$chosen" "$s" && ! contains "$before" "$s"; then added="$added $s"; fi
		if ! contains "$chosen" "$s" && contains "$before" "$s"; then removed="$removed $s"; fi
	done
	if [ -z "$added$removed" ]; then
		echo "Rien à changer."
		return 0
	fi
	echo
	if [ -n "$added" ]; then echo "À installer :$added"; fi
	if [ -n "$removed" ]; then echo "À retirer   :$removed (vos fichiers ne sont pas touchés)"; fi
	confirm "Continuer ?" o || return 0
	set_services "$chosen"
	dc up -d
	wait_ready
	if contains "$added" ollama; then pull_models; fi
	echo
	echo "C'est fait."
	next_steps "$added"
}

change_port() {
	ask "Port du site" "$(port)"
	case $answer in '' | *[!0-9]*) echo "Un nombre est attendu."; return 0 ;; esac
	env_set FLOWCLOUD_PORT "$answer"
	dc up -d
	wait_ready
	echo "FlowCloud : http://$(address):$answer (penser au reverse proxy)"
}

# Les trois dernières sauvegardes de la base sont gardées ; les plus vieilles ne partent qu'une fois la nouvelle complète.
backup() {
	echo "Sauvegarde de la base…"
	dc up -d --wait db >/dev/null 2>&1 || fail "la base ne démarre pas"
	mkdir -p sauvegardes
	chmod 700 sauvegardes
	file=sauvegardes/flowcloud-$(date +%Y-%m-%d-%H%M%S).dump
	if ! (umask 077 && dc exec -T db pg_dump -U flowcloud -Fc flowcloud >"$file.partiel"); then
		rm -f "$file.partiel"
		fail "la sauvegarde a échoué, rien n'a été modifié"
	fi
	mv "$file.partiel" "$file"
	ls -1 sauvegardes/flowcloud-*.dump | sort -r | tail -n +4 | while read -r old; do rm -f "$old"; done
}

update() {
	[ -d .git ] || fail "mise à jour impossible : FlowCloud n'a pas été installé avec git clone"
	backup
	git pull --ff-only || fail "le code n'a pas pu être récupéré (fichiers modifiés sur place ? voir « git status »)"
	# La suite avec la nouvelle version de ce script.
	exec sh ./install.sh --after-pull
}

after_pull() {
	old=$(docker image inspect -f '{{.Id}}' flowcloud:local 2>/dev/null || true)
	dc build app
	save_office_documents
	dc up -d
	# Relancés pour relire leur configuration et sortir de l'arrêt préparé.
	for s in tika onlyoffice; do
		if running "$s"; then dc restart "$s"; fi
	done
	wait_ready
	tidy_env
	# L'ancienne image ne sert plus ; Docker refuse de l'effacer si un conteneur l'utilise.
	if [ -n "$old" ] && [ "$old" != "$(docker image inspect -f '{{.Id}}' flowcloud:local)" ]; then
		docker rmi "$old" >/dev/null 2>&1 || true
	fi
	echo "FlowCloud est à jour."
}

# Réglages passés dans l'administration, ou devenus inutiles : on les retire de .env.
tidy_env() {
	if [ -n "$(env_get ONLYOFFICE_URL)" ] &&
		[ "$(dc exec -T db psql -U flowcloud -d flowcloud -Atc 'SELECT office_url IS NOT NULL FROM settings' 2>/dev/null)" = t ]; then
		env_del ONLYOFFICE_URL
		echo "L'adresse d'OnlyOffice se règle maintenant dans Administration → Documents (reprise de .env)."
	fi
	case $(env_get TIKA_URL) in off | http://tika:9998) if ! contains "$(installed)" tika; then env_del TIKA_URL; fi ;; esac
}

menu() {
	if ! running app && confirm "FlowCloud est arrêté. Le démarrer ?" o; then
		dc up -d --build
		wait_ready
	fi
	while :; do
		echo
		echo "FlowCloud : http://$(address):$(port)"
		echo "Services  : $(installed | xargs | sed 's/^$/aucun/')"
		echo
		echo "  1  Mettre à jour"
		echo "  2  Ajouter ou retirer des services"
		echo "  3  Changer le port du site"
		echo "  4  Voir l'état"
		echo "  5  Quitter"
		ask "Choix" 5
		case $answer in
		1) update ;;
		2) change_services ;;
		3) change_port ;;
		4) dc ps ;;
		5) exit 0 ;;
		esac
	done
}

command -v docker >/dev/null || fail "Docker n'est pas installé (https://docs.docker.com/engine/install/)"
docker compose version >/dev/null 2>&1 || fail "le module « docker compose » manque"
docker info >/dev/null 2>&1 || fail "Docker ne répond pas, ou cet utilisateur n'y a pas accès (essayer avec sudo)"

ready=$(env_get DB_PASSWORD)
case ${1:-} in
'') if [ -n "$ready" ]; then menu; else install_new; fi ;;
update) [ -n "$ready" ] || fail "FlowCloud n'est pas encore installé : lancer ./install.sh"; update ;;
--after-pull) after_pull ;;
*) fail "usage : ./install.sh [update]" ;;
esac

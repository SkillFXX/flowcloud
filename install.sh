#!/bin/sh
# FlowCloud: install, add or remove services, update.
#   ./install.sh          installs, or opens the menu if FlowCloud is already installed
#   ./install.sh update   updates without asking anything
set -eu
cd "$(dirname "$0")"

SERVICES="onlyoffice tika ollama"

describe() {
	case $1 in
	onlyoffice) echo "OnlyOffice: edit Word, Excel and PowerPoint documents (4.3 GB of disk)" ;;
	tika) echo "Tika:       search inside documents, with OCR (2.1 GB of disk, up to 1.5 GB of memory)" ;;
	ollama) echo "Ollama:     local AI, for summaries and search by meaning (several GB, heavy on the CPU)" ;;
	esac
}

fail() {
	echo "Error: $*" >&2
	exit 1
}

# Docker commands must not read the answers meant for this script.
dc() { docker compose "$@" </dev/null; }

# ask "question" "default value": the answer is in $answer.
ask() {
	if [ -n "$2" ]; then printf '%s [%s]: ' "$1" "$2"; else printf '%s: ' "$1"; fi
	read -r answer || { echo; exit 1; }
	answer=${answer:-$2}
}

confirm() {
	ask "$1 (y/n)" "$2"
	case $answer in [oOyY]*) return 0 ;; esac
	return 1
}

# --- .env file ---

env_get() { [ -f .env ] && sed -n "s/^$1=//p" .env | tail -n 1 || true; }

env_write() { # reads the new content; keeps the owner and permissions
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

# --- Optional services ---

installed() { env_get COMPOSE_PROFILES | tr ',' ' '; }

contains() { case " $1 " in *" $2 "*) return 0 ;; esac; return 1; }

running() { [ -n "$(dc ps -q --status running "$1" 2>/dev/null)" ]; }

# choose "checked services": the choice is in $chosen.
choose() {
	chosen=$1
	while :; do
		echo
		echo "Optional services (type a number to check or uncheck, Enter to confirm)"
		n=0
		for s in $SERVICES; do
			n=$((n + 1))
			if contains "$chosen" "$s"; then box="[x]"; else box="[ ]"; fi
			echo "  $n $box $(describe "$s")"
		done
		ask "Number" ""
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
		echo "Saving open documents..."
		dc exec -T onlyoffice documentserver-prepare4shutdown.sh >/dev/null 2>&1 || true
	fi
}

# set_services "services": stops what is removed, then writes .env. Service data is kept.
set_services() {
	for s in $(installed); do
		if contains "$SERVICES" "$s" && ! contains "$1" "$s"; then
			if [ "$s" = onlyoffice ]; then save_office_documents; fi
			echo "Stopping $s..."
			dc --profile "$s" rm -s -f "$s" >/dev/null
			if [ "$s" = onlyoffice ]; then env_del ONLYOFFICE_JWT_SECRET; fi
		fi
	done
	# A profile added by hand, unknown to this script, stays.
	list=$(echo "$1" | xargs)
	for s in $(installed); do
		if ! contains "$SERVICES" "$s"; then list="$list $s"; fi
	done
	env_set COMPOSE_PROFILES "$(echo "$list" | xargs | tr ' ' ',')"
	if contains "$list" tika && [ "$(env_get TIKA_URL)" = off ]; then env_del TIKA_URL; fi # former setting
	if contains "$list" onlyoffice && [ -z "$(env_get ONLYOFFICE_JWT_SECRET)" ]; then
		env_set ONLYOFFICE_JWT_SECRET "$(secret)"
	fi
}

pull_models() {
	echo
	echo "Recommended models for a computer without a graphics card:"
	echo "  bge-m3    search by meaning (1.2 GB)"
	echo "  llama3.2  summaries (2 GB)"
	confirm "Download them now?" y || return 0
	i=0
	until dc exec -T ollama ollama list >/dev/null 2>&1; do
		i=$((i + 1))
		[ $i -lt 30 ] || { echo "Ollama is not responding."; return 0; }
		sleep 2
	done
	for m in bge-m3 llama3.2; do
		dc exec -T ollama ollama pull "$m" || echo "$m could not be downloaded. To retry: docker compose exec ollama ollama pull $m"
	done
}

# --- Startup ---

port() { p=$(env_get FLOWCLOUD_PORT); echo "${p:-8090}"; }

address() {
	ip=$(hostname -I 2>/dev/null | awk '{print $1}')
	echo "${ip:-server-address}"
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
	echo "Waiting for FlowCloud..."
	i=0
	until answers; do
		i=$((i + 1))
		if [ $i -ge 60 ]; then
			dc logs --tail 20 app
			fail "FlowCloud is not responding (logs above)."
		fi
		sleep 2
	done
}

# After an installation or a change of services: what is left to do in the web interface. $1: added services.
next_steps() {
	if contains "$1" onlyoffice; then
		echo "- OnlyOffice: save its address in Administration → Documents (http://$(address):8091, or its HTTPS domain)."
		echo "  Its first start takes a minute or two."
	fi
	if contains "$1" ollama; then
		echo "- Ollama: in Administration → Artificial intelligence, turn the module on, then choose Ollama and the models."
	fi
}

# --- Actions ---

install_new() {
	echo "Installing FlowCloud"
	echo
	while :; do
		ask "Folder for the files" "$(d=$(env_get DATA_DIR); echo "${d:-/srv/flowcloud-data}")"
		data=$answer
		case $data in
		*[\"\'\\\$#\`]*) echo "This name contains a character that is not allowed." ;;
		/*) break ;;
		*) echo "Give a full path, starting with /." ;;
		esac
	done
	while :; do
		ask "Web port" "$(port)"
		case $answer in
		*[!0-9]*) ;;
		*) if [ "$answer" -ge 1 ] && [ "$answer" -le 65535 ]; then break; fi ;;
		esac
		echo "A number between 1 and 65535."
	done
	site_port=$answer
	choose "$(installed)"
	echo
	echo "Files:    $data"
	echo "Address:  http://$(address):$site_port"
	echo "Services: $(echo "${chosen:-}" | xargs | sed 's/^$/none/')"
	confirm "Install?" y || exit 0

	# The files belong to a regular user: the owner of the folder if it exists, otherwise you, or 1000.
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
	# Last: its presence means the installation has been set up.
	env_set DB_PASSWORD "$(secret)"

	echo
	echo "Building (several minutes the first time)..."
	dc build app
	dc up -d
	wait_ready
	if contains "$chosen" ollama; then pull_models; fi
	echo
	echo "FlowCloud is installed: http://$(address):$site_port"
	echo "- Create the administrator account right now: the first person to open the page becomes the administrator."
	next_steps "$chosen"
	echo "To change the installation or update: ./install.sh"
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
		echo "Nothing to change."
		return 0
	fi
	echo
	if [ -n "$added" ]; then echo "To install:$added"; fi
	if [ -n "$removed" ]; then echo "To remove: $removed (your files are not touched)"; fi
	confirm "Continue?" y || return 0
	set_services "$chosen"
	dc up -d
	wait_ready
	if contains "$added" ollama; then pull_models; fi
	echo
	echo "Done."
	next_steps "$added"
}

change_port() {
	ask "Web port" "$(port)"
	case $answer in '' | *[!0-9]*) echo "A number is expected."; return 0 ;; esac
	env_set FLOWCLOUD_PORT "$answer"
	dc up -d
	wait_ready
	echo "FlowCloud: http://$(address):$answer (remember to update your reverse proxy)"
}

# The last three database backups are kept; older ones are only deleted once the new one is complete.
backup() {
	echo "Backing up the database..."
	dc up -d --wait db >/dev/null 2>&1 || fail "the database does not start"
	mkdir -p backups
	chmod 700 backups
	file=backups/flowcloud-$(date +%Y-%m-%d-%H%M%S).dump
	if ! (umask 077 && dc exec -T db pg_dump -U flowcloud -Fc flowcloud >"$file.partial"); then
		rm -f "$file.partial"
		fail "the backup failed, nothing was changed"
	fi
	mv "$file.partial" "$file"
	ls -1 backups/flowcloud-*.dump | sort -r | tail -n +4 | while read -r old; do rm -f "$old"; done
}

update() {
	[ -d .git ] || fail "cannot update: FlowCloud was not installed with git clone"
	backup
	git pull --ff-only || fail "the code could not be fetched (files changed locally? see "git status")"
	# Carry on with the new version of this script.
	exec sh ./install.sh --after-pull
}

after_pull() {
	# Former name of the backup folder.
	if [ -d sauvegardes ]; then
		mkdir -p backups
		chmod 700 backups
		mv sauvegardes/*.dump backups/ 2>/dev/null || true
		rmdir sauvegardes 2>/dev/null || true
	fi
	old=$(docker image inspect -f '{{.Id}}' flowcloud:local 2>/dev/null || true)
	dc build app
	save_office_documents
	dc up -d
	# Restarted to reload their configuration and leave the prepared shutdown.
	for s in tika onlyoffice; do
		if running "$s"; then dc restart "$s"; fi
	done
	wait_ready
	tidy_env
	# The old image is no longer needed; Docker refuses to delete it if a container uses it.
	if [ -n "$old" ] && [ "$old" != "$(docker image inspect -f '{{.Id}}' flowcloud:local)" ]; then
		docker rmi "$old" >/dev/null 2>&1 || true
	fi
	echo "FlowCloud is up to date."
}

# Settings moved to the administration, or no longer needed: removed from .env.
tidy_env() {
	if [ -n "$(env_get ONLYOFFICE_URL)" ] &&
		[ "$(dc exec -T db psql -U flowcloud -d flowcloud -Atc 'SELECT office_url IS NOT NULL FROM settings' 2>/dev/null)" = t ]; then
		env_del ONLYOFFICE_URL
		echo "The OnlyOffice address is now set in Administration → Documents (carried over from .env)."
	fi
	case $(env_get TIKA_URL) in off | http://tika:9998) if ! contains "$(installed)" tika; then env_del TIKA_URL; fi ;; esac
}

menu() {
	if ! running app && confirm "FlowCloud is stopped. Start it?" y; then
		dc up -d --build
		wait_ready
	fi
	while :; do
		echo
		echo "FlowCloud: http://$(address):$(port)"
		echo "Services:  $(installed | xargs | sed 's/^$/none/')"
		echo
		echo "  1  Update"
		echo "  2  Add or remove services"
		echo "  3  Change the web port"
		echo "  4  Show status"
		echo "  5  Quit"
		ask "Choice" 5
		case $answer in
		1) update ;;
		2) change_services ;;
		3) change_port ;;
		4) dc ps ;;
		5) exit 0 ;;
		esac
	done
}

command -v docker >/dev/null || fail "Docker is not installed (https://docs.docker.com/engine/install/)"
docker compose version >/dev/null 2>&1 || fail "the "docker compose" plugin is missing"
docker info >/dev/null 2>&1 || fail "Docker is not responding, or this user has no access to it (try with sudo)"

ready=$(env_get DB_PASSWORD)
case ${1:-} in
'') if [ -n "$ready" ]; then menu; else install_new; fi ;;
update) [ -n "$ready" ] || fail "FlowCloud is not installed yet: run ./install.sh"; update ;;
--after-pull) after_pull ;;
*) fail "usage: ./install.sh [update]" ;;
esac

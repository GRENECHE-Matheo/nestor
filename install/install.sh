#!/bin/sh
# Installe Nestor sur un serveur Linux, en une commande. / Installs Nestor on a Linux server, in one command.
#
# Chez vous, sur un PC, un mini-PC, un NAS ou un Raspberry Pi (Nestor s'ouvre depuis votre réseau) :
#   curl -fsSL https://raw.githubusercontent.com/GRENECHE-Matheo/nestor/main/install/install.sh | sudo sh
#
# Avec un nom de domaine et HTTPS automatique (serveur loué ou chez vous). Le nom doit déjà pointer vers ce serveur,
# et les ports 80 et 443 être ouverts :
#   curl -fsSL https://raw.githubusercontent.com/GRENECHE-Matheo/nestor/main/install/install.sh | sudo sh -s -- nestor.mondomaine.fr
#
# In English: add NESTOR_LANG=en after sudo. Relancée plus tard, la même commande met Nestor à jour sans toucher à vos données.
set -eu

DEPOT=GRENECHE-Matheo/nestor
DOSSIER=/opt/nestor
DOMAINE="${1:-${NESTOR_DOMAIN:-}}"
VERSION="${NESTOR_VERSION:-}"
PORT="${NESTOR_PORT:-3552}"

case "${NESTOR_LANG:-${LC_ALL:-${LC_MESSAGES:-${LANG:-fr}}}}" in
	fr* | C | C.* | POSIX) LANGUE=fr ;;
	*) LANGUE=en ;;
esac
# dire <français> <anglais>
dire() {
	if [ "$LANGUE" = fr ]; then printf '%s\n' "$1"; else printf '%s\n' "$2"; fi
}
arreter() {
	dire "$1" "$2" >&2
	exit 1
}

case "$DOMAINE" in
	'') ;;
	*[!A-Za-z0-9.-]* | -* | *- | *..* | .*)
		arreter "Nom de domaine invalide : $DOMAINE" "Invalid domain name: $DOMAINE"
		;;
	*.*) ;;
	*)
		arreter "Indiquez un nom de domaine complet (ex. nestor.mondomaine.fr) : $DOMAINE" \
			"Give a full domain name (such as nestor.example.com): $DOMAINE"
		;;
esac
[ "$(uname -s)" = Linux ] || arreter "Nestor s'installe sur un serveur Linux." "Nestor installs on a Linux server."
case "$(uname -m)" in
	x86_64 | amd64 | aarch64 | arm64) ;;
	*)
		arreter "Nestor a besoin d'un système 64 bits ; celui-ci est en $(uname -m). Sur un Raspberry Pi, installez la version 64 bits de Raspberry Pi OS." \
			"Nestor needs a 64-bit system; this one is $(uname -m). On a Raspberry Pi, install the 64-bit Raspberry Pi OS."
		;;
esac
[ "$(id -u)" -eq 0 ] || arreter "Lancez ce script en administrateur (avec sudo)." "Run this script as an administrator (with sudo)."

if ! command -v docker >/dev/null 2>&1; then
	REPONSE=n
	# Le script arrive par l'entrée standard : la réponse se lit sur le terminal.
	if (: </dev/tty) 2>/dev/null; then
		dire "Il manque Docker, le moteur qui fait tourner vos applis. L'installer maintenant avec son script officiel (get.docker.com) ? [O/n]" \
			"Docker, the engine that runs your apps, is missing. Install it now with its official script (get.docker.com)? [Y/n]"
		read -r REPONSE </dev/tty || REPONSE=n
	fi
	case "$REPONSE" in
		'' | [oOyY]*) curl -fsSL https://get.docker.com | sh ;;
		*)
			arreter "Installez d'abord Docker, puis relancez : curl -fsSL https://get.docker.com | sudo sh" \
				"Install Docker first, then run this again: curl -fsSL https://get.docker.com | sudo sh"
			;;
	esac
fi
docker info >/dev/null 2>&1 || arreter "Docker est installé mais ne répond pas. Démarrez-le (sudo systemctl start docker), puis relancez." \
	"Docker is installed but does not answer. Start it (sudo systemctl start docker), then run this again."
docker compose version >/dev/null 2>&1 || arreter "Il manque « docker compose ». Installez le paquet docker-compose-plugin, puis relancez." \
	"\"docker compose\" is missing. Install the docker-compose-plugin package, then run this again."

# Une installation existante garde sa façon de s'ouvrir.
if [ -z "$DOMAINE" ] && [ -f "$DOSSIER/.env" ]; then
	DOMAINE=$(sed -n 's/^NESTOR_DOMAIN=//p' "$DOSSIER/.env" | tail -n 1)
fi
if docker inspect nestor >/dev/null 2>&1; then
	AILLEURS=$(docker inspect nestor --format '{{index .Config.Labels "com.docker.compose.project.working_dir"}}')
	[ "$AILLEURS" = "$DOSSIER" ] || arreter "Un Nestor tourne déjà sur ce serveur${AILLEURS:+ (dossier $AILLEURS)}. Mettez-le à jour depuis sa page « Mises à jour »." \
		"Nestor already runs on this server${AILLEURS:+ (folder $AILLEURS)}. Update it from its Updates page."
fi

URL="https://$DOMAINE"
COMPOSE=compose.yaml
if [ -z "$DOMAINE" ]; then
	COMPOSE=compose.maison.yaml
	case "$PORT" in
		'' | *[!0-9]*) arreter "Port invalide : $PORT" "Invalid port: $PORT" ;;
	esac
	ADRESSE=$(ip -4 route get 1.1.1.1 2>/dev/null | sed -n 's/.* src \([0-9.]*\).*/\1/p' | head -n 1)
	[ -n "$ADRESSE" ] || ADRESSE=$(hostname -I 2>/dev/null | cut -d' ' -f1)
	case "$ADRESSE" in
		10.* | 192.168.* | 172.1[6-9].* | 172.2[0-9].* | 172.3[01].*) ;;
		'') arreter "Impossible de trouver l'adresse de ce serveur sur votre réseau : est-il connecté ?" \
			"Could not find the address of this server on your network: is it connected?" ;;
		*)
			arreter "Ce serveur est directement sur internet ($ADRESSE) : donnez-lui un nom de domaine pour que Nestor soit protégé par HTTPS. Relancez avec : … | sudo sh -s -- nestor.mondomaine.fr" \
				"This server is directly on the Internet ($ADRESSE): give it a domain name so that HTTPS protects Nestor. Run it again with: … | sudo sh -s -- nestor.example.com"
			;;
	esac
	URL="http://$ADRESSE:$PORT"
fi

if [ -z "$VERSION" ]; then
	VERSION=$(curl -fsSL -H 'Accept: application/vnd.github+json' \
		"https://api.github.com/repos/$DEPOT/releases/latest" \
		| sed -n 's/.*"tag_name"[[:space:]]*:[[:space:]]*"v*\([0-9][0-9.]*\)".*/\1/p' | head -n 1)
fi
VERSION="${VERSION#v}"
case "$VERSION" in
	*[!0-9.]* | *..*) arreter "Version Nestor invalide : $VERSION" "Invalid Nestor version: $VERSION" ;;
	[0-9]*.[0-9]*.[0-9]*) ;;
	*)
		arreter "Impossible de trouver la dernière version de Nestor : ce serveur a-t-il accès à internet ?" \
			"Could not find the latest version of Nestor: does this server have Internet access?"
		;;
esac

mkdir -p "$DOSSIER/projets"
cd "$DOSSIER"
curl -fsSL "https://raw.githubusercontent.com/$DEPOT/v$VERSION/install/$COMPOSE" -o compose.yaml.nouveau
mv compose.yaml.nouveau compose.yaml

# L'adresse, la version et une clé de chiffrement au hasard, lisibles par root seulement ; la clé est gardée ensuite.
umask 077
CLE=''
[ ! -f .env ] || CLE=$(sed -n 's/^NESTOR_ENCRYPTION_KEY=//p' .env | tail -n 1)
[ -n "$CLE" ] || CLE="hex:$(od -An -tx1 -N32 /dev/urandom | tr -d ' \n')"
TMP_ENV=$(mktemp .env.XXXXXX)
[ ! -f .env ] || grep -v -E '^NESTOR_(VERSION|DOMAIN|URL|PORT|ENCRYPTION_KEY)=' .env >"$TMP_ENV" || true
{
	if [ -n "$DOMAINE" ]; then
		printf 'NESTOR_DOMAIN=%s\n' "$DOMAINE"
	else
		printf 'NESTOR_URL=%s\nNESTOR_PORT=%s\n' "$URL" "$PORT"
	fi
	printf 'NESTOR_VERSION=%s\nNESTOR_ENCRYPTION_KEY=%s\n' "$VERSION" "$CLE"
} >>"$TMP_ENV"
mv "$TMP_ENV" .env
chmod 600 .env

docker compose pull
docker compose up -d

dire "Nestor démarre…" "Nestor is starting…"
i=0
until [ "$(docker inspect nestor --format '{{.State.Health.Status}}' 2>/dev/null)" = healthy ]; do
	i=$((i + 1))
	[ $i -le 90 ] || arreter "Nestor ne répond pas encore. Regardez ce qu'il dit avec : cd $DOSSIER && sudo docker compose logs nestor" \
		"Nestor does not answer yet. See what it says with: cd $DOSSIER && sudo docker compose logs nestor"
	sleep 2
done
CODE=$(docker compose logs nestor 2>/dev/null | tr -d '\033' | sed 's/\[[0-9;]*m//g' | grep -o 'setupCode=[A-Z0-9-]*' | tail -n 1 | cut -d= -f2)

echo
dire "C'est prêt : ouvrez $URL" "Ready: open $URL"
[ -n "$DOMAINE" ] || dire "(depuis un ordinateur ou un téléphone relié à la même box)" "(from a computer or phone on the same home network)"
if [ -n "$CODE" ]; then
	dire "Code d'installation, demandé pour créer le premier compte : $CODE" "Setup code, asked to create the first account: $CODE"
fi

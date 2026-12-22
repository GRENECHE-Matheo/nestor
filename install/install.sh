#!/bin/sh
# Installe Nestor sur un serveur Linux (VPS) avec HTTPS automatique, en une commande :
#   curl -fsSL https://raw.githubusercontent.com/GRENECHE-Matheo/nestor/main/install/install.sh | sudo sh -s -- nestor.mondomaine.fr
# Le nom de domaine doit déjà pointer vers ce serveur, et les ports 80 et 443 être ouverts.
set -eu

DOMAINE="${1:-${NESTOR_DOMAIN:-}}"
DOSSIER=/opt/nestor
VERSION="${NESTOR_VERSION:-}"

if [ -z "$DOMAINE" ]; then
	echo "Indiquez le nom de domaine qui pointe vers ce serveur, par exemple :"
	echo "  sh install.sh nestor.mondomaine.fr"
	exit 1
fi
case "$DOMAINE" in
	*[!A-Za-z0-9.-]*|-*|*-|*..*|.*)
		echo "Nom de domaine invalide : $DOMAINE"
		exit 1
		;;
	*.*) ;;
	*)
		echo "Indiquez un nom de domaine complet (ex. nestor.mondomaine.fr) : $DOMAINE"
		exit 1
		;;
esac
if [ "$(id -u)" -ne 0 ]; then
	echo "Lancez ce script en administrateur (avec sudo)."
	exit 1
fi
if ! command -v docker >/dev/null 2>&1 || ! docker compose version >/dev/null 2>&1; then
	echo "Docker (avec docker compose) n'est pas installé. Installez-le d'abord :"
	echo "  curl -fsSL https://get.docker.com | sh"
	exit 1
fi

if [ -z "$VERSION" ]; then
	VERSION=$(curl -fsSL -H 'Accept: application/vnd.github+json' \
		https://api.github.com/repos/GRENECHE-Matheo/nestor/releases/latest \
		| sed -n 's/.*"tag_name"[[:space:]]*:[[:space:]]*"v*\([0-9][0-9.]*\)".*/\1/p' | head -n 1)
fi
VERSION="${VERSION#v}"
case "$VERSION" in
	[0-9]*.[0-9]*.[0-9]*)
		case "$VERSION" in
			*[!0-9.]*|*..*)
				echo "Version Nestor invalide : $VERSION"
				exit 1
				;;
		esac
		;;
	*)
		echo "Impossible de déterminer la dernière version publiée de Nestor."
		echo "Vous pouvez la préciser explicitement : NESTOR_VERSION=0.4.22 sh install.sh $DOMAINE"
		exit 1
		;;
esac

SOURCE="https://raw.githubusercontent.com/GRENECHE-Matheo/nestor/v$VERSION/install"

mkdir -p "$DOSSIER/projets"
cd "$DOSSIER"
curl -fsSL "$SOURCE/compose.yaml" -o compose.yaml

# The domain, pinned version and random encryption key, readable by root only; key kept on later runs.
umask 077
if [ ! -f .env ]; then
	CLE="hex:$(od -An -tx1 -N32 /dev/urandom | tr -d ' \n')"
	printf 'NESTOR_DOMAIN=%s\nNESTOR_VERSION=%s\nNESTOR_ENCRYPTION_KEY=%s\n' "$DOMAINE" "$VERSION" "$CLE" >.env
else
	TMP_ENV=$(mktemp .env.XXXXXX)
	grep -v '^NESTOR_VERSION=' .env >"$TMP_ENV" || true
	printf 'NESTOR_VERSION=%s\n' "$VERSION" >>"$TMP_ENV"
	mv "$TMP_ENV" .env
fi
chmod 600 .env

docker compose pull
docker compose up -d

echo "Nestor démarre…"
CODE=""
i=0
while [ $i -lt 60 ] && [ -z "$CODE" ]; do
	CODE=$(docker compose logs nestor 2>/dev/null | tr -d '\033' | sed 's/\[[0-9;]*m//g' | grep -o 'setupCode=[A-Z0-9-]*' | tail -n 1 | cut -d= -f2)
	i=$((i + 1))
	[ -z "$CODE" ] && sleep 2
done

echo
echo "C'est prêt : ouvrez https://$DOMAINE"
if [ -n "$CODE" ]; then
	echo "Code d'installation (demandé à la création du premier compte) : $CODE"
else
	echo "Le code d'installation s'affiche avec : cd $DOSSIER && docker compose logs nestor | grep setupCode"
fi

#!/bin/sh
# Installe Nestor sur un serveur Linux (VPS) avec HTTPS automatique, en une commande :
#   curl -fsSL https://raw.githubusercontent.com/GRENECHE-Matheo/nestor/main/install/install.sh | sudo sh -s -- nestor.mondomaine.fr
# Le nom de domaine doit déjà pointer vers ce serveur, et les ports 80 et 443 être ouverts.
set -eu

DOMAINE="${1:-${NESTOR_DOMAIN:-}}"
DOSSIER=/opt/nestor
SOURCE=https://raw.githubusercontent.com/GRENECHE-Matheo/nestor/main/install

if [ -z "$DOMAINE" ]; then
	echo "Indiquez le nom de domaine qui pointe vers ce serveur, par exemple :"
	echo "  sh install.sh nestor.mondomaine.fr"
	exit 1
fi
if [ "$(id -u)" -ne 0 ]; then
	echo "Lancez ce script en administrateur (avec sudo)."
	exit 1
fi
if ! command -v docker >/dev/null 2>&1 || ! docker compose version >/dev/null 2>&1; then
	echo "Docker (avec docker compose) n'est pas installé. Installez-le d'abord :"
	echo "  curl -fsSL https://get.docker.com | sh"
	exit 1
fi

mkdir -p "$DOSSIER/projets"
cd "$DOSSIER"
curl -fsSL "$SOURCE/compose.yaml" -o compose.yaml

# The domain and a random encryption key, readable by root only; kept on later runs.
if [ ! -f .env ]; then
	umask 077
	CLE="hex:$(od -An -tx1 -N32 /dev/urandom | tr -d ' \n')"
	printf 'NESTOR_DOMAIN=%s\nNESTOR_ENCRYPTION_KEY=%s\n' "$DOMAINE" "$CLE" >.env
fi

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

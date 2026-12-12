#!/usr/bin/env bash
# Publishes the draft release that the desktop build filled, with the version's notes and how to install it.
# Needs GH_TOKEN, VERSION and NOTES. Without a notes file the release stays a draft, to be published by hand.
set -euo pipefail

tag="v$VERSION"
repo="$GITHUB_REPOSITORY"

if [ ! -f "$NOTES" ]; then
	echo "::warning::Pas de notes dans $NOTES : la release $tag reste en brouillon, à publier à la main."
	exit 0
fi

# A draft has no tag yet, so it is found in the list rather than by its tag.
id=$(gh api "repos/$repo/releases?per_page=30" --jq ".[] | select(.tag_name == \"$tag\") | .id" | head -n 1)
[ -n "$id" ] || {
	echo "::error::Aucune release $tag à publier."
	exit 1
}

body=$(mktemp)
{
	echo "**Nestor est en cours d'amélioration (bêta)** : ça marche déjà, mais ça change vite. Un souci, une idée ? Cliquez sur « Envoyer des commentaires », en bas à droite de Nestor."
	echo
	cat "$NOTES"
	echo
	sed "s/__VERSION__/$VERSION/g" <<'MARKDOWN'
## Installer le serveur

Sur un serveur loué (VPS) ou chez vous, avec HTTPS automatique (Linux + Docker, un nom de domaine qui pointe vers le serveur, ports 80 et 443 ouverts) :

```sh
curl -fsSL https://raw.githubusercontent.com/GRENECHE-Matheo/nestor/main/install/install.sh | sudo sh -s -- nestor.mondomaine.fr
```

Image Docker : `ghcr.io/greneche-matheo/nestor:__VERSION__`. Appli de bureau : `Nestor___VERSION___x64-setup.exe` (Windows), `.AppImage`, `.deb` ou `.rpm` (Linux).
MARKDOWN
} >"$body"

# Publishing creates the tag on the commit the release was built from.
gh api -X PATCH "repos/$repo/releases/$id" -f name="Nestor $VERSION (bêta)" -F body=@"$body" -F draft=false -f make_latest=true >/dev/null
echo "Nestor $VERSION publié : https://github.com/$repo/releases/tag/$tag"

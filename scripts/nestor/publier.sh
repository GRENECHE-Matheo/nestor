#!/usr/bin/env bash
# Publishes the draft release that the desktop build filled, with the version's notes and how to install it.
# Needs GH_TOKEN, VERSION, NOTES, COMMAND, the folder of the nestor command built for each system, and ANDROID, the folder
# of the signed Android app, which may be missing.
# Without a notes file the release stays a draft, to be published by hand.
set -euo pipefail

tag="v$VERSION"
repo="$GITHUB_REPOSITORY"

gh release upload "$tag" --repo "$repo" --clobber "$COMMAND"/nestor-cli-*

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

apk=""
if [ -d "$ANDROID" ]; then apk=$(find "$ANDROID" -name '*.apk' | head -n 1); fi
phone=""
if [ -n "$apk" ]; then phone=' Appli Android : `Nestor-Android.apk`.'; fi

body=$(mktemp)
{
	echo "**Nestor est en cours d'amélioration (bêta)** : ça marche déjà, mais ça change vite. Un souci, une idée ? Cliquez sur « Envoyer des commentaires », en bas à droite de Nestor."
	echo
	cat "$NOTES"
	echo
	sed -e "s/__VERSION__/$VERSION/g" -e "s/__ANDROID__/$phone/" <<'MARKDOWN'
## Installer le serveur

Chez vous, sur un PC, un mini-PC ou un Raspberry Pi sous Linux (64 bits), sans nom de domaine :

```sh
curl -fsSL https://raw.githubusercontent.com/GRENECHE-Matheo/nestor/main/install/install.sh | sudo sh
```

Avec un nom de domaine et HTTPS automatique (serveur loué ou chez vous, ports 80 et 443 ouverts) :

```sh
curl -fsSL https://raw.githubusercontent.com/GRENECHE-Matheo/nestor/main/install/install.sh | sudo sh -s -- nestor.mondomaine.fr
```

Image Docker : `ghcr.io/greneche-matheo/nestor:__VERSION__`. Appli de bureau : `Nestor___VERSION___x64-setup.exe` (Windows), `.AppImage`, `.deb` ou `.rpm` (Linux).__ANDROID__ Commande `nestor`, pour les scripts et le terminal : `nestor-cli-…`, voir [son mode d'emploi](https://github.com/GRENECHE-Matheo/nestor/blob/main/cli/README.md).
MARKDOWN
} >"$body"

# The same installers under names that never change, so that releases/latest/download/<name> always works.
files=$(mktemp -d)
gh release download "$tag" --repo "$repo" --dir "$files" \
	--pattern '*-setup.exe' --pattern '*.AppImage' --pattern '*.deb' --pattern '*.rpm'
mv "$files"/*-setup.exe "$files/Nestor-Windows.exe"
for kind in AppImage deb rpm; do mv "$files"/*."$kind" "$files/Nestor-Linux.$kind"; done
if [ -n "$apk" ]; then cp "$apk" "$files/Nestor-Android.apk"; fi
gh release upload "$tag" --repo "$repo" --clobber "$files"/Nestor-*

# Publishing creates the tag on the commit the release was built from.
gh api -X PATCH "repos/$repo/releases/$id" -f name="Nestor $VERSION (bêta)" -F body=@"$body" -F draft=false -f make_latest=true >/dev/null
echo "Nestor $VERSION publié : https://github.com/$repo/releases/tag/$tag"

#!/usr/bin/env bash
# Nestor's version, for the pull request checks and the release workflow.
# - The number must be the same in .arcane.json, desktop/src-tauri/tauri.conf.json and desktop/src-tauri/Cargo.toml.
# - A version without a tag yet is a new one: its notes must be in nestor/notes-de-version/<version>.md, with at least
#   one of the headings Nestor reads for its "what's new" window (## Nouveau, ## Amélioré, ## Corrigé).
# Writes version=, new= and notes= to $GITHUB_OUTPUT when it is set.
set -euo pipefail

fail() {
	echo "::error::$1"
	exit 1
}

version=$(jq -r .version .arcane.json)
desktop=$(jq -r .version desktop/src-tauri/tauri.conf.json)
cargo=$(sed -n 's/^version = "\(.*\)"$/\1/p' desktop/src-tauri/Cargo.toml | head -n 1)

[[ $version =~ ^[0-9]+\.[0-9]+\.[0-9]+$ ]] || fail "Numéro de version illisible dans .arcane.json : « $version »."
[ "$desktop" = "$version" ] || fail "Version $version dans .arcane.json mais $desktop dans desktop/src-tauri/tauri.conf.json : mettez la même partout."
[ "$cargo" = "$version" ] || fail "Version $version dans .arcane.json mais $cargo dans desktop/src-tauri/Cargo.toml : mettez la même partout."

new=true
if git ls-remote --exit-code --tags origin "refs/tags/v$version" >/dev/null; then
	new=false
fi

notes="nestor/notes-de-version/$version.md"
if [ "$new" = true ]; then
	[ -f "$notes" ] || fail "Nouvelle version $version : écrivez ses notes dans $notes (voir CONTRIBUTING.md)."
	grep -qE '^## (Nouveau|Amélioré|Corrigé)[[:space:]]*$' "$notes" ||
		fail "$notes doit avoir au moins une rubrique « ## Nouveau », « ## Amélioré » ou « ## Corrigé »."
	echo "Nestor $version : nouvelle version, notes dans $notes."
else
	echo "Nestor $version : déjà publiée."
fi

if [ -n "${GITHUB_OUTPUT:-}" ]; then
	{
		echo "version=$version"
		echo "new=$new"
		echo "notes=$notes"
	} >>"$GITHUB_OUTPUT"
fi

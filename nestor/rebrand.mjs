// Nestor : remplace le nom « Arcane » par « Nestor » partout où l'utilisateur le voit.
// À relancer après chaque récupération des mises à jour d'Arcane (git merge upstream/main) :
//   node nestor/rebrand.mjs
// Le code interne (noms de paquets, variables ARCANE_*, labels Docker « com.getarcaneapp.* ») ne change pas :
// ça garde les mises à jour d'Arcane faciles à récupérer et compatibles avec ses agents.
// Nestor est basé sur Arcane (BSD-3-Clause) : la licence et la mention d'origine restent dans LICENSE et NOTICE.md.
// Les fichiers sont modifiés ligne par ligne (forme, retraits et fins de ligne gardés tels quels).
import { readFileSync, writeFileSync, readdirSync } from 'node:fs';
import { join, dirname } from 'node:path';
import { fileURLToPath } from 'node:url';

const racine = join(dirname(fileURLToPath(import.meta.url)), '..');
let total = 0;

// Texte affiché seulement : pas les adresses (getarcane.app), chemins, variables ou identifiants.
function renommer(texte) {
	// (un tiret suivi d'une lettre = mot composé, « Arcane-agenten » → « Nestor-agenten »)
	const fin = String.raw`(?![\w/]|\.\w|-(?![\p{L} ]))`;
	return texte
		.replace(new RegExp(String.raw`\bdes Arcanes\b`, 'gu'), 'de Nestor') // « À propos des Arcanes »
		.replace(new RegExp(String.raw`(?<![\w./@-])Arcanes\b`, 'gu'), 'Nestors') // génitif suédois « Arcanes utseende »
		.replace(new RegExp(String.raw`\bd['’]Arcane` + fin, 'gu'), 'de Nestor') // « d'Arcane » → « de Nestor »
		.replace(new RegExp(String.raw`\bqu['’]Arcane` + fin, 'gu'), 'que Nestor') // « qu'Arcane » → « que Nestor »
		.replace(new RegExp(String.raw`(?<![\w./@-])Arcane` + fin, 'gu'), 'Nestor');
}

// Ne touche que la valeur d'une ligne « "clé": "valeur" », jamais la clé.
function renommerLigneJson(ligne) {
	const m = ligne.match(/^(\s*"(?:[^"\\]|\\.)*"\s*:\s*)(".*)$/);
	if (!m) return ligne;
	return m[1] + renommer(m[2]);
}

function traiter(chemin, f) {
	let t;
	try {
		t = readFileSync(chemin, 'utf8');
	} catch {
		return;
	}
	const lignes = t.split(/(\r?\n)/);
	let n = 0;
	for (let i = 0; i < lignes.length; i += 2) {
		const nl = f(lignes[i]);
		if (nl !== lignes[i]) {
			lignes[i] = nl;
			n++;
		}
	}
	if (n) {
		writeFileSync(chemin, lignes.join(''));
		total += n;
	}
}

// 1. Textes de l'interface, toutes les langues.
const dossierMessages = join(racine, 'frontend', 'messages');
for (const f of readdirSync(dossierMessages).filter((n) => n.endsWith('.json'))) {
	traiter(join(dossierMessages, f), renommerLigneJson);
}

// 2. Manifeste de l'appli (nom, description) et page HTML.
traiter(join(racine, 'frontend/static/app.webmanifest'), (l) =>
	renommerLigneJson(l).replace(
		'"Modern Docker container management platform"',
		'"Ton serveur maison, simplement"'
	)
);
traiter(join(racine, 'frontend/src/app.html'), renommer);

console.log(`Nestor : ${total} lignes renommées.`);

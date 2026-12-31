// Construit le site dans dist/, sans aucune dépendance : node site/build.mjs [adresse publique]
import { createHash } from 'node:crypto';
import {
	cpSync,
	existsSync,
	mkdirSync,
	readFileSync,
	readdirSync,
	rmSync,
	statSync,
	writeFileSync
} from 'node:fs';
import { basename, extname, join } from 'node:path';
import { fileURLToPath } from 'node:url';

import { mouvements } from './loutre.mjs';
import { page, perdu } from './page.mjs';
import en from './textes/en.mjs';
import fr from './textes/fr.mjs';

const ici = fileURLToPath(new URL('.', import.meta.url));
const sortie = join(ici, 'dist');
const site = (process.argv[2] ?? 'https://nestor.fanixstudio.com').replace(/\/$/, '');
// La durée du film, en secondes ; sans les fichiers du film, le site se construit sans lui.
const duree = existsSync(join(ici, 'film', 'duree.txt'))
	? readFileSync(join(ici, 'film', 'duree.txt'), 'utf8').trim()
	: null;

rmSync(sortie, { recursive: true, force: true });
mkdirSync(join(sortie, '_'), { recursive: true });

const publies = new Map();
/** Publie un fichier sous un nom qui change avec son contenu, et donne son adresse. */
function publier(nom, contenu = readFileSync(join(ici, nom))) {
	if (!publies.has(nom)) {
		const empreinte = createHash('sha256').update(contenu).digest('hex').slice(0, 10);
		const fin = extname(nom);
		const adresse = `/_/${basename(nom, fin)}.${empreinte}${fin}`;
		writeFileSync(join(sortie, adresse), contenu);
		publies.set(nom, adresse);
	}
	return publies.get(nom);
}

/** Espaces insécables du français, pour ne jamais voir un « ? » seul au début d'une ligne. */
function typographie(valeur) {
	if (typeof valeur === 'string') {
		return valeur
			.replace(/ ([?!;»])/g, '\u202f$1')
			.replace(/ :/g, '\u00a0:')
			.replace(/« /g, '«\u202f')
			.replace(/(\d) (heures|bits|applis|%)/g, '$1\u00a0$2');
	}
	if (Array.isArray(valeur)) return valeur.map(typographie);
	if (valeur && typeof valeur === 'object')
		return Object.fromEntries(Object.entries(valeur).map(([k, v]) => [k, typographie(v)]));
	return valeur;
}

const style = `${readFileSync(join(ici, 'style.css'), 'utf8')}\n${mouvements()}`;
publier(
	'style.css',
	style
		.replace(/\/\*[\s\S]*?\*\//g, '')
		.replace(/url\('([^']+)'\)/g, (_, nom) => `url('${publier(nom)}')`)
		.replace(/\s*\n\s*/g, '\n')
		.replace(/\n+/g, '\n')
);

const langues = [typographie(fr), en];
for (const t of langues) {
	mkdirSync(join(sortie, t.langue), { recursive: true });
	writeFileSync(join(sortie, t.langue, 'index.html'), page(publier, t, site, duree));
}
writeFileSync(join(sortie, '404.html'), perdu(publier, langues, site));
writeFileSync(
	join(sortie, 'robots.txt'),
	`User-agent: *\nAllow: /\nSitemap: ${site}/sitemap.xml\n`
);
writeFileSync(
	join(sortie, 'sitemap.xml'),
	`<?xml version="1.0" encoding="UTF-8"?>\n<urlset xmlns="http://www.sitemaps.org/schemas/sitemap/0.9">${langues.map((t) => `<url><loc>${site}/${t.langue}/</loc></url>`).join('')}</urlset>\n`
);
cpSync(join(ici, 'police', 'OFL.txt'), join(sortie, '_', 'OFL.txt'));
// À une adresse qui ne change pas, pour la carte du site dans Nestor.
cpSync(join(ici, 'images', 'icone.svg'), join(sortie, 'icone.svg'));

const poids = (dossier) =>
	readdirSync(dossier, { recursive: true }).reduce(
		(total, f) => total + (statSync(join(dossier, f)).size || 0),
		0
	);
console.log(
	`Site construit : ${publies.size} fichiers, ${Math.round(poids(sortie) / 1024)} Ko, ${duree ? 'avec' : 'sans'} le film.`
);

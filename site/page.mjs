// Le gabarit d'une page du site. Aucun texte ici : ils sont dans textes/fr.mjs et textes/en.mjs.
import { loutre } from './loutre.mjs';

const DEPOT = 'https://github.com/GRENECHE-Matheo/nestor';
const DERNIERE = `${DEPOT}/releases/latest/download`;
const SCRIPT = 'https://raw.githubusercontent.com/GRENECHE-Matheo/nestor/main/install/install.sh';
const DEBIAN = {
	fr: 'https://www.debian.org/distrib/index.fr.html',
	en: 'https://www.debian.org/distrib/'
};
const UBUNTU = 'https://ubuntu.com/download/server';

const html = (texte) =>
	texte
		.replaceAll('&', '&amp;')
		.replaceAll('<', '&lt;')
		.replaceAll('>', '&gt;')
		.replaceAll('"', '&quot;');
const lien = (adresse, texte) => `<a href="${adresse}">${html(texte)}</a>`;

/** Une capture : celle du téléphone sur un petit écran, celle de l'ordinateur sinon. */
function capture(f, t, nom, alt, { large = [900, 600], tot = false } = {}) {
	const n = `images/vues/${nom}-${t.langue}`;
	return `<picture><source media="(max-width:819px)" type="image/avif" srcset="${f(`${n}-tel.avif`)}" width="390" height="760"><source media="(max-width:819px)" srcset="${f(`${n}-tel.webp`)}" width="390" height="760"><source type="image/avif" srcset="${f(`${n}.avif`)}" width="${large[0]}" height="${large[1]}"><img src="${f(`${n}.webp`)}" width="${large[0]}" height="${large[1]}" alt="${html(alt)}" ${tot ? 'fetchpriority="high"' : 'loading="lazy"'} decoding="async"></picture>`;
}

const vague = (classe) =>
	`<svg class="vague ${classe}" aria-hidden="true" preserveAspectRatio="none"><defs><pattern id="${classe}" width="240" height="26" patternUnits="userSpaceOnUse"><path d="M0 14C40 2 80 2 120 14C160 26 200 26 240 14V26H0Z"/></pattern></defs><rect width="100%" height="26" fill="url(#${classe})"/></svg>`;

function hero(f, t) {
	const h = t.hero;
	const taille = { large: [1280, 800], tot: true };
	return `<section class="hero" id="haut">
<div class="colonne">
<h1>${h.titre.map((ligne) => `<span>${html(ligne)}</span>`).join(' ')}</h1>
<div class="chapeau"><p>${html(h.texte)}</p>
<div class="actions"><a class="bouton plein" href="#installer">${html(h.installer)}</a><!--film--><a class="bouton" href="#film">${html(h.film)}</a><!--/film--></div></div>
<div class="scene">
<div class="mer"></div>
<div class="fenetre">${capture(f, t, 'hero-simple', h.simple, taille)}</div>
<div class="fenetre dessous">${capture(f, t, 'hero-avance', h.avance, taille)}<div class="nappe"></div></div>
${vague('fond')}
<div class="flotteur">
<p class="dit haut">${html(h.haut)}</p>
<div class="prise">${loutre('idle')}<span class="bouee"><svg viewBox="0 0 24 24" aria-hidden="true"><path d="M8 9.5 12 5.5l4 4M8 14.500l4 4 4-4" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round"/></svg></span></div>
<p class="dit bas">${html(h.bas)}</p>
</div>
${vague('devant')}
<input class="niveau" type="range" min="8" max="92" value="54" aria-label="${html(h.curseur)}" data-valeur="${html(h.valeur)}">
</div>
</div>
</section>`;
}

function envies(f, t) {
	const e = t.envies;
	const galet = (icone) =>
		`<span class="galet"><img src="${f(`images/applis/${icone}.${icone === 'minecraft' ? 'webp' : 'svg'}`)}" width="40" height="40" alt="" loading="lazy"></span>`;
	const morceaux = e.liste.map(([texte, icone, nom], i) => {
		const fin = i === e.liste.length - 1 ? '.' : ',';
		const mots = texte.split(' ');
		const dernier = mots.pop();
		return `${html(mots.join(' '))} <span class="colle">${html(dernier)} ${galet(icone)}<span class="sr"> (${html(nom)})</span>${fin}</span>`;
	});
	return `<section class="envies"><div class="colonne">
<h2>${html(e.titre)}</h2>
<p class="phrase">${morceaux.join(' ')}</p>
<p class="suite">${html(e.suite)}</p>
</div></section>`;
}

function film(f, t, duree) {
	if (!duree) return '<div class="passage"></div>';
	const v = t.film;
	const n = `film/nestor-${t.langue}`;
	return `<section class="film" id="film"><div class="colonne">
<h2>${html(v.titre.replace('%', duree))}</h2>
<div class="ecran"><video src="${f(`${n}.mp4`)}" poster="${f(`${n}.webp`)}" width="1920" height="1080" preload="none" playsinline controls></video>
<button class="lire" type="button" hidden><span><svg viewBox="0 0 24 24" aria-hidden="true"><path d="M8 5.200v13.600c0 .8.9 1.300 1.600.9l10.700-6.800a1 1 0 0 0 0-1.800L9.600 4.300C8.900 3.900 8 4.400 8 5.200Z" fill="currentColor"/></svg>${html(v.lire)}</span></button></div>
<p class="son">${html(v.son)} ${html(v.musique)} <a href="https://freemusicarchive.org/music/Ketsa/cc-by-free-to-use-for-anything/rockets/">${html(v.morceau)}</a>, Ketsa (<a href="${v.licence}">CC BY 4.0</a>), ${html(v.modifiee)}</p>
</div></section>`;
}

function semaine(f, t) {
	const s = t.semaine;
	return `<section class="semaine" id="semaine"><div class="colonne">
<div class="entete"><h2>${html(s.titre)}</h2><p>${html(s.texte)}</p></div>
<div class="jours"><ol>${s.jours
		.map(
			(
				j
			) => `<li class="jour"><div class="recit"><h3><span class="nom">${html(j.nom)}</span> ${html(j.phrase)}</h3>
<p>${html(j.texte)}</p></div>
<figure>${loutre(j.pose, 'perchee')}<div class="fenetre">${capture(f, t, j.vue, j.image)}</div></figure></li>`
		)
		.join('\n')}</ol><div class="vitrine" hidden></div></div>
</div></section>`;
}

function installer(t) {
	const i = t.installer;
	const langue = t.langue === 'fr' ? '' : 'NESTOR_LANG=en ';
	const ligne = (commande, fixe = '') =>
		`<div class="ligne"><code${fixe}>${commande}</code><button class="copier" type="button" data-copie="${html(i.copie)}" hidden>${html(i.copier)}</button></div>`;
	const maison = ligne(html(`curl -fsSL ${SCRIPT} | sudo ${langue}sh`));
	const domaine = ligne(
		`${html(`curl -fsSL ${SCRIPT} | sudo ${langue}sh -s -- `)}<b class="domaine" data-exemple="${html(i.exemple)}">${html(i.exemple)}</b>`
	);
	const etapes = (liste, rang, ajout) =>
		`<ol class="etapes">${liste.map((e, n) => `<li>${html(e)}${ajout[n] ?? ''}</li>`).join('')}</ol>`;
	const champ = `<label class="champ" hidden><span>${html(i.champ)}</span><input type="text" inputmode="url" autocomplete="off" autocapitalize="off" spellcheck="false" placeholder="${html(i.exemple)}" maxlength="253"></label>`;
	const [avant, apres] = i.docker.split('%');
	return `<section class="installer" id="installer"><div class="colonne">
<div class="entete"><h2>${html(i.titre)}</h2>
<p>${html(i.texte).replace('%1', lien(DEBIAN[t.langue], 'Debian')).replace('%2', lien(UBUNTU, 'Ubuntu Server'))}</p></div>
<div class="pose">
<fieldset class="choix"><legend>${html(i.choix)}</legend>
<label><input type="radio" name="lieu" value="maison" checked><span>${html(i.maison)}</span></label>
<label><input type="radio" name="lieu" value="domaine"><span>${html(i.domaine)}</span></label></fieldset>
<div class="voie maison">${etapes(i.etapesMaison, 0, [maison])}</div>
<div class="voie domaine">${etapes(i.etapesDomaine, 1, [champ, domaine])}</div>
<p class="petit">${html(avant)}${lien(`${DEPOT}/blob/main/install/install.sh`, i.lireScript)}${html(apres)}</p>
</div>
<div class="appareils"><h3>${html(i.appareils)}</h3><p>${html(i.appareilsTexte)}</p>
<ul>
<li><a class="bouton clair" href="${DERNIERE}/Nestor-Windows.exe">${html(i.windows)}</a><p class="petit">${html(i.windowsNote)}</p></li>
<li><a class="bouton clair" href="${DERNIERE}/Nestor-Linux.AppImage">${html(i.linux)}</a><p class="petit">AppImage, ${lien(`${DERNIERE}/Nestor-Linux.deb`, '.deb')} ${t.langue === 'fr' ? 'ou' : 'or'} ${lien(`${DERNIERE}/Nestor-Linux.rpm`, '.rpm')}</p></li>
<li><strong>${html(i.telephone)}</strong><p class="petit">${html(i.telephoneNote)}</p></li>
</ul></div>
</div></section>`;
}

const questions = (t) => `<section class="questions" id="questions"><div class="colonne">
<h2>${html(t.questions.titre)}</h2>
<div class="liste">${t.questions.liste.map(([q, r], i) => `<details${i ? '' : ' open'}><summary>${html(q)}</summary><p>${html(r)}</p></details>`).join('')}</div>
</div></section>`;

const docker = (f, t) => `<section class="docker"><div class="colonne">
<div class="entete"><h2>${html(t.docker.titre)}</h2><p>${html(t.docker.texte)}</p></div>
<div class="fenetre">${capture(f, t, 'docker', t.docker.image, { large: [1000, 600] })}</div>
<dl>${t.docker.points.map(([nom, texte]) => `<div><dt>${html(nom)}</dt><dd>${html(texte)}</dd></div>`).join('')}</dl>
<p class="conseil">${html(t.docker.conseil)}</p>
</div></section>`;

function pied(t) {
	const p = t.pied;
	const [avant, apres] = p.notes[0].split('%');
	return `<footer><div class="colonne">
<a class="remonter" href="#haut">${loutre('wave')}<span>${html(p.remonter)}</span></a>
<ul class="liens"><li>${lien(DEPOT, p.code)}</li><li>${lien(`${DEPOT}/releases`, p.versions)}</li><li>${lien(`${DEPOT}/issues/new/choose`, p.idee)}</li><li>${lien(`${DEPOT}/security/policy`, p.securite)}</li><li>${lien('https://fanixstudio.com/privacy', p.mentions)}</li></ul>
<div class="notes"><p>${html(avant)}${lien('https://github.com/getarcaneapp/arcane', 'Arcane')}${html(apres)}</p><p>${html(p.notes[1])}</p><p>${html(p.notes[2])} ${html(p.studio)}</p></div>
</div></footer>`;
}

function tete(f, t, site, { titre, description, adresse, indexer = true }) {
	const langues = ['fr', 'en']
		.map((l) => `<link rel="alternate" hreflang="${l}" href="${site}/${l}/">`)
		.concat(`<link rel="alternate" hreflang="x-default" href="${site}/">`)
		.join('');
	return `<meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1">
<title>${html(titre)}</title>
${description ? `<meta name="description" content="${html(description)}">` : ''}
${
	indexer
		? `<link rel="canonical" href="${site}${adresse}">${langues}
<meta property="og:type" content="website"><meta property="og:site_name" content="Nestor"><meta property="og:url" content="${site}${adresse}"><meta property="og:title" content="${html(titre)}"><meta property="og:description" content="${html(description)}"><meta property="og:image" content="${site}${f(`images/partage-${t.langue}.png`)}"><meta property="og:image:width" content="1200"><meta property="og:image:height" content="630"><meta property="og:locale" content="${t.langue === 'fr' ? 'fr_FR' : 'en_GB'}"><meta name="twitter:card" content="summary_large_image">`
		: '<meta name="robots" content="noindex">'
}
<meta name="theme-color" content="#F2FBF9"><meta name="color-scheme" content="light">
<link rel="icon" href="${f('images/icone.svg')}" type="image/svg+xml"><link rel="apple-touch-icon" href="${f('images/icone-180.png')}">
<link rel="preload" as="font" type="font/woff2" href="${f('police/titre.woff2')}" crossorigin><link rel="preload" as="font" type="font/woff2" href="${f('police/texte.woff2')}" crossorigin>
<link rel="stylesheet" href="${f('style.css')}">`;
}

/** La page d'accueil d'une langue. `f` donne l'adresse publiée d'un fichier. */
export function page(f, t, site, duree) {
	const m = t.menu;
	const corps = `<a class="saut" href="#contenu">${html(t.saut)}</a>
<header><div class="colonne"><a class="marque" href="#haut">${loutre('idle', 'still')}<span>Nestor</span></a>
<nav aria-label="${html(m.nom)}"><a href="#semaine">${html(m.semaine)}</a><a href="#installer">${html(m.installer)}</a><a href="#questions">${html(m.questions)}</a><a href="${DEPOT}">GitHub</a></nav>
<a class="langue" href="/${t.autre.langue}/" lang="${t.autre.langue}" hreflang="${t.autre.langue}">${html(t.autre.nom)}</a></div></header>
<main id="contenu">
${hero(f, t)}
${envies(f, t)}
${film(f, t, duree)}
<div class="profond">
${semaine(f, t)}
${installer(t)}
${questions(t)}
${docker(f, t)}
</div>
</main>
${pied(t)}`;
	const sansFilm = duree
		? corps.replaceAll(/<!--\/?film-->/g, '')
		: corps.replace(/<!--film-->[\s\S]*?<!--\/film-->/, '');
	return `<!doctype html>
<html lang="${t.langue}">
<head>
${tete(f, t, site, { titre: t.titre, description: t.description, adresse: `/${t.langue}/` })}
<script type="module" src="${f('script.js')}"></script>
</head>
<body>
${sansFilm}
</body>
</html>
`;
}

/** La page « introuvable », dans les deux langues. */
export function perdu(f, langues, site) {
	return `<!doctype html>
<html lang="fr">
<head>
${tete(f, langues[0], site, { titre: 'Nestor, 404', indexer: false })}
</head>
<body class="perdu"><main>${loutre('oops')}${langues
		.map(
			(t) =>
				`<div lang="${t.langue}"><h1>${html(t.perdu.titre)}</h1><p>${lien(`/${t.langue}/`, t.perdu.lien)}</p></div>`
		)
		.join('')}</main></body>
</html>
`;
}

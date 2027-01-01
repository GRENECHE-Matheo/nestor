// Le film de Nestor : tout le mouvement est calé sur la musique (121 battements par minute).
// Dans un navigateur il se joue ; rendre.mjs l'avance image par image avec window.aller(ms).
import { animer } from './marionnette.js';
import { NESTOR, TEXTES } from './scenario.js';

const LANGUE = new URLSearchParams(location.search).get('l') ?? 'fr';
const T = TEXTES[LANGUE];
const LIGNE = 760; // la surface de l'eau
const DESSOUS = 1000; // sous la surface, là où l'on attend les applis
const FOND = 2200; // où commence le décor du fond
const TEMPS = 60000 / 121;
/** L'instant d'une mesure et d'un temps, en millisecondes. */
const m = (mesure, temps = 0) => (mesure * 4 + temps) * TEMPS;
export const DUREE = m(24, 2.5);

// Les textes se mesurent : il faut la vraie police avant de les poser.
await Promise.all([
	document.fonts.load('800 99px "Nestor Titre"'),
	document.fonts.load('600 99px "Nestor Texte"')
]);

const monde = document.querySelector('.monde');
let graine = 7;
const hasard = (a = 0, b = 1) => {
	graine = (graine * 16807) % 2147483647;
	return a + ((graine - 1) / 2147483646) * (b - a);
};

/** Un ressort amorti, sous forme de courbe pour le navigateur. */
function ressort(rebond, tours) {
	const points = Array.from({ length: 61 }, (_, i) => {
		const t = i / 60;
		return (1 - Math.exp(-rebond * t) * Math.cos(tours * Math.PI * 2 * t)).toFixed(4);
	});
	points[60] = '1';
	return `linear(${points.join(',')})`;
}
const BOUCHON = ressort(6, 1.6);
const SOUPLE = ressort(7, 0.9);
const SORTIE = 'cubic-bezier(.5,0,.9,.4)';
const GLISSE = 'cubic-bezier(.6,0,.15,1)';

function poser(classe, style = {}, contenu = '', parent = monde) {
	const e = document.createElement('div');
	e.className = classe;
	e.innerHTML = contenu;
	Object.assign(e.style, style);
	parent.append(e);
	return e;
}
const jouer = (e, etapes, debut, duree, easing = 'linear') =>
	e.animate(etapes, { delay: debut, duration: duree, easing, fill: 'forwards' });
/** N'existe à l'écran qu'entre deux instants : hors de là, la caméra peut passer. */
const montrer = (e, debut, fin) => {
	e.style.visibility = 'hidden';
	jouer(e, { visibility: ['visible', 'visible'] }, debut, 1);
	if (fin !== undefined) jouer(e, { visibility: ['hidden', 'hidden'] }, fin, 1);
};

const vague = (couleur, creux) =>
	`<svg width="2880" height="60"><defs><pattern id="v${couleur.slice(1)}" width="480" height="60" patternUnits="userSpaceOnUse"><path fill="${couleur}" d="M0 30C80 ${30 - creux} 160 ${30 - creux} 240 30C320 ${30 + creux} 400 ${30 + creux} 480 30V60H0Z"/></pattern></defs><rect width="2880" height="60" fill="url(#v${couleur.slice(1)})"/></svg>`;

// ——— L'humeur de Nestor, d'un bout à l'autre du film ———
const PARTITION = [
	[0, 'guette'],
	[m(0, 2), 'coucou'],
	[m(3), 'calme', { vers: 1 }],
	[m(4), 'content'],
	[m(7), 'cherche'],
	[m(8), 'content'],
	[m(9), 'calme', { vers: 1 }],
	[m(9, 2), 'inquiet', { vers: 1 }],
	[m(11), 'calme', { vers: 1 }],
	[m(11, 2), 'content'],
	[m(14), 'calme', { vers: 1 }],
	[m(15), 'content'],
	[m(16), 'coucou'],
	[m(17), 'calme', { vers: 1 }],
	[m(20, 3), 'content'],
	[m(22), 'coucou']
];

// ——— Le décor, de l'arrière vers l'avant ———
poser('ciel');
poser('vague lente', { top: `${LIGNE - 74}px` }, vague('#aeeae3', 26));
poser('', {
	top: `${LIGNE - 15}px`,
	left: 0,
	width: '1920px',
	height: '1100px',
	background: '#aeeae3'
});
poser('vague', { top: `${LIGNE - 50}px`, animationDuration: '8s' }, vague('#66d9cd', 24));
poser('', {
	top: `${LIGNE + 9}px`,
	left: 0,
	width: '1920px',
	height: '1100px',
	background: '#66d9cd'
});
const derriere = poser('', { inset: 0 });
const scene = poser('', { inset: 0 });
const gouttes = poser('', { inset: 0 });
poser('eau', { top: `${LIGNE + 19}px` });
poser(
	'vague lente',
	{ top: `${LIGNE - 30}px`, animationDuration: '5s' },
	vague('#00beac', 20)
).style.opacity = 0.94;
const devant = poser('', { inset: 0 });
// Ce qui est sous l'eau se voit de mieux en mieux, une fois la surface passée.
const fond = poser('', {
	left: 0,
	top: 0,
	width: '1920px',
	height: `${FOND + 2000}px`,
	maskImage: `linear-gradient(transparent ${LIGNE + 12}px, #000 ${LIGNE + 120}px)`
});
const textes = poser('', { inset: 0 });

// ——— Les gestes ———
/** Un plouf : une bosse d'eau, et des gouttes qui retombent. */
function plouf(x, quand, n = 16, force = 1, ou = gouttes) {
	const bosse = poser(
		'bosse',
		{ left: `${x}px`, top: `${LIGNE - 70}px` },
		'<svg viewBox="0 0 360 90" width="360" height="90"><path d="M0 90C90 90 120 6 180 6C240 6 270 90 360 90Z"/></svg>',
		gouttes
	);
	jouer(
		bosse,
		[
			{ scale: '.5 0' },
			{ scale: `${0.8 + force * 0.4} ${force}`, offset: 0.22, easing: 'ease-in-out' },
			{ scale: `${1.1 + force * 0.6} 0` }
		],
		quand - 30,
		620
	);
	for (let i = 0; i < n; i++) {
		const angle = hasard(-1, 1);
		const vx = angle * hasard(260, 620) * force;
		const vy = hasard(620, 1350) * (1 - Math.abs(angle) * 0.45) * Math.sqrt(force);
		const g = 3000;
		const vol = ((2 * vy) / g) * 1000 + 60;
		const taille = hasard(10, 36) * (0.7 + force * 0.3);
		const goutte = poser(
			'goutte',
			{
				left: `${x + angle * 70 * force}px`,
				top: `${LIGNE}px`,
				width: `${taille}px`,
				height: `${taille}px`,
				margin: `${-taille / 2}px`,
				background: hasard() > 0.4 ? '#00beac' : '#66d9cd'
			},
			'',
			ou
		);
		const pas = Array.from({ length: 13 }, (_, k) => {
			const t = ((k / 12) * vol) / 1000;
			return {
				translate: `${vx * t}px ${-(vy * t - (g * t * t) / 2)}px`,
				scale: `${1 - (k / 12) * 0.35}`,
				opacity: 1
			};
		});
		jouer(goutte, pas, quand + hasard(0, 50), vol);
		jouer(goutte, { opacity: [0, 0] }, quand + vol + 50, 1);
	}
}

function bulles(x, y, quand, n, { large = 120, haut = 500, duree = 1600, ou = devant } = {}) {
	for (let i = 0; i < n; i++) {
		const taille = hasard(12, 46);
		const b = poser(
			'bulle',
			{
				left: `${x + hasard(-large, large)}px`,
				top: `${y + hasard(-20, 60)}px`,
				width: `${taille}px`,
				height: `${taille}px`
			},
			'',
			ou
		);
		const derive = hasard(-40, 40);
		const depart = quand + hasard(0, duree * 0.7);
		const vie = duree * hasard(0.6, 1);
		jouer(
			b,
			[
				{ translate: '0 0', scale: 0.3, opacity: 0 },
				{ translate: `${derive}px ${-haut * 0.3}px`, scale: 1, opacity: 1, offset: 0.25 },
				{ translate: `${-derive}px ${-haut * 0.8}px`, scale: 1, opacity: 1, offset: 0.85 },
				{ translate: `0 ${-haut}px`, scale: 1.25, opacity: 0 }
			],
			depart,
			vie
		);
	}
}

/** Des mots qui remontent comme des bouchons, en se gonflant ; ils coulent à la fin. */
function dire(
	lignes,
	{
		x,
		y,
		taille,
		debut,
		fin,
		max = 635,
		couleur = 'inherit',
		large = 108,
		cadence = TEMPS / 4,
		instants,
		doux = false,
		parent = textes
	}
) {
	const bloc = poser(
		'texte',
		{
			left: `${x}px`,
			top: `${y}px`,
			fontSize: `${taille}px`,
			color: couleur
		},
		'',
		parent
	);
	bloc.innerHTML = lignes
		.map(
			(l) =>
				`<span class="ligne${doux ? ' doux' : ''}">${l
					.split(' ')
					.map((mot) => `<span class="mot">${mot}</span>`)
					.join(' ')}</span>`
		)
		.join('');
	const mots = [...bloc.querySelectorAll('.mot')];
	for (const mot of mots) mot.style.fontStretch = `${large}%`;
	const vraie = bloc.scrollWidth;
	if (vraie > max) bloc.style.fontSize = `${(taille * max) / vraie}px`;
	for (const mot of mots) mot.style.fontStretch = '';
	mots.forEach((mot, i) => {
		const t = (instants?.[i] ?? debut + i * cadence) - 90; // le mot est en place sur le temps
		jouer(mot, [{ opacity: 0 }, { opacity: 1 }], t, 90);
		jouer(mot, { translate: ['0 .75em', '0 0'] }, t, 760, BOUCHON);
		jouer(
			mot,
			{ fontStretch: [doux ? '100%' : '75%', doux ? '100%' : `${large}%`] },
			t,
			620,
			SOUPLE
		);
		if (fin !== undefined)
			jouer(mot, { translate: ['0 0', '0 .45em'], opacity: [1, 0] }, fin + i * 22, 190, SORTIE);
	});
	return bloc;
}

/** Des phrases qui se suivent comme sur un compteur : seuls les mots qui changent tournent, sur le temps. */
function defiler(phrases, instants, fin, { x, y, taille, large }) {
	const bloc = poser(
		'texte defile',
		{ left: `${x}px`, top: `${y}px`, fontSize: `${taille}px`, fontStretch: `${large}%` },
		'',
		textes
	);
	const TOUR = 340;
	const tour = (mot, de, vers, quand) =>
		jouer(
			mot,
			{ translate: [`0 ${de}em`, `0 ${vers}em`], visibility: ['visible', 'visible'] },
			quand,
			TOUR,
			'cubic-bezier(.5,0,.1,1)'
		);
	let avant = [];
	phrases.forEach((phrase, i) => {
		const mesure = poser('', { position: 'static' }, '', bloc);
		mesure.innerHTML = phrase
			.split(' ')
			.map((mot) => `<span>${mot}</span>`)
			.join(' ');
		const places = [...mesure.children].map((e) => [e.textContent, e.offsetLeft]);
		mesure.remove();
		const quand = instants[i] - TOUR * 0.85; // en place sur le temps
		avant = places.map(([mot, gauche], k) => {
			if (avant[k]?.mot === mot) return avant[k];
			if (avant[k]) tour(avant[k].e, 0, -1.7, quand);
			const cran = poser('cran', { left: `${gauche}px` }, `<span>${mot}</span>`, bloc);
			const e = cran.firstElementChild;
			tour(e, 1.7, 0, quand);
			return { mot, e };
		});
	});
	for (const { e } of avant) tour(e, 0, -1.7, fin);
}

function fenetre(
	image,
	{ x = 830, haut = 200, debut, fin, classe = '', w = 1050, h = 700, parent = scene }
) {
	const f = poser(
		`fenetre ${classe}`,
		{ left: `${x}px`, top: `${haut}px`, width: `${w}px`, height: `${h}px` },
		`<div class="tangue"><div class="verre"><div class="image"><img src="vues/${image}-${LANGUE}.avif"></div></div></div>`,
		parent
	);
	// Elle part un peu avant, pour jaillir sur le temps.
	montrer(f, debut - 240, fin === undefined ? undefined : fin + 500);
	jouer(f, { translate: ['0 900px', '0 0'] }, debut - 230, 1100, SOUPLE);
	jouer(f, { rotate: ['5deg', '0deg'] }, debut - 230, 1300, BOUCHON);
	if (parent === scene)
		for (const part of [0.2, 0.5, 0.82]) plouf(x + w * part, debut - 90 + part * 60, 9, 0.75);
	if (fin !== undefined) {
		jouer(f, { translate: ['0 0', '0 950px'], rotate: ['0deg', '-4deg'] }, fin, 480, SORTIE);
		if (parent === scene) {
			plouf(x + w * 0.35, fin + 330, 8, 0.6);
			plouf(x + w * 0.7, fin + 360, 8, 0.6);
		}
	}
	return f;
}

/** Un téléphone qui sort de l'eau. `vues` : les écrans, empilés ; le premier est visible. */
function telephone(vues, { x, haut, w = 420, debut, fin, penche = 0, parent = scene }) {
	const h = (w * 844) / 390;
	const t = poser(
		'telephone',
		{
			left: `${x - w / 2}px`,
			top: `${haut}px`,
			width: `${w}px`,
			height: `${h}px`,
			rotate: `${penche}deg`
		},
		`<div class="tangue"><div class="ecran">${vues.map((v) => `<div class="image"><img src="vues/${v}-${LANGUE}.avif"></div>`).join('')}</div></div>`,
		parent
	);
	montrer(t, debut - 240, fin === undefined ? undefined : fin + 500);
	jouer(t, { translate: ['0 900px', '0 0'] }, debut - 230, 1100, SOUPLE);
	jouer(t, { rotate: [`${penche + 9}deg`, `${penche}deg`] }, debut - 230, 1300, BOUCHON);
	plouf(x - 90, debut - 90, 12, 0.9);
	plouf(x + 90, debut - 60, 12, 0.9);
	if (fin !== undefined) {
		jouer(
			t,
			{ translate: ['0 0', '0 950px'], rotate: [`${penche}deg`, `${penche - 5}deg`] },
			fin,
			480,
			SORTIE
		);
		plouf(x, fin + 330, 12, 0.8);
	}
	return t;
}

function galet(icone, { x, y = LIGNE - 34, parent = scene, taille = 1, dessin }) {
	const porte = poser('porte', { left: `${x}px`, top: `${y}px`, position: 'absolute' }, '', parent);
	const fin = icone === 'minecraft' ? 'webp' : 'svg';
	const g = poser(
		'tangue',
		{ width: 0, height: 0 },
		`<div class="galet" style="scale:${taille}">${dessin ?? `<img src="../images/applis/${icone}.${fin}">`}</div>`,
		porte
	);
	return { porte, galet: g.firstElementChild };
}

/** Nestor. Il apparaît à plusieurs endroits, mais c'est toujours le même : ses expressions suivent une seule partition. */
const nestors = [];
function loutre({ x, large, parent = scene, y = LIGNE + 46 }) {
	const haut = (large * 122) / 128;
	const l = poser(
		'loutre',
		{ left: `${x - large / 2}px`, top: `${y - haut}px`, width: `${large}px`, height: `${haut}px` },
		`<div class="tangue">${NESTOR.svg}</div>`,
		parent
	);
	nestors.push(animer(l.querySelector('svg'), PARTITION, NESTOR.bouches, TEMPS));
	return l;
}
const sortir = (e, quand, de = 620) => {
	quand -= 140; // il jaillit sur le temps
	jouer(e, { translate: [`0 ${de}px`, '0 0'] }, quand, 950, BOUCHON);
	jouer(
		e,
		[{ scale: '.86 1.16' }, { scale: '1.06 .94', offset: 0.35 }, { scale: '1 1' }],
		quand,
		800,
		'ease-out'
	);
};
const plonger = (e, quand, de = 620) =>
	jouer(
		e,
		[
			{ translate: '0 0' },
			{ translate: '0 -34px', offset: 0.35, easing: SORTIE },
			{ translate: `0 ${de}px` }
		],
		quand,
		460
	);

const FLECHE =
	'<svg viewBox="0 0 24 24" width="74" height="74"><path d="M5 2.500 19.500 12.200l-6.300 1.100 3.700 6.900-3.200 1.700-3.700-7L5.500 19.500Z" fill="#0c1716" stroke="#fff" stroke-width="1.500" stroke-linejoin="round"/></svg>';
/** La souris vient, clique, et repart. `x` et `y` sont dans la fenêtre, de 0 à 1. */
function cliquer(f, [x, y], quand, parent = f.querySelector('.image')) {
	const s = poser(
		'fleche',
		{ position: 'absolute', left: `${x * 100}%`, top: `${y * 100}%` },
		FLECHE,
		parent
	);
	const o = poser(
		'onde',
		{ position: 'absolute', left: `${x * 100}%`, top: `${y * 100}%` },
		'',
		parent
	);
	jouer(s, { opacity: [0, 1] }, quand - 800, 120);
	jouer(s, { translate: ['260px 330px', '-4px -2px'] }, quand - 800, 680, GLISSE);
	jouer(
		s,
		[{ scale: 1 }, { scale: 0.78, offset: 0.4 }, { scale: 1 }],
		quand - 90,
		240,
		'ease-in-out'
	);
	jouer(o, { scale: [0.2, 1.7], opacity: [1, 0] }, quand, 520, 'cubic-bezier(.1,.7,.3,1)');
	jouer(s, { opacity: [1, 0], translate: ['-4px -2px', '40px 60px'] }, quand + 420, 260, 'ease-in');
}

/** Une appli vole d'un point à un autre ; `haut` est la hauteur de la courbe. */
const voler = (e, [x0, y0], [x1, y1], haut, debut, duree, tailles = [1, 1]) =>
	jouer(
		e,
		Array.from({ length: 25 }, (_, k) => {
			const t = k / 24;
			return {
				translate: `${x0 + (x1 - x0) * t}px ${y0 + (y1 - y0) * t - haut * 4 * t * (1 - t)}px`,
				scale: `${tailles[0] + (tailles[1] - tailles[0]) * Math.min(1, t * 2)}`
			};
		}),
		debut,
		duree
	);
/** Une appli tombée à l'eau s'enfonce, remonte, et flotte. */
const flotter = (e, [x, y], quand, creux = 80) =>
	jouer(
		e,
		[0, creux, -creux * 0.33, creux * 0.1, 0].map((d, i) => ({
			translate: `${x}px ${y + d}px`,
			offset: [0, 0.2, 0.5, 0.76, 1][i],
			easing: 'ease-in-out'
		})),
		quand,
		1100,
		'ease-out'
	);
const secouer = (quand, force = 14) => {
	for (const plan of [scene, devant, textes])
		jouer(
			plan,
			[0, 1, -0.85, 0.6, -0.4, 0.2, 0].map((d) => ({
				transform: `translate(${d * force}px,${(d * force) / 2}px)`
			})),
			quand,
			380
		);
};
/** La caméra descend ou remonte dans l'eau. */
const camera = (de, vers, debut, fin, courbe) =>
	jouer(
		monde,
		{ translate: [`0 ${-de}px`, `0 ${-vers}px`] },
		debut,
		fin - debut,
		`cubic-bezier(${courbe})`
	);
/** La même courbe que le navigateur, pour suivre la caméra à l'image près. */
const bezier =
	([x1, y1, x2, y2]) =>
	(x) => {
		const a = (t, p, q) => 3 * (1 - t) ** 2 * t * p + 3 * (1 - t) * t * t * q + t ** 3;
		let [bas, haut] = [0, 1];
		for (let i = 0; i < 24; i++) {
			const t = (bas + haut) / 2;
			if (a(t, x1, x2) < x) bas = t;
			else haut = t;
		}
		return a(bas, y1, y2);
	};
/**
 * Nestor plonge avec la caméra : il prend son élan, passe sous l'eau, et reste devant nous jusqu'en bas.
 * `dehors` est la loutre vue au-dessus de l'eau, `dedans` celle vue dessous : un seul et même chemin.
 */
function suivre(dehors, dedans, quand, { debut, fin, fond: profondeur, courbe, pied }) {
	const suite = bezier(courbe);
	const doux = (v) => (1 - Math.cos(Math.PI * Math.min(1, Math.max(0, v)))) / 2;
	const total = fin - quand;
	const arrivee = pied - LIGNE - 46;
	const chemin = Array.from({ length: 81 }, (_, k) => {
		const t = (k / 80) * total;
		const ecran =
			-34 * doux(t / 160) +
			320 * doux((t - 150) / 300) +
			(arrivee - 286) * doux((t - 430) / (total - 430));
		return (
			ecran + profondeur * suite(Math.min(1, Math.max(0, (quand + t - debut) / (fin - debut))))
		);
	});
	jouer(dehors, { translate: chemin.map((y) => `0 ${y}px`) }, quand, total);
	jouer(dedans, { translate: chemin.map((y) => `0 ${y - profondeur - arrivee}px`) }, quand, total);
	montrer(dedans, quand);
	paraitre(dedans, quand + 220);
}
/** Ce qui coule se devine à travers l'eau, puis se voit tout à fait. */
const paraitre = (e, quand) => {
	e.style.opacity = 0;
	jouer(e, { opacity: [0, 1] }, quand, 320, 'ease-in-out');
};
const tourner = (x, y, degres) => {
	const a = (degres * Math.PI) / 180;
	return [x * Math.cos(a) - y * Math.sin(a), x * Math.sin(a) + y * Math.cos(a)];
};

/** Un doigt touche l'écran. */
function toucher(t, [x, y], quand) {
	const place = { position: 'absolute', left: `${x * 100}%`, top: `${y * 100}%` };
	const parent = t.querySelector('.ecran');
	const o = poser('onde', place, '', parent);
	const d = poser('doigt', place, '', parent);
	jouer(d, { opacity: [0, 1], scale: [1.9, 1] }, quand - 260, 260, 'ease-in');
	jouer(d, { opacity: [1, 0], scale: [1, 1.5] }, quand + 120, 260, 'ease-out');
	jouer(o, { scale: [0.3, 2.2], opacity: [1, 0] }, quand, 560, 'cubic-bezier(.1,.7,.3,1)');
}

// ——— 1. Voici Nestor ———
{
	const quand = m(0, 2);
	const l = loutre({ x: 1330, large: 640 });
	// Ses yeux dépassent déjà ; il regarde à gauche, à droite, puis prend son élan sous l'eau.
	jouer(
		l,
		[
			{ translate: '0 246px', easing: 'ease-in-out' },
			{ translate: '0 226px', offset: 0.45, easing: 'ease-in-out' },
			{ translate: '0 232px', offset: 0.72, easing: 'cubic-bezier(.6,0,.9,.6)' },
			{ translate: '0 440px' }
		],
		0,
		quand - 145
	);
	sortir(l, quand, 440);
	plouf(1330, quand - 20, 34, 1.5, derriere);
	dire(T.voici, {
		x: 150,
		y: 210,
		taille: 190,
		debut: m(0, 3),
		fin: m(1, 3),
		max: 800,
		large: 116,
		cadence: TEMPS
	});
	plonger(l, m(1, 3), 760);
	plouf(1330, m(1, 3) + 330, 16, 1, derriere);
}
// ——— Il reste ensuite à gauche, et réagit ———
const nestor = loutre({ x: 350, large: 400 });
sortir(nestor, m(2));
plouf(350, m(2) - 20, 18, 1, derriere);

// ——— 2. Il gère votre serveur, à la maison ———
fenetre('accueil', { debut: m(2), fin: m(3, 3), h: 656, haut: 224 });
dire(T.gere, { x: 120, y: 92, taille: 104, debut: m(2, 1), fin: m(3, 3), cadence: TEMPS / 2 });

// ——— 3. Vos applis tombent à l'eau, une par temps ———
{
	const places = [
		['immich', 975, 0.98],
		['jellyfin', 1312, 0.98],
		['navidrome', 640, 0.92],
		['nextcloud', 1648, 0.94],
		['vaultwarden', 1143, 0.86],
		['home-assistant', 1480, 0.88],
		['paperless-ngx', 807, 0.84],
		['minecraft', 1815, 0.9]
	];
	places.forEach(([icone, x, taille], i) => {
		const arrivee = m(4, i);
		const { porte, galet: g } = galet(icone, { x, taille });
		porte.style.translate = '0 -1000px';
		jouer(
			porte,
			{ translate: ['0 -1000px', '0 0'] },
			arrivee - 330,
			330,
			'cubic-bezier(.45,0,.9,.55)'
		);
		flotter(porte, [0, 0], arrivee, 88);
		jouer(g, { rotate: [`${hasard(-60, 60)}deg`, '0deg'] }, arrivee - 330, 1100, SOUPLE);
		plouf(x, arrivee, 12, 0.85);
		jouer(porte, { translate: ['0 0', '0 520px'] }, m(6, 3) + i * 30, 420, SORTIE);
	});
	defiler(
		T.vos,
		T.vos.map((_, i) => m(4, i * 2)),
		m(6) - 420,
		{ x: 120, y: 150, taille: 176, large: 116 }
	);
	dire(T.reste, {
		x: 120,
		y: 92,
		taille: 164,
		debut: m(6),
		fin: m(6, 3),
		max: 1300,
		large: 116,
		cadence: TEMPS / 2
	});
}

// ——— 4. Une appli ? Un clic. ———
const RADEAU = 1370; // le disque flottera là
const immich = galet('immich', { x: 0, y: 0, taille: 0.82, parent: devant });
{
	const clic = m(8);
	const f = fenetre('catalogue', { debut: m(7), fin: m(8, 1.6) });
	dire([T.appli], { x: 120, y: 150, taille: 124, debut: m(7, 1), fin: clic - 330 });
	dire([T.clic], { x: 120, y: 150, taille: 150, debut: clic, fin: m(8, 3), large: 116 });
	const vue = f.querySelector('.image');
	vue.style.transformOrigin = '96% 50%';
	jouer(vue, { scale: [1, 1.5] }, m(7, 1.4), 900, GLISSE);
	cliquer(f, [0.9, 0.51], clic);
	// L'appli saute de la fenêtre jusque devant Nestor.
	immich.porte.style.opacity = 0;
	jouer(immich.porte, { opacity: [1, 1] }, clic + 40, 1);
	voler(
		immich.porte,
		[1700, 560],
		[690, LIGNE - 34],
		330,
		clic + 40,
		m(8, 2) - clic - 40,
		[0.3, 1.2]
	);
	jouer(immich.galet, { rotate: ['0deg', '-360deg'] }, clic + 40, m(8, 2) - clic - 40);
	plouf(690, m(8, 2), 16, 0.9);
	jouer(immich.porte, { scale: [1.2, 1.2] }, m(8, 2), 1);
	flotter(immich.porte, [690, LIGNE - 34], m(8, 2), 80);
}

// ——— 5. Le disque meurt ? Une copie ailleurs, et tout revient. ———
const DISQUE = `<svg viewBox="0 0 640 240" width="640" height="240">
	<rect width="640" height="240" rx="46" fill="#0c1716"/>
	<circle cx="196" cy="116" r="90" fill="#dff5f1"/><circle cx="196" cy="116" r="90" fill="none" stroke="#9fd8d0" stroke-width="6"/><circle cx="196" cy="116" r="56" fill="none" stroke="#b9e6e0" stroke-width="4"/><circle cx="196" cy="116" r="22" fill="#0c1716"/>
	<path d="M352 196L236 108" stroke="#00beac" stroke-width="17" stroke-linecap="round"/><circle cx="352" cy="196" r="21" fill="#00beac"/>
	<path d="M446 60H520M446 96H586M446 132H586" stroke="#29433f" stroke-width="13" stroke-linecap="round"/>
	<circle class="voyant" cx="572" cy="60" r="13"/>
	<path class="felure" d="M428 -6L398 58L440 92L392 150L424 186L396 246" fill="none" stroke="#f2fbf9" stroke-width="11" stroke-linejoin="round" stroke-dasharray="330" stroke-dashoffset="330"/>
</svg>`;
// Où chaque appli est posée sur le disque, et à quelle hauteur elle saute quand tout revient.
// Sous l'eau puis à la surface, elles se rangent côte à côte, dans cet ordre.
const CARGAISON = [
	['jellyfin', -225, -62, 540],
	['navidrome', -78, -186, 640],
	['nextcloud', -75, -62, 500],
	['vaultwarden', 75, -62, 590],
	['immich', 78, -186, 560],
	['home-assistant', 225, -62, 470]
];
{
	const pont = LIGNE - 168; // le dessus du disque
	const radeau = poser('porte', { left: `${RADEAU}px`, top: `${pont}px` }, '', scene);
	const penche = poser('tangue', { width: 0, height: 0 }, '', radeau);
	const coque = poser('disque', {}, DISQUE, penche);
	radeau.style.translate = '0 900px';
	jouer(radeau, { translate: ['0 900px', '0 0'] }, m(8, 3) - 230, 1100, SOUPLE);
	plouf(RADEAU - 180, m(8, 3) - 90, 12, 0.9);
	plouf(RADEAU + 180, m(8, 3) - 50, 12, 0.9);
	const posees = CARGAISON.filter(([icone]) => icone !== 'immich').map(([icone, x, y]) =>
		galet(icone, { x, y, taille: 0.78, parent: penche })
	);
	// Immich rejoint les autres : le disque s'enfonce un peu sous le choc.
	voler(
		immich.porte,
		[690, LIGNE - 34],
		[RADEAU + 78, pont - 186],
		260,
		m(8, 3),
		TEMPS,
		[1.2, 0.95]
	);
	jouer(immich.porte, { opacity: [0, 0] }, m(9), 1);
	const derniere = galet('immich', { x: 78, y: -186, taille: 0.78, parent: penche });
	derniere.porte.style.opacity = 0;
	jouer(derniere.porte, { opacity: [1, 1] }, m(9), 1);
	jouer(
		penche,
		[0, 26, -9, 4, 0].map((d) => ({ translate: `0 ${d}px` })),
		m(9),
		700,
		'ease-out'
	);
	dire(T.disque, {
		x: 120,
		y: 92,
		taille: 150,
		instants: [m(9), m(9, 0.25), m(9, 2)],
		fin: m(10) - 60,
		max: 760
	});

	// Il lâche.
	const mort = m(9, 2);
	secouer(mort, 18);
	jouer(coque.querySelector('.voyant'), { fill: ['#00beac', '#ff5a4a'] }, mort, 60);
	jouer(coque.querySelector('.felure'), { strokeDashoffset: ['330', '0'] }, mort, 170, 'ease-out');
	jouer(
		penche,
		[0, 7, -6, 5, -4, 3, 5].map((r) => ({ rotate: `${r}deg` })),
		mort,
		720
	);
	for (const { galet: g } of [...posees, derniere])
		jouer(g, { filter: ['grayscale(0)', 'grayscale(1) brightness(.86)'] }, mort, 220);

	// Tout coule, et la caméra suit.
	const chute = m(10);
	jouer(
		radeau,
		{ translate: ['0 0', '20px 560px'], rotate: ['0deg', '13deg'] },
		chute - 150,
		750,
		'cubic-bezier(.5,0,.8,.6)'
	);
	jouer(radeau, { visibility: ['hidden', 'hidden'] }, chute + 600, 1);
	plouf(RADEAU - 130, chute, 30, 1.5);
	plouf(RADEAU + 170, chute + 40, 24, 1.3);
	const descente = {
		debut: chute,
		fin: m(10, 3),
		fond: DESSOUS,
		courbe: [0.55, 0, 0.25, 1],
		pied: 960
	};
	plouf(350, chute + 270, 14, 1, derriere);
	camera(0, DESSOUS, chute, m(10, 3), descente.courbe);
	// À gauche elles se dépêchent : le texte arrive.
	bulles(430, LIGNE + 700, chute + 120, 16, { large: 330, haut: 800, duree: 760, ou: fond });
	bulles(1350, LIGNE + 700, chute + 120, 28, { large: 520, haut: 800, duree: 1900, ou: fond });

	// Les mêmes, vus sous l'eau : ils suivent le même chemin, puis ralentissent.
	const sousLEau = [chute - 150, m(12)];
	const coule = m(11) - chute + 60; // le disque a disparu quand la fenêtre arrive
	const noye = poser('porte', { left: `${RADEAU}px`, top: `${pont}px` }, '', fond);
	poser('disque', {}, DISQUE, noye).querySelector('.voyant').style.fill = '#ff5a4a';
	noye.querySelector('.felure').style.strokeDashoffset = 0;
	montrer(noye, ...sousLEau);
	jouer(
		noye,
		[
			{ translate: '0 0', rotate: '5deg', easing: 'cubic-bezier(.5,0,.8,.6)' },
			{
				translate: '20px 560px',
				rotate: '18deg',
				offset: 750 / coule,
				easing: 'cubic-bezier(.3,.45,.7,.9)'
			},
			{ translate: '-60px 1760px', rotate: '38deg' }
		],
		chute - 150,
		coule
	);
	paraitre(noye, chute - 40);
	const noyees = CARGAISON.map(([icone, x, y], i) => {
		const [dx, dy] = [880 + i * 184, 116];
		const a = galet(icone, { x: RADEAU, y: pont, taille: 0.78, parent: fond });
		const [fx, fy] = [dx - RADEAU, dy + DESSOUS - pont];
		const [x0, y0] = tourner(x, y, 5); // posée sur le disque penché…
		const [x1, y1] = tourner(x, y, 18); // …puis elle s'en détache
		const duree = 1700 + i * 45;
		a.galet.style.filter = 'grayscale(1) brightness(.84)';
		montrer(a.porte, ...sousLEau);
		jouer(
			a.porte,
			[
				{
					translate: `${x0}px ${y0}px`,
					rotate: '5deg',
					easing: 'cubic-bezier(.5,0,.8,.6)'
				},
				{
					translate: `${x1 + 20}px ${y1 + 560}px`,
					rotate: '18deg',
					offset: 750 / duree,
					easing: 'cubic-bezier(.2,.5,.4,1)'
				},
				{ translate: `${fx}px ${fy}px`, rotate: `${hasard(-12, 12)}deg`, scale: 0.9 }
			],
			chute - 150,
			duree
		);
		paraitre(a.porte, chute - 40);
		return [a, fx, fy, dx, dy];
	});
	const nageur = loutre({ x: 350, large: 400, y: DESSOUS + 960, parent: fond });
	suivre(nestor, nageur, chute - 60, descente);
	jouer(nageur, { visibility: ['hidden', 'hidden'] }, m(11, 3.4), 1);
	bulles(400, DESSOUS + 700, m(10, 3), 12, { large: 110, haut: 270, duree: 1800, ou: fond });
	dire(T.copie, {
		x: 120,
		y: DESSOUS + 92,
		taille: 128,
		debut: m(10, 3),
		fin: m(11, 2.6),
		max: 660,
		couleur: '#f2fbf9',
		large: 104,
		cadence: TEMPS / 2
	});

	// « Tout ramener »
	const clic = m(11, 2);
	const f = fenetre('ramener', { haut: DESSOUS + 210, debut: m(11), parent: fond });
	const vue = f.querySelector('.image');
	vue.style.transformOrigin = '92% 20%';
	jouer(vue, { scale: [1, 1.34] }, m(11, 0.6), 560, GLISSE);
	cliquer(f, [0.88, 0.262], clic);
	noyees.forEach(([a, fx, fy, dx, dy], i) => {
		// Elles reprennent leurs couleurs l'une après l'autre, puis filent vers le haut.
		const eveil = clic + 20 + i * 48;
		const quand = eveil + 70;
		jouer(
			a.galet,
			{ filter: ['grayscale(1) brightness(.84)', 'grayscale(0) brightness(1)'] },
			eveil,
			110
		);
		jouer(
			a.galet,
			[{ scale: '.78' }, { scale: '.96', offset: 0.4 }, { scale: '.8' }],
			eveil,
			260,
			'ease-in-out'
		);
		jouer(
			a.porte,
			{
				translate: [
					`${fx}px ${fy}px`,
					`${fx}px ${fy + 34}px`,
					`${fx + (960 - dx) * 0.1}px ${fy - dy - 1300}px`
				],
				rotate: ['0deg', '0deg']
			},
			quand,
			760,
			'cubic-bezier(.5,0,.75,.5)'
		);
		bulles(dx, DESSOUS + dy, quand + 200, 7, { large: 50, haut: 700, duree: 700, ou: fond });
	});
	jouer(f, { translate: ['0 0', '0 1000px'], rotate: ['0deg', '-4deg'] }, clic + 330, 620, SORTIE);
	jouer(f, { visibility: ['hidden', 'hidden'] }, m(12), 1);
	jouer(
		nageur,
		{ translate: ['0 0', '0 60px', '0 -1500px'] },
		clic + 220,
		800,
		'cubic-bezier(.5,0,.8,.5)'
	);

	// La surface : tout rejaillit sur le temps fort.
	const retour = m(12);
	camera(DESSOUS, 0, m(11, 2.7), retour, [0.6, 0, 0.55, 1]);
	sortir(nestor, retour, 760);
	plouf(350, retour - 20, 26, 1.3, derriere);
	CARGAISON.forEach(([icone, , , hauteur], i) => {
		const x = 770 + i * 204;
		const a = galet(icone, { x: 0, y: LIGNE - 34, taille: 0.92 });
		const depart = retour - 70 + (i * TEMPS) / 8;
		const arrivee = m(12, 2) + (i * TEMPS) / 2;
		a.porte.style.translate = '0 900px';
		voler(a.porte, [960 + (x - 960) * 0.55, 420], [x, 0], hauteur + 60, depart, arrivee - depart);
		jouer(a.galet, { rotate: [`${hasard(-280, 280)}deg`, '0deg'] }, depart, arrivee - depart);
		flotter(a.porte, [x, 0], arrivee, 74);
		plouf(960 + (x - 960) * 0.6, retour - 20, 12, 1.35);
		plouf(x, arrivee, 10, 0.8);
		jouer(a.porte, { translate: [`${x}px 0`, `${x}px 560px`] }, m(13, 3) + i * 28, 420, SORTIE);
	});
	dire(T.revient, {
		x: 120,
		y: 92,
		taille: 150,
		debut: m(12),
		fin: m(13, 3),
		max: 980,
		large: 116,
		cadence: TEMPS / 2
	});
}

// ——— 6. De partout : le téléphone au loin, le PC à la maison ———
{
	const debut = m(14);
	const allume = m(15);
	const fin = m(15, 2.65); // tout a coulé quand le téléphone suivant arrive
	const ile = poser(
		'decor',
		{ left: '1010px', top: `${LIGNE - 470}px` },
		`<svg viewBox="0 0 900 640" width="900" height="640"><path d="M0 560C120 470 250 436 430 430C650 424 800 470 900 560V640H0Z" fill="#f6e3b4"/><path d="M0 560C120 470 250 436 430 430C560 426 660 440 740 468C600 470 300 480 90 600L0 600Z" fill="#fdf0cd"/>
		<g class="palmier"><path d="M716 470C742 360 744 270 700 176" fill="none" stroke="#9a6b43" stroke-width="27" stroke-linecap="round"/><path d="M728 400L748 404M736 340L756 342M735 280L755 277M724 226L743 218" stroke="#7f5433" stroke-width="7" stroke-linecap="round"/>
		<g fill="#0c9f8f"><path d="M700 176C640 110 560 110 506 168C566 150 640 158 700 176Z"/><path d="M700 176C770 110 840 118 890 184C830 160 770 162 700 176Z"/><path d="M700 176C620 180 566 226 552 300C596 244 644 206 700 176Z"/><path d="M700 176C780 186 826 232 836 306C798 250 756 208 700 176Z"/></g><g fill="#00beac"><path d="M700 176C676 92 612 48 540 52C606 78 662 124 700 176Z"/><path d="M700 176C716 88 776 40 848 42C786 72 734 122 700 176Z"/></g><circle cx="690" cy="188" r="17" fill="#7f5433"/><circle cx="716" cy="192" r="15" fill="#8f603c"/></g></svg>`,
		scene
	);
	const soleil = poser('soleil', { left: '1650px', top: '70px' }, '', derriere);
	jouer(soleil, { translate: ['0 700px', '0 0'] }, debut - 230, 1400, SOUPLE);
	ile.style.translate = '0 900px';
	jouer(ile, { translate: ['0 900px', '0 0'] }, debut - 260, 1100, SOUPLE);
	jouer(ile.querySelector('.palmier'), { rotate: ['14deg', '0deg'] }, debut - 200, 1700, BOUCHON);
	const t = telephone(['pc-eteint', 'pc-allume'], {
		x: 1395,
		haut: 108,
		w: 448,
		debut,
		fin,
		penche: 3
	});
	dire([T.partout], {
		x: 120,
		y: 120,
		taille: 168,
		debut,
		fin: allume - 330,
		max: 900,
		large: 112
	});

	const pc = poser(
		'decor',
		{ left: '640px', top: `${LIGNE - 236}px` },
		`<div class="tangue"><svg viewBox="0 0 360 330" width="360" height="330"><path d="M150 230H210L222 300H138Z" fill="#123"/><rect width="360" height="236" rx="26" fill="#0c1716"/><rect x="15" y="15" width="330" height="206" rx="14" fill="#1b302d"/>
		<g class="allume"><rect x="15" y="15" width="330" height="206" rx="14" fill="#cdf1ec"/><path d="M15 150C70 122 120 122 180 150C240 178 290 178 345 150V207Q345 221 331 221H29Q15 221 15 207Z" fill="#00beac"/><circle cx="262" cy="70" r="24" fill="#fff"/></g></svg></div>`,
		scene
	);
	pc.style.translate = '0 900px';
	for (const e of [pc, ile, soleil]) montrer(e, debut - 270, fin + 640);
	jouer(pc, { translate: ['0 900px', '0 0'] }, m(14, 1) - 230, 1100, SOUPLE);
	jouer(pc, { rotate: ['-7deg', '0deg'] }, m(14, 1) - 230, 1300, BOUCHON);
	plouf(820, m(14, 1) - 80, 16, 0.9);

	// On touche « Allumer » ; le signal traverse la mer, et le PC s'allume sur le temps fort.
	const touche = m(14, 3);
	const vues = [...t.querySelectorAll('.image')];
	toucher(t, [0.5, 0.4135], touche);
	for (let k = 0; k < 5; k++) {
		const p = poser('point', { scale: `${1 - k * 0.14}` }, '', devant);
		jouer(p, { opacity: [1 - k * 0.18, 1 - k * 0.18] }, touche + 30 + k * 26, 1);
		jouer(
			p,
			Array.from({ length: 17 }, (_, i) => {
				const u = i / 16;
				return { translate: `${1395 - 575 * u}px ${455 + 185 * u - 190 * 4 * u * (1 - u)}px` };
			}),
			touche + 30 + k * 26,
			allume - touche - 30,
			'cubic-bezier(.4,.1,.7,.9)'
		);
		jouer(p, { opacity: [0, 0] }, allume + k * 26, 1);
	}
	vues[1].style.clipPath = 'circle(0% at 50% 38%)';
	jouer(
		vues[1],
		{ clipPath: ['circle(0% at 50% 38%)', 'circle(75% at 50% 38%)'] },
		allume,
		380,
		'cubic-bezier(.1,.7,.3,1)'
	);
	const ecran = pc.querySelector('.allume');
	ecran.style.clipPath = 'circle(0% at 50% 50%)';
	jouer(
		ecran,
		{ clipPath: ['circle(0% at 50% 50%)', 'circle(75% at 50% 50%)'] },
		allume - 30,
		300,
		'cubic-bezier(.1,.7,.3,1)'
	);
	jouer(
		pc,
		[{ scale: 1 }, { scale: 1.1, offset: 0.25 }, { scale: 1 }],
		allume - 40,
		520,
		'ease-out'
	);
	const halo = poser('onde', { left: '820px', top: `${LIGNE - 118}px` }, '', scene);
	jouer(halo, { scale: [1.2, 4.4], opacity: [0.9, 0] }, allume, 700, 'cubic-bezier(.1,.7,.3,1)');
	dire(T.allume, {
		x: 120,
		y: 92,
		taille: 128,
		debut: allume,
		fin: m(15, 3),
		max: 820,
		cadence: TEMPS / 4
	});
	for (const e of [pc, ile]) {
		jouer(e, { translate: ['0 0', '0 950px'] }, fin + 40, 480, SORTIE);
	}
	jouer(soleil, { translate: ['0 0', '0 800px'] }, fin - 40, 420, SORTIE);
	plouf(820, fin + 300, 12, 0.8);
}

// ——— 7. Un compte chacun ———
{
	const fin = m(17, 3);
	telephone(['lina'], { x: 1086, haut: 150, w: 432, debut: m(16), fin, penche: -4 });
	telephone(['sam'], { x: 1604, haut: 190, w: 432, debut: m(17), fin: fin + 50, penche: 5 });
	dire(T.compte, {
		x: 120,
		y: 92,
		taille: 138,
		debut: m(16),
		fin: m(17) - 350
	});
	dire(T.siennes, { x: 120, y: 92, taille: 138, debut: m(17), fin });
}

// ——— 8. Tout au fond, Docker ———
{
	const plongeon = m(18);
	const descente = {
		debut: plongeon,
		fin: m(18, 3),
		fond: FOND,
		courbe: [0.6, 0, 0.2, 1],
		pied: 942
	};
	plouf(350, plongeon, 30, 1.5);
	camera(0, FOND, plongeon, m(18, 3), descente.courbe);
	bulles(960, LIGNE + 700, plongeon, 44, { large: 900, haut: 900, duree: 1900, ou: fond });
	// À gauche elles s'arrêtent sous les textes.
	bulles(430, FOND + 960, m(18, 3), 12, { large: 340, haut: 400, duree: 4600, ou: fond });
	bulles(1330, FOND + 1000, m(18, 3), 14, { large: 520, haut: 900, duree: 4600, ou: fond });
	const cadre = { x: 800, haut: FOND + 168, w: 1040, h: 624, classe: 'nuit', parent: fond };
	const compose = fenetre('compose', { ...cadre, debut: m(18) });
	montrer(compose, plongeon, m(20, 1));
	compose.firstElementChild.style.animation = 'none';
	{
		// On s'approche du code, qui s'écrit ligne après ligne.
		const code = compose.querySelector('.image');
		code.style.transformOrigin = '15% 58%';
		jouer(
			code,
			{ scale: [1.12, 1.5] },
			m(18, 2),
			m(19, 3.6) - m(18, 2),
			'cubic-bezier(.3,.3,.3,1)'
		);
		for (let i = 0; i < 9; i++) {
			const cache = poser(
				'cache',
				{
					left: '16%',
					top: `${44.9 + i * 3.03}%`,
					width: '34%',
					height: i < 8 ? '3.03%' : '2.55%'
				},
				'',
				code
			);
			jouer(cache, { scale: ['1 1', '0 1'] }, m(18, 2.75) + (i * TEMPS) / 4, TEMPS / 2, 'ease-out');
		}
	}
	const plongeur = loutre({ x: 350, large: 400, y: FOND + 942, parent: fond });
	suivre(nestor, plongeur, plongeon - 350, descente);
	jouer(plongeur, { visibility: ['hidden', 'hidden'] }, m(22), 1);
	jouer(plongeur, { scale: ['1.1 .88', '1 1'] }, m(18, 3) - 20, 700, BOUCHON);
	poser(
		'sable',
		{ top: `${FOND + 860}px` },
		'<svg width="1920" height="420"><path d="M0 80C260 10 520 10 860 60C1240 116 1560 30 1920 64V420H0Z"/></svg>',
		fond
	);
	const texte = { x: 120, max: 640, couleur: '#f2fbf9' };
	const petit = { ...texte, x: 124, y: FOND + 400, taille: 42, couleur: '#bfe6e1', doux: true };
	dire(T.fond, {
		...texte,
		y: FOND + 130,
		taille: 112,
		debut: m(18, 2),
		fin: m(19, 3),
		large: 84,
		cadence: TEMPS / 2
	});
	dire([T.aiment], { ...petit, debut: m(19), fin: m(19, 3), cadence: TEMPS / 8 });

	// Une adresse collée devient une appli.
	jouer(
		compose,
		{ translate: ['0 0', '0 820px'], rotate: ['0deg', '-5deg'] },
		m(19, 3) - 40,
		440,
		SORTIE
	);
	const github = fenetre('github', { ...cadre, debut: m(20) });
	jouer(github, { visibility: ['hidden', 'hidden'] }, m(22), 1);
	github.firstElementChild.style.animation = 'none';
	const vue = github.querySelector('.image');
	vue.style.scale = 1.62;
	// Le champ est vide ; l'adresse s'y colle sur le temps, puis on clique.
	const colle = m(20, 2);
	const champ = { left: '272.500px', top: '347.500px', width: '252px', height: '31px' };
	const vide = poser('champ', champ, '<i></i>', vue);
	jouer(vide, { opacity: [0, 0] }, colle, 1);
	jouer(
		vide.firstElementChild,
		[{ opacity: 1 }, { opacity: 1, offset: 0.5 }, { opacity: 0, offset: 0.5 }, { opacity: 0 }],
		m(20) - TEMPS,
		TEMPS
	);
	jouer(vide.firstElementChild, { opacity: [1, 1] }, m(20), 1);
	const eclair = poser('eclair', { ...champ, left: '279px', width: '242px' }, '', vue);
	jouer(eclair, { opacity: [0.75, 0] }, colle, 420, 'ease-in');
	const clic = m(20, 3);
	cliquer(github, [0.687, 0.663], clic);
	dire(T.github, {
		...texte,
		y: FOND + 130,
		taille: 112,
		debut: m(20),
		large: 92,
		cadence: TEMPS / 4
	});
	dire([T.devient], { ...petit, debut: clic, cadence: TEMPS / 8 });
	const site = galet('', {
		x: 0,
		y: 0,
		taille: 0.86,
		parent: fond,
		dessin:
			'<svg viewBox="0 0 24 24"><rect x="2" y="4" width="20" height="16" rx="3.500" fill="#00beac"/><path d="M2 9H22" stroke="#fff" stroke-width="1.600"/><path d="M8.500 12.500L6.500 14.500L8.500 16.500M15.500 12.500L17.500 14.500L15.500 16.500M13 12L11 17" stroke="#fff" stroke-width="1.600" fill="none" stroke-linecap="round" stroke-linejoin="round"/></svg>'
	});
	site.porte.style.opacity = 0;
	jouer(site.porte, { opacity: [1, 1] }, clic + 30, 1);
	voler(site.porte, [1610, FOND + 620], [662, FOND + 796], 330, clic + 30, TEMPS - 30, [0.3, 1]);
	jouer(site.galet, { rotate: ['0deg', '-360deg'] }, clic + 30, TEMPS - 30);
	jouer(
		site.galet,
		[{ scale: '.86' }, { scale: '.98 .74', offset: 0.3 }, { scale: '.86' }],
		m(21),
		360
	);
}

// ——— 9. Retour à la surface ———
{
	const surface = m(22);
	camera(FOND, 0, m(21, 2.4), surface, [0.7, 0, 0.5, 1]);
	bulles(960, LIGNE + 1300, m(21, 2.4), 40, { large: 900, haut: 1300, duree: 900, ou: fond });
	const l = loutre({ x: 430, large: 620 });
	sortir(l, surface, 760);
	plouf(430, surface - 20, 46, 1.8, derriere);
	plouf(1300, surface + 10, 18, 1);
	dire(['Nestor'], { x: 800, y: 66, taille: 268, debut: surface, max: 1040, large: 122 });
	dire(T.promesse, {
		x: 812,
		y: 362,
		taille: 70,
		debut: m(22, 2),
		max: 1010,
		large: 104,
		cadence: TEMPS / 8
	});
	const a = poser('adresse', { left: '812px', top: '556px' }, 'nestor.fanixstudio.com', textes);
	jouer(a, { opacity: [0, 1] }, m(23) - 90, 90);
	jouer(a, { translate: ['0 60px', '0 0'] }, m(23) - 90, 800, BOUCHON);
	// Le dernier coup : un petit saut, et l'adresse répond.
	const final = m(24);
	jouer(
		l,
		[
			{ translate: '0 0', scale: '1 1', easing: 'ease-out' },
			{ translate: '0 6px', scale: '1.03 .96', offset: 0.14, easing: 'cubic-bezier(.2,.7,.4,1)' },
			{ translate: '0 -62px', scale: '.98 1.03', offset: 0.42, easing: 'cubic-bezier(.6,0,.9,.5)' },
			{ translate: '0 0', scale: '1 1', offset: 0.68, easing: 'ease-out' },
			{ translate: '0 5px', scale: '1.045 .945', offset: 0.78, easing: 'ease-in-out' },
			{ translate: '0 0', scale: '1 1' }
		],
		final - 476,
		700
	);
	plouf(430, final, 22, 1.1, derriere);
	jouer(
		a,
		[{ scale: '1' }, { scale: '1.07', offset: 0.3 }, { scale: '1' }],
		final - 40,
		420,
		'ease-out'
	);
	dire([T.libre], {
		x: 1500,
		y: 580,
		taille: 42,
		debut: m(23, 2),
		max: 380,
		cadence: TEMPS / 8,
		doux: true
	});
}

// ——— La tête de lecture ———
await document.fonts.ready;
await Promise.all([...document.images].map((i) => i.decode().catch(() => {})));
const animations = document.getAnimations();
for (const a of animations) a.pause();
window.aller = (ms) => {
	for (const a of animations) a.currentTime = ms;
	for (const bouger of nestors) bouger(ms);
};
window.duree = DUREE;
window.aller(0);
if (!navigator.webdriver) {
	const depart = performance.now() - Number(new URLSearchParams(location.search).get('t') ?? 0);
	const suivre = () => {
		window.aller((performance.now() - depart) % DUREE);
		requestAnimationFrame(suivre);
	};
	suivre();
}

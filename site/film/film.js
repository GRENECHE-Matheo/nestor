// Le film de Nestor : tout le mouvement est calé sur la musique (121 battements par minute).
// Dans un navigateur il se joue ; rendre.mjs l'avance image par image avec window.aller(ms).
import { ACTEURS, TEXTES } from './scenario.js';

const LANGUE = new URLSearchParams(location.search).get('l') ?? 'fr';
const T = TEXTES[LANGUE];
const LIGNE = 760; // la surface de l'eau
const FOND = 2200; // où commence le décor du fond
const TEMPS = 60000 / 121;
/** L'instant d'une mesure et d'un temps, en millisecondes. */
const m = (mesure, temps = 0) => (mesure * 4 + temps) * TEMPS;
export const DUREE = m(22, 1);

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
const montrer = (e, debut, fin) => {
	jouer(e, { visibility: ['visible', 'visible'] }, debut, 1);
	if (fin !== undefined) jouer(e, { visibility: ['hidden', 'hidden'] }, fin, 1);
};

const vague = (couleur, creux) =>
	`<svg width="2880" height="60"><defs><pattern id="v${couleur.slice(1)}" width="480" height="60" patternUnits="userSpaceOnUse"><path fill="${couleur}" d="M0 30C80 ${30 - creux} 160 ${30 - creux} 240 30C320 ${30 + creux} 400 ${30 + creux} 480 30V60H0Z"/></pattern></defs><rect width="2880" height="60" fill="url(#v${couleur.slice(1)})"/></svg>`;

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
poser('eau', { top: `${LIGNE + 29}px` });
poser(
	'vague lente',
	{ top: `${LIGNE - 30}px`, animationDuration: '5s' },
	vague('#00beac', 20)
).style.opacity = 0.94;
const devant = poser('', { inset: 0 });
const fond = poser('', { inset: 0 });
const textes = poser('', { inset: 0 });

// ——— Les gestes ———
/** Un plouf : une bosse d'eau, et des gouttes qui retombent. */
function plouf(x, quand, n = 16, force = 1, ou = gouttes) {
	const bosse = poser(
		'bosse',
		{ left: `${x}px`, top: `${LIGNE - 78}px` },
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
		max = 655,
		couleur = 'inherit',
		large = 108,
		cadence = 75,
		centre = false,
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
			color: couleur,
			textAlign: centre ? 'center' : 'left'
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
	if (centre) bloc.style.translate = '-50% 0';
	for (const mot of mots) mot.style.fontStretch = '';
	mots.forEach((mot, i) => {
		const t = debut + i * cadence;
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

function fenetre(
	image,
	{ x = 830, haut = 200, debut, fin, classe = '', w = 1050, h = 700, parent = scene }
) {
	const f = poser(
		`fenetre ${classe}`,
		{ left: `${x}px`, top: `${haut}px`, width: `${w}px`, height: `${h}px` },
		`<div class="tangue"><div class="verre"><div class="image"><img src="../images/vues/${image}-${LANGUE}.avif"></div></div></div>`,
		parent
	);
	jouer(f, { translate: ['0 900px', '0 0'] }, debut, 1100, SOUPLE);
	jouer(f, { rotate: ['5deg', '0deg'] }, debut, 1300, BOUCHON);
	if (debut > 0)
		for (const part of [0.2, 0.5, 0.82]) plouf(x + w * part, debut + 150 + part * 60, 9, 0.75);
	if (fin !== undefined) {
		jouer(f, { translate: ['0 0', '0 950px'], rotate: ['0deg', '-4deg'] }, fin, 480, SORTIE);
		plouf(x + w * 0.35, fin + 330, 8, 0.6);
		plouf(x + w * 0.7, fin + 360, 8, 0.6);
	}
	return f;
}

function galet(icone, { x, y = LIGNE - 34, parent = scene, taille = 1 }) {
	const porte = poser('porte', { left: `${x}px`, top: `${y}px`, position: 'absolute' }, '', parent);
	const fin = icone === 'minecraft' ? 'webp' : 'svg';
	const g = poser(
		'tangue',
		{ width: 0, height: 0, animationDelay: `${-hasard(0, 3)}s` },
		`<div class="galet" style="scale:${taille}"><img src="../images/applis/${icone}.${fin}"></div>`,
		porte
	);
	return { porte, galet: g.firstElementChild };
}

/** La loutre passe d'une pose à l'autre ; chaque pose repart de son début. */
function loutre({ x, large, poses, parent = scene, y = LIGNE + 46 }) {
	const haut = (large * 122) / 128;
	const l = poser(
		'loutre',
		{ left: `${x - large / 2}px`, top: `${y - haut}px`, width: `${large}px`, height: `${haut}px` },
		'<div class="tangue"></div>',
		parent
	);
	for (const [pose, debut, fin] of poses) {
		l.firstElementChild.insertAdjacentHTML('beforeend', ACTEURS[pose]);
		const svg = l.firstElementChild.lastElementChild;
		// Le corps continue sous l'eau : on le voit quand elle saute.
		svg
			.querySelector('.n-torso')
			.insertAdjacentHTML(
				'afterbegin',
				'<path class="f-p" d="M5 99L95 99C98 104 99 112 99 122Q99 160 50 160Q1 160 1 122C1 112 2 104 5 99Z"/>'
			);
		montrer(svg, debut, fin);
		for (const a of svg.getAnimations({ subtree: true }))
			if (a instanceof CSSAnimation)
				a.effect.updateTiming({ delay: a.effect.getTiming().delay + debut });
	}
	return l;
}
const sortir = (e, quand, de = 620) => {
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

// ——— 1. Voici Nestor ———
{
	const quand = m(0, 2);
	const l = loutre({ x: 1330, large: 640, poses: [['idle', 0]] });
	sortir(l, quand, 760);
	plouf(1330, quand + 130, 34, 1.5, derriere);
	dire(T.voici, {
		x: 150,
		y: 210,
		taille: 190,
		debut: m(0, 3),
		fin: m(1, 3),
		max: 800,
		large: 116
	});
	plonger(l, m(1, 3), 760);
	plouf(1330, m(1, 3) + 330, 16, 1, derriere);
}
// ——— La loutre reste ensuite à gauche, et réagit ———
const nestor = loutre({
	x: 350,
	large: 400,
	poses: [
		['wave', m(2) - 200, m(3, 2)],
		['idle', m(3, 2), m(4)],
		['happy', m(4), m(7)],
		['search', m(7), m(8, 2)],
		['happy', m(8, 2), m(9, 3)],
		['oops', m(9, 3), m(12)],
		['idle', m(12), m(13)],
		['happy', m(13), m(14)],
		['idle', m(14), m(15, 2)],
		['happy', m(15, 2), m(17)]
	]
});
sortir(nestor, m(2) - 80);
plouf(350, m(2) + 40, 18, 1, derriere);

// ——— 2. Il gère votre serveur, à la maison ———
fenetre('hero-simple', { debut: m(2) - 60, fin: m(3, 3), h: 656, haut: 224 });
dire(T.gere, { x: 120, y: 92, taille: 104, debut: m(2, 0.5), fin: m(3, 3) });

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
		jouer(
			porte,
			[
				{ translate: '0 0' },
				{ translate: '0 88px', offset: 0.2, easing: 'ease-in-out' },
				{ translate: '0 -30px', offset: 0.5, easing: 'ease-in-out' },
				{ translate: '0 10px', offset: 0.76, easing: 'ease-in-out' },
				{ translate: '0 0' }
			],
			arrivee,
			1150,
			'ease-out'
		);
		jouer(g, { rotate: [`${hasard(-60, 60)}deg`, '0deg'] }, arrivee - 330, 1100, SOUPLE);
		plouf(x, arrivee, 12, 0.85);
		jouer(porte, { translate: ['0 0', '0 520px'] }, m(6, 3) + i * 30, 420, SORTIE);
	});
	T.vos.forEach((mot, i) =>
		dire([mot], {
			x: 120,
			y: 150,
			taille: 176,
			debut: m(4, i * 2) - 40,
			fin: m(4, i * 2 + 2) - 150,
			max: 1500,
			large: 116
		})
	);
	dire(T.reste, {
		x: 120,
		y: 92,
		taille: 164,
		debut: m(6) - 40,
		fin: m(6, 3),
		max: 1300,
		large: 116
	});
}

// ——— 4. Une appli ? Un clic. ———
const clic = m(8, 2);
const appli = galet('immich', { x: 1500, taille: 1.05, parent: devant });
{
	const f = fenetre('lundi', { debut: m(7) - 60, fin: m(9, 2) });
	dire([T.appli], { x: 120, y: 150, taille: 124, debut: m(7, 0.5), fin: clic - 170 });
	dire([T.clic], { x: 120, y: 150, taille: 150, debut: clic, fin: m(9, 2), large: 116 });
	const vue = f.querySelector('.image');
	vue.style.transformOrigin = '88% 46%';
	jouer(vue, { scale: [1, 1.42] }, m(7, 2.5), 900, GLISSE);
	cliquer(f, [0.915, 0.515], clic);
	// L'appli saute de la fenêtre jusque devant la loutre.
	const depart = [250, -330];
	const arrivee = [-890, 0];
	appli.porte.style.opacity = 0;
	jouer(appli.porte, { opacity: [1, 1] }, clic + 60, 1);
	jouer(
		appli.porte,
		Array.from({ length: 21 }, (_, k) => {
			const t = k / 20;
			return {
				translate: `${depart[0] + (arrivee[0] - depart[0]) * t}px ${depart[1] + (arrivee[1] - depart[1]) * t - 430 * 4 * t * (1 - t)}px`,
				scale: `${Math.min(1, 0.2 + t * 2.4)}`
			};
		}),
		clic + 60,
		m(9) - clic - 60
	);
	jouer(appli.galet, { rotate: ['0deg', '-360deg'] }, clic + 60, m(9) - clic - 60);
	plouf(1500 + arrivee[0], m(9), 16, 0.9);
	jouer(
		appli.porte,
		[
			{ translate: '-890px 0' },
			{ translate: '-890px 80px', offset: 0.22, easing: 'ease-in-out' },
			{ translate: '-890px -22px', offset: 0.6, easing: 'ease-in-out' },
			{ translate: '-890px 0' }
		],
		m(9),
		850,
		'ease-out'
	);
}

// ——— 5. Elle casse ? Revenez à hier. ———
{
	// Elle s'approche, vacille, perd ses couleurs et coule.
	jouer(
		appli.porte,
		{ translate: ['-890px 0', '-130px -70px'], scale: [1, 2.5] },
		m(9, 2) + 60,
		900,
		GLISSE
	);
	dire([T.casse], { x: 120, y: 150, taille: 132, debut: m(10), fin: m(11, 3) });
	jouer(
		appli.galet,
		{ filter: ['grayscale(0) brightness(1)', 'grayscale(1) brightness(.82)'] },
		m(10),
		260
	);
	jouer(
		appli.galet,
		[0, 9, -10, 8, -7, 5, -3, 24].map((r) => ({ rotate: `${r}deg` })),
		m(10),
		900,
		'linear'
	);
	for (const plan of [scene, devant, textes])
		jouer(
			plan,
			[0, 14, -12, 9, -6, 3, 0].map((d) => ({ transform: `translate(${d}px,${d / 2}px)` })),
			m(10),
			380
		);
	jouer(appli.galet, { rotate: ['24deg', '58deg'] }, m(10, 3), m(11, 3) - m(10, 3), 'ease-in');
	jouer(
		appli.porte,
		{ translate: ['-130px -70px', '-130px 620px'] },
		m(10, 3),
		m(11, 3) - m(10, 3),
		'cubic-bezier(.4,0,.8,.7)'
	);
	bulles(1370, LIGNE + 190, m(10, 3), 22, { large: 190, haut: 330, duree: 1500 });

	const f = fenetre('vendredi', { debut: m(12) - 60, fin: m(13, 3) });
	dire(T.hier, { x: 120, y: 92, taille: 132, debut: m(12), fin: m(13, 3), large: 112 });
	const vue = f.querySelector('.image');
	vue.style.transformOrigin = '88% 36%';
	jouer(vue, { scale: [1, 1.3] }, m(12, 1.5), 620, GLISSE);
	cliquer(f, [0.85, 0.457], m(12, 3));
	// Elle ressort de l'eau, comme avant.
	const retour = m(13);
	jouer(appli.galet, { filter: ['none', 'none'], rotate: ['0deg', '0deg'] }, m(12), 1);
	jouer(appli.porte, { scale: [1.15, 1.15] }, m(12), 1);
	jouer(
		appli.porte,
		[
			{ translate: '-780px 520px' },
			{ translate: '-780px -330px', offset: 0.42, easing: 'cubic-bezier(.5,0,.9,.6)' },
			{ translate: '-780px 0' }
		],
		retour - 160,
		760,
		'cubic-bezier(.1,.6,.4,1)'
	);
	jouer(appli.galet, { rotate: ['-200deg', '0deg'] }, retour - 160, 900, SOUPLE);
	plouf(720, retour - 60, 18, 1.1);
	plouf(720, retour + 590, 12, 0.8);
	jouer(
		appli.porte,
		[
			{ translate: '-780px 0' },
			{ translate: '-780px 70px', offset: 0.3 },
			{ translate: '-780px 0' }
		],
		retour + 600,
		420,
		'ease-in-out'
	);
	jouer(appli.porte, { translate: ['-780px 0', '-780px 520px'] }, m(13, 3) + 60, 420, SORTIE);
	jouer(appli.porte, { opacity: [0, 0] }, m(14), 1);
}

// ——— 6. Le PC est éteint ? Allumez-le de partout. ———
{
	const f = fenetre('samedi', { debut: m(14) - 60, fin: m(16, 1) });
	dire(T.eteint, { x: 120, y: 92, taille: 128, debut: m(14, 0.5), fin: m(15, 1.6) });
	dire(T.allumez, { x: 120, y: 92, taille: 128, debut: m(15, 2), fin: m(16, 1), large: 112 });
	const vue = f.querySelector('.image');
	vue.style.transformOrigin = '42% 70%';
	jouer(vue, { scale: [1, 1.55] }, m(14, 1.5), 900, GLISSE);
	const [serveur, box, pc] = [
		[53.8, 46.9],
		[53.8, 64.2],
		[34.1, 64.2]
	];
	const p = poser('point', {}, '', vue);
	jouer(p, { opacity: [0, 1] }, m(14, 3.4), 80);
	jouer(
		p,
		[
			{ left: `${serveur[0]}%`, top: `${serveur[1]}%`, easing: 'ease-in-out' },
			{ left: `${box[0]}%`, top: `${box[1]}%`, offset: 0.45, easing: 'ease-in-out' },
			{ left: `${pc[0]}%`, top: `${pc[1]}%` }
		],
		m(14, 3.4),
		m(15, 2) - m(14, 3.4)
	);
	jouer(p, { opacity: [1, 0] }, m(15, 2), 90);
	const o = poser('onde', { position: 'absolute', left: `${pc[0]}%`, top: `${pc[1]}%` }, '', vue);
	jouer(o, { scale: [0.3, 1.5], opacity: [1, 0] }, m(15, 2), 700, 'cubic-bezier(.1,.7,.3,1)');
	const o2 = poser('onde', { position: 'absolute', left: `${pc[0]}%`, top: `${pc[1]}%` }, '', vue);
	jouer(o2, { scale: [0.3, 1.5], opacity: [0.8, 0] }, m(15, 3), 700, 'cubic-bezier(.1,.7,.3,1)');
	const apres = poser('apres', {}, `<img src="allume-${LANGUE}.avif">`, vue);
	jouer(
		apres,
		{ clipPath: [`circle(0% at ${pc[0]}% ${pc[1]}%)`, `circle(16% at ${pc[0]}% ${pc[1]}%)`] },
		m(15, 2),
		420,
		'cubic-bezier(.1,.7,.3,1)'
	);
	vue.append(p, o, o2);
}

// ——— 7. Tout au fond, Docker ———
const descente = m(16, 2);
{
	plonger(nestor, m(16, 1), 760);
	plouf(350, m(16, 1) + 330, 20, 1.1, derriere);
	jouer(
		monde,
		{ translate: ['0 0', `0 ${-FOND}px`] },
		descente,
		m(17, 1) - descente,
		'cubic-bezier(.65,0,.2,1)'
	);
	bulles(960, LIGNE + 700, descente, 40, { large: 900, haut: 900, duree: 1900, ou: fond });
	bulles(960, FOND + 1000, m(17), 16, { large: 860, haut: 900, duree: 3200, ou: fond });
	const f = fenetre('docker', {
		x: 800,
		haut: FOND + 168,
		w: 1040,
		h: 624,
		debut: -2000,
		classe: 'nuit',
		parent: fond
	});
	f.firstElementChild.style.animation = 'none';
	const plongeuse = loutre({
		x: 350,
		large: 380,
		y: FOND + 942,
		poses: [['idle', 0]],
		parent: fond
	});
	plongeuse.style.translate = '0 0';
	jouer(plongeuse, { translate: ['0 -900px', '0 0'] }, m(16, 3), 900, 'cubic-bezier(.3,.4,.3,1)');
	jouer(plongeuse, { scale: ['1.1 .88', '1 1'] }, m(16, 3) + 880, 700, BOUCHON);
	poser(
		'sable',
		{ top: `${FOND + 860}px` },
		'<svg width="1920" height="420"><path d="M0 80C260 10 520 10 860 60C1240 116 1560 30 1920 64V420H0Z"/></svg>',
		fond
	);
	dire(T.fond, {
		x: 120,
		y: FOND + 130,
		taille: 112,
		debut: m(17),
		max: 640,
		couleur: '#f2fbf9',
		large: 84
	});
	dire([T.aiment], {
		x: 124,
		y: FOND + 400,
		taille: 42,
		debut: m(17, 2),
		couleur: '#bfe6e1',
		max: 640,
		cadence: 60,
		doux: true
	});
}

// ——— 8. Retour à la surface ———
{
	const surface = m(19);
	jouer(
		monde,
		{ translate: [`0 ${-FOND}px`, '0 0'] },
		m(18, 1.6),
		surface - m(18, 1.6),
		'cubic-bezier(.7,0,.5,1)'
	);
	bulles(960, LIGNE + 1300, m(18, 1.8), 36, { large: 900, haut: 1300, duree: 900, ou: fond });
	const l = loutre({ x: 430, large: 620, poses: [['wave', surface - 120]] });
	sortir(l, surface - 90, 760);
	plouf(430, surface + 40, 44, 1.7, derriere);
	dire(['Nestor'], { x: 800, y: 66, taille: 268, debut: surface + 40, max: 1040, large: 122 });
	dire(T.promesse, {
		x: 812,
		y: 362,
		taille: 70,
		debut: m(19, 2),
		max: 1010,
		large: 104,
		cadence: 55
	});
	const a = poser('adresse', { left: '812px', top: '556px' }, 'nestor.fanixstudio.com', textes);
	jouer(a, { opacity: [0, 1] }, m(20), 90);
	jouer(a, { translate: ['0 60px', '0 0'] }, m(20), 800, BOUCHON);
	dire([T.libre], {
		x: 1500,
		y: 580,
		taille: 42,
		debut: m(20, 2),
		max: 380,
		cadence: 60,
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

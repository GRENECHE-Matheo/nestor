// Nestor, la loutre de l'appli. Ses mouvements viennent du composant de l'appli : une seule source pour les deux.
import { readFileSync } from 'node:fs';

const source = readFileSync(
	new URL('../frontend/src/lib/components/nestor/nestor.svelte', import.meta.url),
	'utf8'
);
const trace = (nom) => {
	const trouve = new RegExp(`(?:const )?${nom}(?: =|:) '([^']+)'`).exec(source);
	if (!trouve) throw new Error(`Tracé « ${nom} » absent du composant de la loutre.`);
	return trouve[1];
};
const [TETE, CORPS, NEZ, COLLIER, ECLAT] = ['HEAD', 'TORSO', 'NOSE', 'COLLAR', 'SPARK'].map(trace);
const BOUCHES = { calme: trace('calm'), sourire: trace('smile'), inquiete: trace('wavy') };
const MOUSTACHES = [
	[33, 60],
	[30, 64.5],
	[35, 65.5],
	[67, 60],
	[70, 64.5],
	[65, 65.5]
];

const rond = 'stroke-linecap="round"';
const yeuxOuverts = (y, r) =>
	`<circle class="f-ink" cx="35" cy="${y}" r="${r}"/><circle class="f-ink" cx="65" cy="${y}" r="${r}"/><circle class="f-white" cx="36.6" cy="${y - 1.7}" r="1.3" opacity=".9"/><circle class="f-white" cx="66.6" cy="${y - 1.7}" r="1.3" opacity=".9"/>`;

const YEUX = {
	happy: `<path class="s-ink" d="M30 45.5Q35 38.5 40 45.5M60 45.5Q65 38.5 70 45.5" fill="none" stroke-width="2.8" ${rond}/>`,
	sleep: `<path class="s-ink" d="M30 42.5Q35 47.5 40 42.5M60 42.5Q65 47.5 70 42.5" fill="none" stroke-width="2.6" ${rond}/>`,
	oops: `${yeuxOuverts(44, 4)}<path class="s-ink" d="M29 37L39 33.5M71 37L61 33.5" fill="none" stroke-width="2.4" ${rond}/>`
};
YEUX.wave = YEUX.happy;

const OBJETS = {
	search: `<g class="n-lens"><path class="s-ink" d="M72.5 50.5L87 65" stroke-width="9" ${rond}/><path class="s-p" d="M72.5 50.5L87 65" stroke-width="5.5" ${rond}/><circle class="f-glass s-ink" cx="65" cy="43" r="10.5" stroke-width="5.5"/><circle class="s-p" cx="65" cy="43" r="10.5" fill="none" stroke-width="2.4"/></g>`,
	happy: `<g transform="translate(2 22)"><path class="n-spark d0 f-p" d="${ECLAT}"/></g><g transform="translate(96 12) scale(1.2)"><path class="n-spark d1 f-p" d="${ECLAT}"/></g><g transform="translate(107 38) scale(.8)"><path class="n-spark d2 f-p" d="${ECLAT}"/></g>`,
	oops: `<path class="n-drop f-drop s-ink" d="M90 18C93 23 94 26 90 28C86 26 87 23 90 18Z" stroke-width="1.4"/>`,
	sleep: `<text class="n-z f-p" x="80" y="14" font-size="10" font-weight="700">z</text><text class="n-z d1 f-p" x="88" y="4" font-size="12" font-weight="700">z</text><text class="n-z d2 f-p" x="97" y="-6" font-size="14" font-weight="700">z</text>`,
	take: `<g class="n-tile"><rect class="f-card s-p" x="38" y="71" width="24" height="22" rx="5" stroke-width="2.4"/><g class="f-p"><rect x="43" y="76" width="5.5" height="5" rx="1.2"/><rect x="51.5" y="76" width="5.5" height="5" rx="1.2"/><rect x="43" y="83.5" width="5.5" height="5" rx="1.2"/><rect x="51.5" y="83.5" width="5.5" height="5" rx="1.2"/></g><g class="n-badge"><circle class="f-p s-ink" cx="62" cy="71" r="6" stroke-width="1.6"/><path class="s-ink" d="M59.2 71.2L61.1 73.1L64.7 69.1" fill="none" stroke-width="1.8" ${rond} stroke-linejoin="round"/></g></g><g class="n-paws"><ellipse class="f-p s-ink" cx="37" cy="93" rx="7" ry="5" stroke-width="1.8"/><ellipse class="f-p s-ink" cx="63" cy="93" rx="7" ry="5" stroke-width="1.8"/></g>`
};

/** La loutre dans une pose : idle, search, happy, oops, sleep, wave ou take. */
export function loutre(pose, classe = '') {
	let bouche = BOUCHES.calme;
	if (pose === 'happy' || pose === 'wave') bouche = BOUCHES.sourire;
	if (pose === 'oops') bouche = BOUCHES.inquiete;
	const oreille = (cote, x) =>
		`<g class="n-ear-${cote}"><circle class="f-p" cx="${x}" cy="40" r="6.2"/></g>`;
	const creux = (cote, x) =>
		`<g class="n-ear-${cote}"><circle class="f-ink" cx="${x}" cy="40.3" r="2.6"/></g>`;
	const bras =
		pose === 'wave'
			? `<g class="n-arm"><path class="s-p" d="M83 88Q95 78 99 60" fill="none" stroke-width="9" ${rond}/><g class="n-hand"><circle class="f-p" cx="100" cy="55" r="7.5"/></g></g>`
			: '';
	return `<svg class="nestor p-${pose} ${classe}" viewBox="-14 -18 128 122" aria-hidden="true"><g class="n-all">${bras}<g class="n-torso"><path class="f-p" d="${CORPS}"/><path class="s-ink" d="${COLLIER}" fill="none" stroke-width="2.6" ${rond}/></g><g class="n-ride"><g class="n-head"><g class="n-cheeks"><g class="n-whisk-l"><path class="s-p" d="M12 58L1 55M13 63L1 64.5" fill="none" stroke-width="2.2" ${rond}/></g><g class="n-whisk-r"><path class="s-p" d="M88 58L99 55M87 63L99 64.5" fill="none" stroke-width="2.2" ${rond}/></g></g>${oreille('l', 11)}${oreille('r', 89)}<path class="f-p" d="${TETE}"/>${creux('l', 11.3)}${creux('r', 88.7)}<g class="n-face"><g class="n-gaze"><g class="n-eyes">${YEUX[pose] ?? yeuxOuverts(43, 4.6)}</g></g><g class="n-snout">${MOUSTACHES.map(([x, y]) => `<circle class="f-ink" cx="${x}" cy="${y}" r="1.6"/>`).join('')}<path class="f-ink" d="${NEZ}"/><ellipse class="f-white" cx="45.5" cy="53.2" rx="2.4" ry="1.2" opacity=".35"/><path class="s-ink" d="${bouche}" fill="none" stroke-width="2.6" ${rond}/></g></g></g></g></g>${OBJETS[pose] ?? ''}</svg>`;
}

/** Ses animations, reprises du composant sans ce qui ne sert que dans l'appli. */
export function mouvements() {
	const style = /<style>([\s\S]*)<\/style>/.exec(source)[1];
	return style
		.replace(/\t:global\([\s\S]*?\n\t}\n/g, '')
		.replace(/\t\.hover-only[\s\S]*?\n\t}\n/g, '')
		.replaceAll('var(--primary)', 'var(--loutre, var(--lagon))')
		.replaceAll('var(--card)', 'var(--ecume)')
		.replace(/^\t/gm, '');
}

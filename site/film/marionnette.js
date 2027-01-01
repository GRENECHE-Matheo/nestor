// Un seul Nestor pour tout le film. Ses expressions se mélangent : rien n'est remplacé, tout se transforme.
// Chaque partie est calculée pour l'instant demandé ; le corps, lui, garde le même souffle d'un bout à l'autre.

/** Un changement commence un peu avant le temps fort, et tombe dessus. */
const AVANT = 240;
const PASSAGE = 320;
const ELAN = 620;

const mele = (a, b, t) => a + (b - a) * t;
const borne = (t) => Math.min(1, Math.max(0, t));
const lisse = (t) => {
	const x = borne(t);
	return x * x * x * (x * (6 * x - 15) + 10);
};
/** Dépasse un peu son but et y revient, pour ce qui est souple : oreilles, bras, loupe. */
const elastique = (t) => {
	if (t <= 0) return 0;
	if (t >= 1) return 1;
	const fin = lisse((t - 0.7) / 0.3);
	return mele(
		lisse(t / 0.42) + Math.exp(-5 * t) * Math.sin(t * Math.PI * 2.6) * 0.16 * lisse(t / 0.3),
		1,
		fin
	);
};
const bosse = (t) => (t <= 0 || t >= 1 ? 0 : Math.sin(Math.PI * t) ** 2);
const vague = (tours) => Math.sin(tours * Math.PI * 2);

const REPOS = {
	y: 0,
	large: 0,
	haut: 0,
	tete: 0,
	teteY: 0,
	visageX: 0,
	visageY: 0,
	regardX: 0,
	regardY: 0,
	museau: 0,
	joues: 0,
	oreilleG: 0,
	oreilleD: 0,
	joie: 0,
	oeilY: 43,
	oeilR: 4.6,
	sourcils: 0,
	calme: 1,
	sourire: 0,
	inquiete: 0,
	bras: 0,
	brasTourne: 0,
	main: 0,
	loupe: 0,
	loupeX: 0,
	loupeY: 0,
	loupeTourne: 0,
	goutte: 0,
	eclats: 0,
	cadence: 1
};
const SOUPLES = new Set([
	'bras',
	'oreilleG',
	'oreilleD',
	'loupe',
	'goutte',
	'tete',
	'teteY',
	'eclats'
]);

/** Ce que fait chaque expression. `b` compte les temps de la musique depuis le début du film. */
const HUMEURS = {
	guette(b) {
		// Seuls ses yeux dépassent de l'eau : il regarde d'un côté, puis de l'autre.
		const cote = -1 + 2 * lisse((b - 0.62) / 0.35);
		return { visageX: cote * 2.6, regardX: cote * 2, regardY: -0.6, tete: cote * 1.4, cadence: 0 };
	},
	calme(b, { vers = 0 }) {
		const cote = vers * 0.7 + Math.tanh(2.2 * vague(b / 16)) * (vers ? 0.35 : 1);
		return {
			tete: cote * 1.2,
			visageX: cote * 2.2,
			regardX: cote * 1.9,
			museau: cote * 1.3,
			joues: cote * 0.8
		};
	},
	content(b) {
		// Un saut tous les deux temps : il retombe sur les temps forts.
		const u = (((b / 2) % 1) + 1) % 1;
		const saut = 4 * u * (1 - u);
		const choc = Math.exp(-((Math.min(u, 1 - u) / 0.11) ** 2));
		const oreille = vague(u) * 8;
		return {
			y: -9 * saut,
			large: 0.045 * choc - 0.018 * saut,
			haut: -0.06 * choc + 0.022 * saut,
			visageY: -1.2 * saut,
			oreilleG: -oreille,
			oreilleD: oreille,
			joie: 1,
			calme: 0,
			sourire: 1,
			eclats: 1,
			cadence: 0
		};
	},
	coucou(b) {
		const signe = Math.cos(b * Math.PI);
		return {
			tete: 2.5,
			visageX: 1.6,
			joie: 1,
			calme: 0,
			sourire: 1,
			bras: 1,
			brasTourne: 11 * signe + 15, // la main reste à côté de la tête
			main: 10 * Math.cos((b - 0.14) * Math.PI)
		};
	},
	cherche(b) {
		// La loupe reste devant un œil, et le suit.
		const cote = Math.cos((b / 8) * Math.PI * 2);
		const entre = 1 - cote * cote;
		return {
			tete: cote * 1.2,
			visageX: cote * 2,
			regardX: cote * 2,
			regardY: -entre,
			museau: cote * 1.1,
			loupe: 1,
			loupeX: cote * 4,
			loupeY: -entre,
			loupeTourne: -5 * vague(b / 8),
			cadence: 0.4
		};
	},
	inquiet(b, { vers = 0 }) {
		return {
			haut: 0.02,
			large: -0.01,
			tete: -1.4,
			teteY: 2.3 + 0.25 * vague(b * 2),
			visageX: vers * 2.2 - (vers ? 0 : 1.4),
			visageY: 1,
			regardX: vers * 1.7,
			regardY: 0.9,
			museau: vers * 1.2,
			joues: vers * 0.8,
			oreilleG: -29,
			oreilleD: 29,
			oeilY: 44,
			oeilR: 4,
			sourcils: 1,
			calme: 0,
			inquiete: 1,
			goutte: 1,
			cadence: 0
		};
	}
};

/** Anime un dessin d'après la partition : [[instant, expression, réglages], …]. Rend une fonction de l'instant. */
export function animer(svg, partition, bouches, temps) {
	const parties = Object.groupBy(svg.querySelectorAll('[data-p]'), (e) => e.dataset.p);
	const regler = (nom, attributs) => {
		for (const e of parties[nom])
			for (const [k, v] of Object.entries(attributs)) e.setAttribute(k, v);
	};
	const n = (x) => x.toFixed(3);
	const tourner = (nom, angle, x, y, dx = 0, dy = 0) =>
		regler(nom, { transform: `translate(${n(dx)} ${n(dy)}) rotate(${n(angle)} ${x} ${y})` });
	const etirer = (nom, sx, sy, y = 0) =>
		regler(nom, {
			transform: `translate(0 ${n(y)}) translate(50 100) scale(${n(sx)} ${n(sy)}) translate(-50 -100)`
		});

	return (ms) => {
		const b = ms / temps;
		let v = { ...REPOS, ...HUMEURS[partition[0][1]](b, partition[0][2] ?? {}) };
		let ferme = 0;
		let tasse = 0;
		for (const [quand, nom, reglages = {}] of partition.slice(1)) {
			const ecoule = ms - quand + AVANT;
			if (ecoule <= 0) break;
			const suivante = { ...REPOS, ...HUMEURS[nom](b, reglages) };
			const doux = lisse(ecoule / PASSAGE);
			const souple = elastique(ecoule / ELAN);
			const avant = v;
			v = Object.fromEntries(
				Object.keys(REPOS).map((k) => [
					k,
					mele(avant[k], suivante[k], SOUPLES.has(k) ? souple : doux)
				])
			);
			// Il cligne et se ramasse un peu au moment de changer.
			if (Math.abs(avant.joie - suivante.joie) < 0.5)
				ferme = Math.max(ferme, bosse(ecoule / PASSAGE));
			tasse += bosse(ecoule / PASSAGE) - 0.5 * bosse((ecoule - PASSAGE * 0.8) / PASSAGE);
		}

		// Le souffle, les moustaches et le petit mouvement de tête ne s'arrêtent jamais.
		const souffle = (1 - Math.cos((b / 8) * Math.PI * 2)) / 2;
		const coup = ((1 + Math.cos(b * Math.PI * 2)) / 2) ** 2 * v.cadence;
		// Un clin d'œil de temps en temps, mais jamais juste avant ou après un changement d'humeur.
		const clin = (periode, decalage, duree) => {
			const ecoule = (((ms + decalage) % periode) + periode) % periode;
			const debut = ms - ecoule;
			if (partition.slice(1).some(([quand]) => debut > quand - 700 && debut < quand + 300))
				return 0;
			return bosse(ecoule / duree);
		};
		const paupiere = Math.max(ferme, clin(5230, 1900, 170), clin(7410, 400, 170));
		const frisson = (periode, decalage) => {
			const t = ((((ms + decalage) % periode) + periode) % periode) / 900;
			return t >= 1 ? 0 : 15 * Math.exp(-3.2 * t) * Math.sin(t * Math.PI * 5) * (1 - t);
		};

		etirer('tout', 1 + v.large + 0.03 * tasse, 1 + v.haut - 0.05 * tasse, v.y);
		etirer('corps', 1 - 0.008 * souffle, 1 + 0.028 * souffle);
		regler('porte', { transform: `translate(0 ${n(v.teteY - 0.9 * souffle + 1.1 * coup)})` });
		tourner('tete', v.tete, 50, 72);
		regler('joues', { transform: `translate(${n(v.joues)} 0)` });
		tourner('moustache-g', 1.6 * vague(b / 8.5), 14, 60);
		tourner('moustache-d', -1.6 * vague(b / 8.5), 86, 60);
		tourner('oreille-g', v.oreilleG - frisson(7300, 3000), 14, 46);
		tourner('oreille-d', v.oreilleD + frisson(4700, 800), 86, 46);
		regler('visage', { transform: `translate(${n(v.visageX)} ${n(v.visageY)})` });
		regler('regard', { transform: `translate(${n(v.regardX)} ${n(v.regardY)})` });
		regler('museau', { transform: `translate(${n(v.museau)} 0)` });

		// Les yeux : ronds, ils s'aplatissent en trait ; puis le trait se courbe en sourire.
		const joie = borne(v.joie);
		const plat = borne(joie * 2);
		const courbe = borne(joie * 2 - 1);
		const ouvert = mele(1, 0.12, paupiere * (1 - plat));
		const centre = mele(v.oeilY, 44, plat);
		// Derrière la loupe, l'œil paraît plus gros.
		const gros = [1, 1 + 0.42 * borne(v.loupe) * (1 - plat)];
		parties.oeil.forEach((e, i) => {
			const x = i ? 65 : 35;
			const demi = mele(v.oeilR, 1.4, plat) * ouvert * gros[i];
			const large = mele(v.oeilR, 4.6, plat) * gros[i];
			const a = {
				x: x - large,
				y: centre - demi,
				width: large * 2,
				height: demi * 2,
				rx: Math.min(large, demi)
			};
			for (const [k, val] of Object.entries(a)) e.setAttribute(k, n(val));
			e.style.display = courbe > 0 ? 'none' : '';
		});
		parties.reflet.forEach((e, i) => {
			const haut = mele(1, 1.4 / v.oeilR, plat) * ouvert;
			const a = {
				cx: (i ? 65 : 35) + 1.6 * gros[i],
				cy: centre - 1.7 * haut * gros[i],
				rx: 1.3 * gros[i],
				ry: 1.3 * haut * gros[i],
				opacity: 0.9 * borne(haut * 1.6 - 0.6)
			};
			for (const [k, val] of Object.entries(a)) e.setAttribute(k, n(val));
			e.style.display = courbe > 0 ? 'none' : '';
		});
		const demiLarge = mele(3.2, 5, courbe);
		const bout = mele(44, 45.5, courbe);
		regler('joie', {
			d: [35, 65]
				.map(
					(x) =>
						`M${n(x - demiLarge)} ${n(bout)}Q${x} ${n(mele(44, 38.5, courbe))} ${n(x + demiLarge)} ${n(bout)}`
				)
				.join(''),
			display: courbe > 0 ? 'inline' : 'none'
		});
		const s = borne(v.sourcils);
		const l = mele(0.25, 1, s);
		const sy = 35.25 + (1 - s) * 4;
		regler('sourcils', {
			d: `M${n(34 - 5 * l)} ${n(sy + 1.75 * l)}L${n(34 + 5 * l)} ${n(sy - 1.75 * l)}M${n(66 + 5 * l)} ${n(sy + 1.75 * l)}L${n(66 - 5 * l)} ${n(sy - 1.75 * l)}`,
			'stroke-width': n(2.4 * s),
			display: s > 0.01 ? 'inline' : 'none'
		});
		const p = bouches.calme.map((_, i) =>
			n(
				v.calme * bouches.calme[i] +
					v.sourire * bouches.sourire[i] +
					v.inquiete * bouches.inquiete[i]
			)
		);
		regler('bouche', {
			d: `M50 61L${p[0]} ${p[1]}M${p[2]} ${p[3]}C${p.slice(4, 10).join(' ')}M${p[2]} ${p[3]}C${p.slice(10, 16).join(' ')}`
		});

		// Le bras monte de derrière le corps ; la loupe sort de l'eau ; la goutte perle.
		tourner(
			'bras',
			mele(150, 0, v.bras) + v.brasTourne * borne(v.bras),
			83,
			88,
			-8 * (1 - borne(v.bras))
		);
		tourner('main', v.main, 99, 60);
		const absente = 1 - v.loupe;
		regler('loupe', {
			transform: `translate(${n(v.loupeX + 46 * absente)} ${n(v.loupeY + 80 * absente ** 2 + 6 * absente)}) rotate(${n(v.loupeTourne + 60 * absente)} 65 43)`,
			display: v.loupe > 0.002 ? 'inline' : 'none'
		});
		const chute = (((b / 4) % 1) + 1) % 1;
		const perle = lisse(chute / 0.12) * v.goutte;
		regler('goutte', {
			transform: `translate(${n(90 + 2 * chute)} ${n(23 + 15 * chute ** 2)}) scale(${n(Math.max(0, perle * mele(1, 0.85, chute)))}) translate(-90 -23)`,
			opacity: n(borne(perle * 2) * lisse((1 - chute) / 0.35)),
			display: v.goutte > 0.01 ? 'inline' : 'none'
		});
		parties.eclat.forEach((e, i) => {
			const t = (((b / 4 - i * 0.16) % 1) + 1) % 1;
			const brille = Math.max(0, bosse(t) * 1.15 * v.eclats);
			e.setAttribute('transform', `scale(${n(brille)}) rotate(${n(t * 110)})`);
			e.setAttribute('opacity', n(borne(brille * 1.4)));
		});
	};
}

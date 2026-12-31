// Tout ce qui bouge parce qu'on y touche. Sans ce fichier, la page se lit en entier.
const un = (choix, dans = document) => dans.querySelector(choix);
const tous = (choix, dans = document) => [...dans.querySelectorAll(choix)];

function eau() {
	const scene = un('.scene');
	const curseur = un('.niveau', scene);
	const prise = un('.prise', scene);
	const regler = (niveau) => {
		const juste = Math.min(
			Number(curseur.max),
			Math.max(Number(curseur.min), Math.round(niveau * 10) / 10)
		);
		scene.classList.add('libre');
		scene.style.setProperty('--air', 100 - juste);
		curseur.value = juste;
		dire();
	};
	const dire = () =>
		curseur.setAttribute(
			'aria-valuetext',
			curseur.dataset.valeur.replace('%', `${Math.round(curseur.value)} %`)
		);
	dire();
	curseur.addEventListener('input', () => regler(Number(curseur.value)));

	let ecart = null;
	const hauteur = (e) => {
		const cadre = scene.getBoundingClientRect();
		return 100 - ((e.clientY - cadre.top) / cadre.height) * 100;
	};
	prise.addEventListener('pointerdown', (e) => {
		const air = Number(getComputedStyle(scene).getPropertyValue('--air'));
		ecart = 100 - air - hauteur(e);
		regler(100 - air);
		prise.setPointerCapture(e.pointerId);
		e.preventDefault();
	});
	prise.addEventListener('pointermove', (e) => ecart !== null && regler(hauteur(e) + ecart));
	for (const fin of ['pointerup', 'pointercancel'])
		prise.addEventListener(fin, () => (ecart = null));
}

function semaine() {
	const cadre = un('.jours');
	const vitrine = un('.vitrine', cadre);
	const jours = tous('.jour', cadre).map((jour) => ({ jour, figure: un('figure', jour) }));
	const large = matchMedia('(min-width: 1000px)');
	const montrer = (choisi) => {
		for (const { jour, figure } of jours) {
			jour.classList.toggle('actif', jour === choisi);
			figure.classList.toggle('actif', jour === choisi);
			un('.nestor', figure).classList.toggle('still', large.matches && jour !== choisi);
		}
	};
	const guetteur = new IntersectionObserver(
		(vus) => vus.forEach((v) => v.isIntersecting && montrer(v.target)),
		{
			rootMargin: '-50% 0px -50% 0px'
		}
	);
	const ranger = () => {
		cadre.classList.toggle('vivante', large.matches);
		vitrine.hidden = !large.matches;
		for (const { jour, figure } of jours) {
			(large.matches ? vitrine : jour).append(figure);
			if (large.matches) guetteur.observe(jour);
			else guetteur.unobserve(jour);
		}
		montrer(jours[0].jour);
	};
	large.addEventListener('change', ranger);
	ranger();
}

function installer() {
	const champ = un('.champ');
	const saisie = un('input', champ);
	const domaine = un('b.domaine');
	champ.hidden = false;
	saisie.addEventListener('input', () => {
		// Rien d'autre que ce qu'un nom de domaine peut contenir n'entre dans la ligne à coller.
		const propre = saisie.value
			.trim()
			.toLowerCase()
			.replace(/^https?:\/\//, '')
			.replace(/[^a-z0-9.-]/g, '')
			.replace(/^[.-]+/, '');
		domaine.textContent = propre || domaine.dataset.exemple;
	});
	if (!navigator.clipboard) return;
	for (const bouton of tous('.copier')) {
		const texte = bouton.textContent;
		let attente;
		bouton.hidden = false;
		bouton.setAttribute('aria-live', 'polite');
		bouton.addEventListener('click', async () => {
			await navigator.clipboard.writeText(un('code', bouton.parentElement).textContent);
			bouton.textContent = bouton.dataset.copie;
			clearTimeout(attente);
			attente = setTimeout(() => (bouton.textContent = texte), 2000);
		});
	}
}

function film() {
	const video = un('.ecran video');
	if (!video) return;
	const bouton = un('.lire');
	video.controls = false;
	bouton.hidden = false;
	const lancer = () => {
		bouton.hidden = true;
		video.controls = true;
		video.focus();
		video.play().catch(() => {});
	};
	bouton.addEventListener('click', lancer);
	video.addEventListener('ended', () => {
		video.controls = false;
		bouton.hidden = false;
		video.load();
	});
}

/** Une loutre hors de l'écran ne bouge pas : la page au repos ne coûte rien. */
function repos() {
	const guetteur = new IntersectionObserver((vus) =>
		vus.forEach((v) => v.target.classList.toggle('loin', !v.isIntersecting))
	);
	tous('.nestor, .vague, .prise').forEach((e) => guetteur.observe(e));
}

for (const partie of [eau, semaine, installer, film, repos]) partie();

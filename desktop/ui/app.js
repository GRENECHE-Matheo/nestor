// Page locale de l'appli Nestor : trouver le serveur, puis l'ouvrir dans la fenêtre.
const { invoke } = window.__TAURI__.core;
const { listen } = window.__TAURI__.event;

const TEXTES = {
	fr: {
		connexion_titre: 'Connexion à Nestor…',
		injoignable_titre: 'Nestor ne répond pas',
		injoignable_texte: "Impossible de joindre votre serveur à l'adresse",
		reessayer: 'Réessayer',
		changer: 'Changer de serveur',
		choix_titre: 'Connectez votre Nestor',
		choix_texte: "Choisissez votre serveur dans la liste, ou tapez son adresse. L'appli s'en souviendra.",
		trouves: 'Sur votre réseau',
		rechercher: 'Chercher à nouveau',
		recherche: 'Recherche sur votre réseau…',
		aucun: "Aucun Nestor trouvé automatiquement. Tapez son adresse ci-dessous.",
		manuel: 'Adresse de votre Nestor',
		connecter: 'Se connecter',
		ouvrir: 'Ouvrir',
		nouveau: 'Nouveau : créez votre compte',
		err_adresse: "Cette adresse n'est pas valide. Exemple : http://192.168.1.50:3552",
		err_injoignable: "Pas de Nestor à cette adresse. Vérifiez l'adresse et le port (souvent 3552).",
		maj_titre: 'Mise à jour de Nestor',
		maj_telechargement: 'Téléchargement…',
		maj_installation: 'Installation… Nestor va redémarrer tout seul.',
		ajour_titre: 'Nestor est à jour',
		liaison_confirmer_titre: 'Relier ce PC à votre serveur ?',
		liaison_confirmer_texte:
			"Nestor démarrera en arrière-plan (sans fenêtre) et autorisera uniquement votre serveur ci-dessous à éteindre, redémarrer ou mettre ce PC en veille.",
		liaison_valider: 'Relier ce PC',
		liaison_annuler: 'Annuler',
		liaison_titre: 'Liaison de ce PC…',
		liaison_texte: "Nestor pourra l'éteindre, le redémarrer ou le mettre en veille depuis « Mes PC ».",
		liaison_erreur_titre: "Ce PC n'a pas pu être relié",
		liaison_retour: 'Revenir à Nestor',
		err_code: 'Le code a expiré ou a déjà servi. Recommencez depuis « Mes PC ».',
		err_carte: 'Aucune carte réseau utilisable trouvée sur ce PC.',
		err_https: 'Pour un serveur distant sur Internet, utilisez une adresse HTTPS sécurisée.',
		err_liaison: 'Le serveur Nestor ne répond pas ou a refusé. Réessayez depuis « Mes PC ».'
	},
	en: {
		connexion_titre: 'Connecting to Nestor…',
		injoignable_titre: 'Nestor is not responding',
		injoignable_texte: 'Your server cannot be reached at',
		reessayer: 'Try again',
		changer: 'Change server',
		choix_titre: 'Connect your Nestor',
		choix_texte: 'Pick your server from the list, or type its address. The app will remember it.',
		trouves: 'On your network',
		rechercher: 'Search again',
		recherche: 'Searching your network…',
		aucun: 'No Nestor found automatically. Type its address below.',
		manuel: 'Your Nestor address',
		connecter: 'Connect',
		ouvrir: 'Open',
		nouveau: 'New: create your account',
		err_adresse: 'This address is not valid. Example: http://192.168.1.50:3552',
		err_injoignable: 'No Nestor at this address. Check the address and port (usually 3552).',
		maj_titre: 'Updating Nestor',
		maj_telechargement: 'Downloading…',
		maj_installation: 'Installing… Nestor will restart by itself.',
		ajour_titre: 'Nestor is up to date',
		liaison_confirmer_titre: 'Link this PC to your server?',
		liaison_confirmer_texte:
			'Nestor will run silently in the background at startup and allow only the server below to shut down, restart, or put this PC to sleep.',
		liaison_valider: 'Link this PC',
		liaison_annuler: 'Cancel',
		liaison_titre: 'Linking this PC…',
		liaison_texte: 'Nestor will be able to turn it off, restart it, or put it to sleep from « My PCs ».',
		liaison_erreur_titre: 'This PC could not be linked',
		liaison_retour: 'Back to Nestor',
		err_code: 'The code has expired or was already used. Start again from « My PCs ».',
		err_carte: 'No usable network card found on this PC.',
		err_https: 'For a remote server over the internet, use a secure HTTPS address.',
		err_liaison: 'The Nestor server did not answer or refused. Try again from « My PCs ».'
	}
};
const t = TEXTES[navigator.language?.toLowerCase().startsWith('fr') ? 'fr' : 'en'];
document.documentElement.lang = t === TEXTES.fr ? 'fr' : 'en';
for (const el of document.querySelectorAll('[data-t]')) el.textContent = t[el.dataset.t];

const $ = (id) => document.getElementById(id);
const ecrans = ['maj', 'ajour', 'connexion', 'injoignable', 'choix', 'liaisonConfirmer', 'liaison', 'liaisonErreur'];
const montrer = (id) => ecrans.forEach((e) => ($(e).hidden = e !== id));
const sansSchema = (url) => url.replace(/^https?:\/\//, '');

async function ouvrir(adresse) {
	await invoke('ouvrir', { adresse });
}

async function chercher() {
	$('rechercher').disabled = true;
	$('recherche').hidden = false;
	$('aucun').hidden = true;
	$('liste').replaceChildren();
	try {
		const trouves = await invoke('chercher');
		$('aucun').hidden = trouves.length > 0;
		for (const s of trouves) {
			const li = document.createElement('li');
			const nom = document.createElement('div');
			nom.className = 'nom';
			const b = document.createElement('b');
			b.textContent = 'Nestor';
			const small = document.createElement('small');
			small.textContent = sansSchema(s.url);
			nom.append(b, small);
			li.append(nom);
			if (s.nouveau) {
				const badge = document.createElement('span');
				badge.className = 'badge';
				badge.textContent = t.nouveau;
				li.append(badge);
			}
			const bouton = document.createElement('button');
			bouton.className = 'principal';
			bouton.textContent = t.ouvrir;
			bouton.addEventListener('click', async () => {
				bouton.disabled = true;
				try {
					await ouvrir(s.url);
				} catch (e) {
					erreur(e);
					bouton.disabled = false;
				}
			});
			li.append(bouton);
			$('liste').append(li);
		}
	} finally {
		$('recherche').hidden = true;
		$('rechercher').disabled = false;
	}
}

function erreur(code) {
	$('erreur').textContent = code === 'adresse' ? t.err_adresse : t.err_injoignable;
	$('erreur').hidden = false;
}

function choisir(adresse) {
	montrer('choix');
	if (adresse) $('adresse').value = adresse;
	chercher();
}

async function connecterEnregistre(adresse) {
	montrer('connexion');
	$('adresseConnexion').textContent = sansSchema(adresse);
	try {
		await ouvrir(adresse);
	} catch {
		$('adresseInjoignable').textContent = sansSchema(adresse);
		montrer('injoignable');
	}
}

$('formulaire').addEventListener('submit', async (e) => {
	e.preventDefault();
	$('erreur').hidden = true;
	const bouton = e.submitter;
	bouton.disabled = true;
	try {
		await ouvrir($('adresse').value);
	} catch (code) {
		erreur(code);
	} finally {
		bouton.disabled = false;
	}
});
$('rechercher').addEventListener('click', chercher);
$('changer').addEventListener('click', async () => choisir(await invoke('serveur_enregistre')));
$('reessayer').addEventListener('click', async () => connecterEnregistre(await invoke('serveur_enregistre')));

// Demandée depuis le menu quand la version suivante n'est pas encore prête : son téléchargement s'affiche ici, puis
// l'appli s'installe et redémarre. D'habitude, tout se fait sans rien montrer (voir src-tauri/src/maj.rs).
async function mettreAJour() {
	const mo = (octets) => (octets / 1048576).toLocaleString(document.documentElement.lang, { maximumFractionDigits: 1 });
	await listen('maj', ({ payload }) => {
		montrer('maj');
		$('majActuelle').textContent = payload.actuelle;
		$('majVersion').textContent = payload.version;
		if (payload.installation) {
			$('majBarre').value = 100;
			$('majEtat').textContent = t.maj_installation;
			$('majTaille').textContent = '';
		} else if (payload.total) {
			$('majBarre').value = Math.min(100, (payload.recu * 100) / payload.total);
			$('majTaille').textContent = `${mo(payload.recu)} / ${mo(payload.total)} Mo`;
		}
	});
	return invoke('mettre_a_jour');
}

$('liaisonRetour').addEventListener('click', async () => connecterEnregistre(await invoke('serveur_enregistre')));
$('liaisonAnnuler').addEventListener('click', async () => {
	const enregistre = await invoke('serveur_enregistre');
	if (enregistre) connecterEnregistre(enregistre);
	else choisir(null);
});

// Demandée par la page « Mes PC » ouverte dans l'appli, avec un code à usage unique : l'utilisateur confirme
// explicitement le serveur avant l'échange du code et l'activation du démarrage automatique (voir src-tauri/src/liaison.rs).
async function demanderConfirmationLiaison(code) {
	const enregistre = await invoke('serveur_enregistre');
	if (!enregistre) {
		choisir(null);
		return;
	}
	$('liaisonServeur').textContent = enregistre;
	$('liaisonValider').disabled = false;
	$('liaisonValider').onclick = () => {
		$('liaisonValider').disabled = true;
		relier(code);
	};
	montrer('liaisonConfirmer');
}

async function relier(code) {
	montrer('liaison');
	try {
		await invoke('relier', { code });
	} catch (raison) {
		$('liaisonErreurTexte').textContent =
			raison === 'code'
				? t.err_code
				: raison === 'carte'
					? t.err_carte
					: raison === 'https'
						? t.err_https
						: t.err_liaison;
		montrer('liaisonErreur');
	}
}

(async () => {
	const demande = new URLSearchParams(location.search);
	if (demande.get('relier')) {
		await demanderConfirmationLiaison(demande.get('relier'));
		return;
	}
	montrer('connexion');
	if (demande.has('maj') && !(await mettreAJour())) {
		montrer('ajour');
		await new Promise((fini) => setTimeout(fini, 1500));
	}
	const enregistre = await invoke('serveur_enregistre');
	const changer = demande.has('changer');
	if (enregistre && !changer) {
		connecterEnregistre(enregistre);
	} else {
		choisir(enregistre);
	}
})();

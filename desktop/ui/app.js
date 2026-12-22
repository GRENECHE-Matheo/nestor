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
		err_liaison: 'Le serveur Nestor ne répond pas ou a refusé. Réessayez depuis « Mes PC ».',
		wol_titre: 'Préparer l’allumage à distance',
		wol_sous_titre:
			'Nestor vérifie votre système en lecture seule. Rien n’est modifié tant que vous ne cliquez pas sur « Appliquer » (100 % local, sauvegardé et réversible).',
		wol_reglages_titre: 'Réglages du système et de la carte réseau',
		wol_reverifier: 'Revérifier',
		wol_analyse: 'Analyse locale en cours…',
		wol_appliquer: 'Appliquer les {n} réglages',
		wol_appliquer_1: 'Appliquer le réglage',
		wol_restaurer: 'Restaurer les réglages d’origine',
		wol_ok: 'Déjà bon',
		wol_todo: 'À changer',
		wol_tout_bon: 'Tous les réglages système sont prêts ! Il ne reste plus qu’à vérifier le BIOS ci-dessous.',
		wol_applique_ok: 'Réglages appliqués et vérifiés. Vérifiez le BIOS ci-dessous puis testez depuis « Mes PC ».',
		wol_restaure_ok: 'Vos réglages d’origine ont été restaurés.',
		wol_uac_annule: 'Autorisation administrateur annulée — rien n’a été modifié.',
		wol_admin_echec: 'Impossible d’appliquer certains réglages. Vérifiez que vous acceptez la demande administrateur.',
		wol_aucune_carte: 'Aucune carte Ethernet filaire détectée. Le Wake-on-LAN fonctionne surtout par câble RJ45.',
		wol_ethtool_absent: 'Installez ethtool pour vérifier le Wake-on-LAN automatiquement sous Linux.',
		wol_non_supporte: 'La configuration automatique n’est pas disponible sur ce système.',
		wol_copier: 'Copier',
		wol_copie: 'Copié',
		wol_bios_titre: 'Dernière étape : BIOS de la carte mère',
		wol_led_note:
			'Astuce : sur certaines cartes Realtek (ex. MSI B650), la LED du port RJ45 peut rester éteinte même quand l’allumage à distance fonctionne parfaitement. Éteignez le PC et testez le bouton « Allumer » dans Nestor.',
		wol_labels: {
			fast_startup: ['Démarrage rapide Windows', 'Laisse le PC s’éteindre vraiment pour que la carte réseau écoute'],
			pcie_aspm: ['Économie d’énergie PCIe (ASPM)', 'Empêche la coupure du bus PCIe relié à la carte réseau'],
			wake_on_magic_packet: ['Réveil par Magic Packet', 'Autorise le signal d’allumage envoyé par Nestor'],
			s5_wake_on_lan: ['Wake-on-LAN à l’arrêt (S5)', 'Garde la puce réseau à l’écoute quand le PC est éteint'],
			wol_shutdown_link_speed: ['Vitesse du lien à l’arrêt', 'Évite que la box coupe le lien à 10 Mbps (« Pas vitesse ralentie »)'],
			eee: ['Ethernet à économie d’énergie (EEE)', 'Évite la mise en veille de la carte réseau'],
			advanced_eee: ['Advanced EEE', 'Évite les coupures d’énergie Realtek à l’arrêt'],
			green_ethernet: ['Ethernet vert', 'Évite la baisse de tension sur le port RJ45'],
			power_saving_mode: ['Mode économie d’énergie Realtek', 'Empêche la mise hors tension de la carte'],
			giga_lite: ['Gigabit Lite', 'Évite la perte de lien sur certaines box / switches'],
			power_down_pll: ['Extinction horloge interne (PowerDownPll)', 'Garde la puce réseau active quand le PC est éteint'],
			device_wake_enable: ['Autoriser ce périphérique à réveiller le PC', 'Active le réveil dans Windows'],
			linux_ethtool_wol: ['Wake-on-LAN (ethtool)', 'Active le mode « g » (Magic Packet) sur la carte filaire']
		},
		wol_bios: {
			msi: ['Touche au démarrage : Suppr (puis F7 pour le mode avancé)', [
				'Settings → Advanced → Power Management Setup → ErP Ready : Disabled',
				'Settings → Advanced → Wake Up Event Setup → Wake Up Event By : BIOS',
				'Settings → Advanced → Wake Up Event Setup → Resume By PCI-E Device : Enabled',
				'F10 pour sauvegarder et redémarrer'
			]],
			asus: ['Touche au démarrage : Suppr ou F2 (puis F7 pour le mode avancé)', [
				'Advanced → APM Configuration → ErP Ready : Disabled',
				'Advanced → APM Configuration → Power On By PCI-E : Enabled',
				'F10 pour sauvegarder et redémarrer'
			]],
			gigabyte: ['Touche au démarrage : Suppr', [
				'Settings → Platform Power → ErP : Disabled',
				'Settings → Platform Power → Wake on LAN / Power On By PCI-E : Enabled',
				'F10 pour sauvegarder et redémarrer'
			]],
			asrock: ['Touche au démarrage : Suppr ou F2', [
				'Advanced → ACPI Configuration → PCIE Devices Power On : Enabled',
				'Advanced → ACPI Configuration → Deep Sleep : Disabled',
				'F10 pour sauvegarder et redémarrer'
			]],
			hp: ['Touche au démarrage : F10', [
				'Advanced → Power Management Options → S5 Maximum Power Savings : Disabled',
				'Advanced → Built-in Device Options → Wake on LAN : Enabled',
				'Sauvegarder et redémarrer'
			]],
			dell: ['Touche au démarrage : F2', [
				'Power Management → Deep Sleep Control : Disabled',
				'Power Management → Wake on LAN : LAN Only',
				'Apply puis Exit'
			]],
			lenovo: ['Touche au démarrage : F1 ou Entrée', [
				'Power → ErP / Deep Sleep : Disabled',
				'Power → Wake on LAN : Enabled',
				'F10 pour sauvegarder et redémarrer'
			]],
			acer: ['Touche au démarrage : Suppr ou F2', [
				'Power → Deep Power Off / ErP : Disabled',
				'Power → Wake on LAN / PCI-E Wake : Enabled',
				'F10 pour sauvegarder et redémarrer'
			]],
			biostar: ['Touche au démarrage : Suppr', [
				'Advanced → ACPI Settings → ErP Control : Disabled',
				'Advanced → ACPI Settings → Resume By PCI-E Device : Enabled',
				'F10 pour sauvegarder et redémarrer'
			]],
			generic: ['Touche au démarrage : Suppr, F2 ou F10', [
				'Désactivez ErP / EuP Ready / Deep Sleep (sinon le port RJ45 est coupé)',
				'Activez Wake on LAN / Resume By PCI-E Device / Power On By PCI-E',
				'Sauvegardez (souvent F10) et redémarrez'
			]]
		}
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
		err_liaison: 'The Nestor server did not answer or refused. Try again from « My PCs ».',
		wol_titre: 'Set up remote wake-up',
		wol_sous_titre:
			'Nestor checks your system read-only. Nothing changes until you click « Apply » (100% local, backed up and reversible).',
		wol_reglages_titre: 'System and network adapter settings',
		wol_reverifier: 'Check again',
		wol_analyse: 'Running local check…',
		wol_appliquer: 'Apply {n} changes',
		wol_appliquer_1: 'Apply change',
		wol_restaurer: 'Restore original settings',
		wol_ok: 'Ready',
		wol_todo: 'Needs change',
		wol_tout_bon: 'All system settings are ready! Just check the BIOS settings below.',
		wol_applique_ok: 'Settings applied and verified. Check the BIOS below, then test from « My PCs ».',
		wol_restaure_ok: 'Your original settings have been restored.',
		wol_uac_annule: 'Administrator prompt cancelled — nothing was changed.',
		wol_admin_echec: 'Could not apply some settings. Make sure you accept the administrator prompt.',
		wol_aucune_carte: 'No wired Ethernet card detected. Wake-on-LAN usually requires an RJ45 cable.',
		wol_ethtool_absent: 'Install ethtool to check Wake-on-LAN automatically on Linux.',
		wol_non_supporte: 'Automatic setup is not available on this OS.',
		wol_copier: 'Copy',
		wol_copie: 'Copied',
		wol_bios_titre: 'Last step: motherboard BIOS',
		wol_led_note:
			'Tip: on some Realtek boards (e.g. MSI B650), the RJ45 LED may stay off even when Wake-on-LAN works. Shut down and test the « Wake » button in Nestor.',
		wol_labels: {
			fast_startup: ['Windows Fast Startup', 'Lets the PC truly shut down so the LAN chip listens'],
			pcie_aspm: ['PCIe power saving (ASPM)', 'Prevents cutting power to the PCIe link'],
			wake_on_magic_packet: ['Wake on Magic Packet', 'Allows the wake signal sent by Nestor'],
			s5_wake_on_lan: ['Shutdown Wake-on-LAN (S5)', 'Keeps the network chip listening while off'],
			wol_shutdown_link_speed: ['Shutdown link speed', 'Avoids dropping link to 10 Mbps on modern routers'],
			eee: ['Energy-Efficient Ethernet (EEE)', 'Prevents the adapter from sleeping'],
			advanced_eee: ['Advanced EEE', 'Avoids Realtek power drops on shutdown'],
			green_ethernet: ['Green Ethernet', 'Prevents lowering RJ45 port power'],
			power_saving_mode: ['Realtek Power Saving Mode', 'Stops powering down the network card'],
			giga_lite: ['Gigabit Lite', 'Prevents link drop on some routers / switches'],
			power_down_pll: ['Internal clock power down (PowerDownPll)', 'Keeps the chip ready while shut down'],
			device_wake_enable: ['Allow this device to wake the PC', 'Enables wake permission in Windows'],
			linux_ethtool_wol: ['Wake-on-LAN (ethtool)', 'Enables mode « g » (Magic Packet) on Ethernet']
		},
		wol_bios: {
			msi: ['Key at boot: Del (then F7 for Advanced Mode)', [
				'Settings → Advanced → Power Management Setup → ErP Ready: Disabled',
				'Settings → Advanced → Wake Up Event Setup → Wake Up Event By: BIOS',
				'Settings → Advanced → Wake Up Event Setup → Resume By PCI-E Device: Enabled',
				'Press F10 to save and restart'
			]],
			asus: ['Key at boot: Del or F2 (then F7 for Advanced Mode)', [
				'Advanced → APM Configuration → ErP Ready: Disabled',
				'Advanced → APM Configuration → Power On By PCI-E: Enabled',
				'Press F10 to save and restart'
			]],
			gigabyte: ['Key at boot: Del', [
				'Settings → Platform Power → ErP: Disabled',
				'Settings → Platform Power → Wake on LAN / Power On By PCI-E: Enabled',
				'Press F10 to save and restart'
			]],
			asrock: ['Key at boot: Del or F2', [
				'Advanced → ACPI Configuration → PCIE Devices Power On: Enabled',
				'Advanced → ACPI Configuration → Deep Sleep: Disabled',
				'Press F10 to save and restart'
			]],
			hp: ['Key at boot: F10', [
				'Advanced → Power Management Options → S5 Maximum Power Savings: Disabled',
				'Advanced → Built-in Device Options → Wake on LAN: Enabled',
				'Save and restart'
			]],
			dell: ['Key at boot: F2', [
				'Power Management → Deep Sleep Control: Disabled',
				'Power Management → Wake on LAN: LAN Only',
				'Apply then Exit'
			]],
			lenovo: ['Key at boot: F1 or Enter', [
				'Power → ErP / Deep Sleep: Disabled',
				'Power → Wake on LAN: Enabled',
				'Press F10 to save and restart'
			]],
			acer: ['Key at boot: Del or F2', [
				'Power → Deep Power Off / ErP: Disabled',
				'Power → Wake on LAN / PCI-E Wake: Enabled',
				'Press F10 to save and restart'
			]],
			biostar: ['Key at boot: Del', [
				'Advanced → ACPI Settings → ErP Control: Disabled',
				'Advanced → ACPI Settings → Resume By PCI-E Device: Enabled',
				'Press F10 to save and restart'
			]],
			generic: ['Key at boot: Del, F2 or F10', [
				'Disable ErP / EuP Ready / Deep Sleep (otherwise the RJ45 port loses power)',
				'Enable Wake on LAN / Resume By PCI-E Device / Power On By PCI-E',
				'Save (usually F10) and restart'
			]]
		}
	}
};
const t = TEXTES[navigator.language?.toLowerCase().startsWith('fr') ? 'fr' : 'en'];
document.documentElement.lang = t === TEXTES.fr ? 'fr' : 'en';
for (const el of document.querySelectorAll('[data-t]')) el.textContent = t[el.dataset.t];

const $ = (id) => document.getElementById(id);
const ecrans = ['maj', 'ajour', 'connexion', 'injoignable', 'choix', 'liaisonConfirmer', 'liaison', 'liaisonErreur', 'wol'];
const montrer = (id) => {
	ecrans.forEach((e) => ($(e).hidden = e !== id));
	document.querySelector('.carte')?.classList.toggle('large', id === 'wol');
};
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

async function afficherRapportWol(rapport) {
	$('wolCarte').textContent = rapport.carte_nom
		? `${rapport.carte_nom}${rapport.carte_mac ? ` · ${rapport.carte_mac}` : ''}`
		: '';
	$('wolListe').replaceChildren();
	for (const r of rapport.reglages) {
		const [titre, detail] = t.wol_labels[r.id] || [r.cle, ''];
		const li = document.createElement('li');
		const nom = document.createElement('div');
		nom.className = 'nom';
		const b = document.createElement('b');
		b.textContent = titre;
		const small = document.createElement('small');
		small.textContent = r.ok ? detail : `${r.cle} : ${r.actuel} → ${r.cible} · ${detail}`;
		nom.append(b, small);
		const badge = document.createElement('span');
		badge.className = `wol-etat ${r.ok ? 'ok' : 'todo'}`;
		badge.textContent = r.ok ? t.wol_ok : t.wol_todo;
		li.append(nom, badge);
		$('wolListe').append(li);
	}
	const noteTexte =
		rapport.note_code === 'aucune_carte'
			? t.wol_aucune_carte
			: rapport.note_code === 'ethtool_absent'
				? t.wol_ethtool_absent
				: rapport.note_code === 'non_supporte'
					? t.wol_non_supporte
					: rapport.a_modifier === 0 && rapport.reglages.length > 0
						? t.wol_tout_bon
						: '';
	$('wolNote').textContent = noteTexte;
	$('wolNote').hidden = !noteTexte;

	$('wolLinuxBloc').hidden = !rapport.commande_linux;
	if (rapport.commande_linux) {
		$('wolLinuxCmd').textContent = rapport.commande_linux;
		$('wolLinuxCopier').textContent = t.wol_copier;
		$('wolLinuxCopier').onclick = async () => {
			await navigator.clipboard?.writeText(rapport.commande_linux);
			$('wolLinuxCopier').textContent = t.wol_copie;
		};
	}

	const btn = $('wolAppliquer');
	btn.hidden = rapport.a_modifier === 0;
	btn.disabled = false;
	btn.textContent = rapport.a_modifier === 1 ? t.wol_appliquer_1 : t.wol_appliquer.replace('{n}', String(rapport.a_modifier));
	$('wolRestaurer').hidden = !rapport.sauvegarde_disponible;
	$('wolRestaurer').disabled = false;

	const modele = [rapport.bios.fabricant, rapport.bios.modele].filter(Boolean).join(' · ');
	$('wolBiosModele').textContent = modele;
	const [touche, etapes] = t.wol_bios[rapport.bios.marque] || t.wol_bios.generic;
	$('wolBiosTouche').textContent = touche;
	$('wolBiosEtapes').replaceChildren();
	for (const step of etapes) {
		const li = document.createElement('li');
		li.textContent = step;
		$('wolBiosEtapes').append(li);
	}
}

async function ouvrirWol() {
	montrer('wol');
	$('wolMessage').hidden = true;
	$('wolErreur').hidden = true;
	$('wolChargement').hidden = false;
	$('wolReverifier').disabled = true;
	$('wolAppliquer').disabled = true;
	$('wolRestaurer').disabled = true;
	try {
		await afficherRapportWol(await invoke('wol_analyser'));
	} catch {
		$('wolErreur').textContent = t.wol_admin_echec;
		$('wolErreur').hidden = false;
	} finally {
		$('wolChargement').hidden = true;
		$('wolReverifier').disabled = false;
	}
}

$('wolReverifier').addEventListener('click', ouvrirWol);
$('wolRetour').addEventListener('click', async () => {
	const enregistre = await invoke('serveur_enregistre');
	if (enregistre) connecterEnregistre(enregistre);
	else choisir(null);
});
$('wolAppliquer').addEventListener('click', async () => {
	$('wolMessage').hidden = true;
	$('wolErreur').hidden = true;
	$('wolAppliquer').disabled = true;
	$('wolRestaurer').disabled = true;
	try {
		await afficherRapportWol(await invoke('wol_appliquer'));
		$('wolMessage').textContent = t.wol_applique_ok;
		$('wolMessage').hidden = false;
	} catch (code) {
		$('wolErreur').textContent = code === 'uac_annule' ? t.wol_uac_annule : t.wol_admin_echec;
		$('wolErreur').hidden = false;
		$('wolAppliquer').disabled = false;
		$('wolRestaurer').disabled = false;
	}
});
$('wolRestaurer').addEventListener('click', async () => {
	$('wolMessage').hidden = true;
	$('wolErreur').hidden = true;
	$('wolAppliquer').disabled = true;
	$('wolRestaurer').disabled = true;
	try {
		await afficherRapportWol(await invoke('wol_restaurer'));
		$('wolMessage').textContent = t.wol_restaure_ok;
		$('wolMessage').hidden = false;
	} catch (code) {
		$('wolErreur').textContent = code === 'uac_annule' ? t.wol_uac_annule : t.wol_admin_echec;
		$('wolErreur').hidden = false;
		$('wolAppliquer').disabled = false;
		$('wolRestaurer').disabled = false;
	}
});

(async () => {
	const demande = new URLSearchParams(location.search);
	if (demande.has('wol')) {
		await ouvrirWol();
		return;
	}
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

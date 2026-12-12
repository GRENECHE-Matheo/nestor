// Same bilingual, bundled UI as the server picker. Only this local window has the chat permissions.
const { invoke } = window.__TAURI__.core;
const fr = navigator.language.startsWith('fr');
document.documentElement.lang = fr ? 'fr' : 'en';
const labels = {
	title: ['Choisir mon IA', 'Choose my AI'],
	back: ['Retour à Nestor', 'Back to Nestor'],
	protected: ['Discussion effacée à la fermeture', 'Closing clears this chat'],
	remember: [
		'Mémoriser sur ce PC (coffre Windows)',
		'Remember on this PC (Windows Credential Manager)'
	],
	unknown: ['État de la clé inconnu', 'Key status unknown'],
	saved: ['Clé mémorisée dans Windows', 'Key saved in Windows'],
	remove: ['Oublier ma clé', 'Forget my key'],
	vault: [
		'Coffre Windows indisponible. Réessayez ou utilisez une clé temporaire.',
		'Windows Credential Manager unavailable. Retry or use a temporary key.'
	],
	refresh: ['Actualiser la liste', 'Refresh list'],
	private: ['Connexion directe depuis ce PC', 'Connect directly from this PC'],
	provider: ['Fournisseur', 'Provider'],
	keyLabel: ['Votre clé API', 'Your API key'],
	obtain: ['Créer une clé ↗', 'Get a key ↗'],
	modelLabel: ['Modèle', 'Model'],
	load: ['Voir mes modèles', 'List my models'],
	list: ['Choisir un modèle…', 'Select a model…'],
	custom: ['Saisir un autre modèle…', 'Enter another model…'],
	manual: [
		'Saisissez l’identifiant exact du modèle de discussion.',
		'Enter the exact chat model ID.'
	],
	notice: [
		' reçoit votre clé et vos messages. Pour garder le fil, Nestor joint les 10 derniers échanges à chaque question. Vous pouvez continuer au-delà. Frais possibles.',
		' receives your key and messages. Nestor includes the last 10 exchanges with each question. You can keep chatting beyond that. Charges may apply.'
	],
	start: ['Utiliser pour cette discussion', 'Use for this chat'],
	read: [
		'Je peux vous guider. Je ne vois pas votre serveur et je ne lance aucune commande. Évitez les informations sensibles.',
		'I can guide you, but cannot see your server or run commands. Avoid sensitive information.'
	],
	forget: ['Réglages et clé', 'Settings and key'],
	question: ['Votre question', 'Your question'],
	send: ['Envoyer', 'Send'],
	wait: ['Un instant…', 'One moment…'],
	key: [
		'Clé refusée ou accès non autorisé. Vérifiez le fournisseur et la clé.',
		'Key rejected or access denied. Check the provider and key.'
	],
	quota: [
		'Quota ou limite atteinte. Vérifiez votre compte API.',
		'Limit reached. Check your API account.'
	],
	model: [
		'Modèle indisponible ou incompatible. Choisissez un autre modèle de discussion.',
		'Model unavailable or incompatible. Try another chat model.'
	],
	network: [
		'Fournisseur injoignable. Vérifiez la connexion.',
		'Provider unreachable. Check your connection.'
	],
	empty: [
		'Liste indisponible. Vous pouvez saisir un identifiant à la main.',
		'No list available. Enter a model ID manually.'
	],
	response: [
		'Réponse inutilisable. Essayez un autre modèle de discussion.',
		'Unsupported reply. Try another chat model.'
	],
	found: [
		'Choisissez un modèle de discussion. Son tarif dépend du fournisseur.',
		'Choose a chat model. Prices vary by provider.'
	]
};
const t = (k) => (labels[k] || labels.response)[fr ? 0 : 1];
for (const el of document.querySelectorAll('[data-i]')) el.textContent = t(el.dataset.i);
const el = (id) => document.getElementById(id);
const providers = {
	openai: 'api.openai.com',
	anthropic: 'api.anthropic.com',
	gemini: 'generativelanguage.googleapis.com',
	mistral: 'api.mistral.ai'
};
const provider = el('provider'),
	key = el('key'),
	model = el('model'),
	load = el('load'),
	choices = el('choices'),
	question = el('question'),
	statusLine = el('status');
let generation = 0,
	session = null,
	previous = [];
let saved = false;
function ready() {
	return saved || (!!key.value.trim() && !/\s/.test(key.value.trim()));
}
function credentials() {
	return { fournisseur: provider.value, cle: saved ? null : key.value.trim() };
}
function clearList() {
	generation++;
	el('manual').disabled = false;
	choices.hidden = true;
	model.value = '';
	model.hidden = true;
	model.required = false;
	el('selection').hidden = true;
	el('start').hidden = true;
	el('manual').hidden = false;
	load.className = 'principal';
	load.type = 'submit';
	load.textContent = t('load');
	choices.replaceChildren();
	load.disabled = !ready();
	statusLine.textContent = '';
}
function forget() {
	saved = false;
	el('remember').checked = false;
	el('saved').querySelector('strong').textContent = t('saved');
	el('opt').hidden = el('saved').hidden = true;
	key.hidden = el('keyLabel').hidden = el('obtain').hidden = false;
	key.required = true;
	session = null;
	document.querySelector('h1').textContent = t('title');
	previous = [];
	key.value = '';
	question.value = '';
	question.disabled = false;
	el('send').disabled = false;
	el('turns').replaceChildren();
	el('chat').hidden = true;
	el('settings').hidden = false;

	el('notice').textContent = providers[provider.value] + t('notice');
	clearList();
}
async function settings() {
	forget();
	const token = generation;
	try {
		const id = await invoke('coffre', { fournisseur: provider.value, action: 'status' });
		if (token !== generation || typeof id !== 'string') return;
		saved = !!id;
		el('opt').hidden = saved;
		if (saved) {
			key.hidden = el('keyLabel').hidden = el('obtain').hidden = true;
			key.required = false;
			el('saved').hidden = false;
			load.disabled = false;
			selectMode(true);
			model.value = id;
			updateStart();
			el('start').focus();
		}
	} catch {
		if (token === generation) {
			statusLine.textContent = t('vault');
			el('saved').hidden = false;
			el('saved').querySelector('strong').textContent = t('unknown');
		}
	}
}
el('remove').onclick = async () => {
	const token = ++generation;
	try {
		await invoke('coffre', { fournisseur: provider.value, action: 'remove' });
		if (token === generation) await settings();
	} catch {
		if (token === generation) statusLine.textContent = t('vault');
	}
};
settings();
provider.onchange = settings;
el('forget').onclick = settings;
window.addEventListener('pagehide', forget);
key.oninput = () => {
	if (!model.hidden && choices.hidden) {
		generation++;
		load.disabled = !ready();
		updateStart();
		statusLine.textContent = '';
	} else clearList();
};
el('obtain').onclick = () =>
	invoke('obtenir_cle', { fournisseur: provider.value }).catch(
		() => (statusLine.textContent = t('network'))
	);
function selectMode(manual) {
	el('selection').hidden = false;
	model.hidden = !manual;
	model.required = manual;
	el('selection').querySelector('label').htmlFor = manual ? 'model' : 'choices';
	el('info').textContent = t(manual ? 'manual' : 'found');
	el('manual').hidden = true;
	load.className = 'lien';
	load.textContent = t('refresh');
	load.type = 'button';
	el('start').hidden = false;
	if (manual) {
		model.value = '';
		model.focus();
	}
	updateStart();
}
function updateStart() {
	el('start').disabled = !ready() || !model.value.trim();
}
el('manual').onclick = () => selectMode(true);
choices.onchange = () => {
	if (!choices.value.trim()) selectMode(true);
	else {
		selectMode(false);
		model.value = choices.value;
		updateStart();
	}
};
model.oninput = updateStart;
function leave() {
	forget();
	invoke('fermer_assistant').catch(() => (statusLine.textContent = t('network')));
}
el('back').onclick = leave;
window.addEventListener('keydown', (e) => {
	if (e.key === 'Escape') leave();
});
document.body.addEventListener('click', (e) => {
	if (e.target === document.body) leave();
});
load.onclick = async (e) => {
	e.preventDefault();
	const token = ++generation;
	el('manual').disabled = true;
	load.disabled = true;
	el('start').disabled = true;
	statusLine.textContent = t('wait');
	try {
		const ids = await invoke('modeles', credentials());
		if (token !== generation) return;
		choices.replaceChildren(new Option(t('list'), ''));
		choices.options[0].disabled = true;
		for (const id of ids) choices.add(new Option(id, id));
		choices.add(new Option(t('custom'), ' '));
		choices.hidden = !ids.length;
		model.value = '';
		selectMode(!ids.length);
		statusLine.textContent = ids.length ? '' : t('empty');
		if (ids.length) choices.focus();
	} catch (e) {
		if (token === generation) statusLine.textContent = t(e === 'response' ? 'empty' : e);
	} finally {
		if (token === generation) {
			load.disabled = false;
			el('manual').disabled = false;
			updateStart();
		}
	}
};
el('settings').onsubmit = async (e) => {
	e.preventDefault();
	if (!ready()) {
		statusLine.textContent = t('key');
		return;
	}
	if (!/^[a-zA-Z0-9._:/-]{1,128}$/.test(model.value.trim())) {
		statusLine.textContent = t('model');
		return;
	}
	const next = { ...credentials(), modele: model.value.trim() };
	if (!saved && !el('opt').hidden && el('remember').checked) {
		const token = ++generation;
		el('start').disabled = true;
		try {
			await invoke('coffre', { action: 'save', ...next });
			if (token !== generation) return;
			next.cle = null;
		} catch {
			if (token === generation) {
				statusLine.textContent = t('vault');
				updateStart();
			}
			return;
		}
	}
	session = next;
	key.value = '';
	clearList();
	el('settings').hidden = true;
	el('chat').hidden = false;
	document.querySelector('h1').textContent = fr ? 'Discuter avec Nestor' : 'Chat with Nestor';
	el('active').textContent = provider.selectedOptions[0].text + ' · ' + session.modele;
	question.focus();
};
el('ask').onsubmit = async (e) => {
	e.preventDefault();
	const q = question.value.trim();
	if (!session || !q || question.disabled) return;
	const token = ++generation;
	question.value = '';
	question.disabled = true;
	el('send').disabled = true;
	statusLine.textContent = t('wait');
	try {
		const reply = await invoke('discuter', { ...session, question: q, previous });
		if (token !== generation) return;
		previous = [...previous.slice(-9), { question: q, reply }];
		statusLine.textContent = '';
		const turns = el('turns');
		turns.replaceChildren();
		for (const turn of previous)
			for (const text of [turn.question, turn.reply]) {
				const p = document.createElement('p');
				p.textContent = text;
				turns.append(p);
			}
		turns.scrollTop = turns.scrollHeight;
	} catch (error) {
		if (token === generation) {
			question.value = q;
			statusLine.textContent = t(error);
		}
	} finally {
		if (token === generation) {
			question.disabled = false;
			el('send').disabled = false;
			question.focus();
		}
	}
};

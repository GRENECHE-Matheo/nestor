// Same bilingual, bundled UI as the server picker. Only this local window has the chat permissions.
const { invoke } = window.__TAURI__.core;
const fr = navigator.language.startsWith('fr');
document.documentElement.lang = fr ? 'fr' : 'en';
const labels = {
	title: ['Discuter avec Nestor', 'Chat with Nestor'],
	private: ['Sur ce PC · sans passer par votre serveur', 'On this PC · bypasses your server'],
	provider: ['Fournisseur', 'Provider'],
	keyLabel: ['Votre clé API', 'Your API key'],
	obtain: ['Créer une clé ↗', 'Get a key ↗'],
	modelLabel: ['Modèle', 'Model'],
	load: ['Voir mes modèles', 'List my models'],
	list: ['Modèles disponibles', 'Available models'],
	custom: ['Saisir un autre modèle…', 'Enter another model…'],
	manual: [
		'Gardez le modèle proposé ou saisissez son identifiant exact.',
		'Keep the suggested model or enter its exact ID.'
	],
	notice: [
		' reçoit votre clé et, pour discuter, votre message avec deux échanges au maximum. Frais possibles. La fermeture efface la clé.',
		' receives your key and, for chat, your message with up to two previous exchanges. Charges may apply. Closing clears your key.'
	],
	start: ['Utiliser pour cette discussion', 'Use for this chat'],
	read: [
		'Je peux vous guider. Je ne vois pas votre serveur et je ne lance aucune commande. Évitez les informations sensibles.',
		'I can guide you, but cannot see your server or run commands. Avoid sensitive information.'
	],
	forget: ['Changer ou oublier la clé', 'Change or forget key'],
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
		'Choisissez un modèle dans la liste ou saisissez son identifiant.',
		'Pick a model from the list or enter its ID.'
	]
};
const t = (k) => (labels[k] || labels.response)[fr ? 0 : 1];
for (const el of document.querySelectorAll('[data-i]')) el.textContent = t(el.dataset.i);
const el = (id) => document.getElementById(id);
const providers = {
	openai: ['gpt-5.4-mini', 'api.openai.com'],
	anthropic: ['claude-haiku-4-5', 'api.anthropic.com'],
	gemini: ['gemini-3.1-flash-lite', 'generativelanguage.googleapis.com'],
	mistral: ['mistral-small-latest', 'api.mistral.ai']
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
function clearList() {
	generation++;
	choices.hidden = true;
	model.hidden = false;
	choices.replaceChildren();
	load.disabled = !key.value.trim() || /\s/.test(key.value.trim());
	statusLine.textContent = '';
}
function forget() {
	session = null;
	previous = [];
	key.value = '';
	question.value = '';
	question.disabled = false;
	el('send').disabled = false;
	el('turns').replaceChildren();
	el('chat').hidden = true;
	el('settings').hidden = false;
	model.value = providers[provider.value][0];
	el('notice').textContent = providers[provider.value][1] + t('notice');
	clearList();
}
forget();
provider.onchange = forget;
el('forget').onclick = forget;
window.addEventListener('pagehide', forget);
key.oninput = clearList;
el('obtain').onclick = () =>
	invoke('obtenir_cle', { fournisseur: provider.value }).catch(
		() => (statusLine.textContent = t('network'))
	);
choices.onchange = () => {
	model.hidden = !!choices.value;
	if (choices.value) model.value = choices.value;
	else {
		model.focus();
		model.select();
	}
};
model.oninput = () => {
	choices.selectedIndex = 0;
};
load.onclick = async () => {
	const token = ++generation;
	load.disabled = true;
	statusLine.textContent = t('wait');
	try {
		const ids = await invoke('modeles', { fournisseur: provider.value, cle: key.value.trim() });
		if (token !== generation) return;
		choices.replaceChildren();
		for (const id of ids) choices.add(new Option(id, id));
		choices.add(new Option(t('custom'), ''));
		choices.value = ids.includes(model.value) ? model.value : '';
		choices.hidden = !ids.length;
		model.hidden = !!choices.value;
		statusLine.textContent = t(ids.length ? 'found' : 'empty');
	} catch (e) {
		if (token === generation) statusLine.textContent = t(e === 'response' ? 'empty' : e);
	} finally {
		if (token === generation) load.disabled = false;
	}
};
el('settings').onsubmit = (e) => {
	e.preventDefault();
	if (!key.value.trim() || /\s/.test(key.value.trim())) {
		statusLine.textContent = t('key');
		return;
	}
	if (!/^[a-zA-Z0-9._:/-]{1,128}$/.test(model.value.trim())) {
		statusLine.textContent = t('model');
		return;
	}
	session = { fournisseur: provider.value, cle: key.value.trim(), modele: model.value.trim() };
	key.value = '';
	clearList();
	el('settings').hidden = true;
	el('chat').hidden = false;
	el('active').textContent = provider.selectedOptions[0].text + ' · ' + session.modele;
	question.focus();
};
el('ask').onsubmit = async (e) => {
	e.preventDefault();
	const q = question.value.trim();
	if (!session || !q || question.disabled) return;
	const token = ++generation;
	question.disabled = true;
	el('send').disabled = true;
	statusLine.textContent = t('wait');
	try {
		const reply = await invoke('discuter', { ...session, question: q, previous });
		if (token !== generation) return;
		previous = [...previous.slice(-1), { question: q, reply }];
		question.value = '';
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
		if (token === generation) statusLine.textContent = t(error);
	} finally {
		if (token === generation) {
			question.disabled = false;
			el('send').disabled = false;
			question.focus();
		}
	}
};

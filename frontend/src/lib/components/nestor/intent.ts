// Training phrases stay in the app. A user's questions and inventory never enter the training set.
const examples = {
	status: [
		'état du serveur',
		'bilan de santé',
		'tout fonctionne',
		'le serveur va bien',
		'mes applis fonctionnent',
		'liste des applications',
		'quelles applis tournent',
		'vérifier le serveur',
		'statut',
		'ça marche',
		'voir mes services',
		'en marche',
		'le serveur fonctionne',
		'server status',
		'health check',
		'running apps',
		'list services',
		'is everything working',
		'online',
		'overview'
	],
	issues: [
		'appli en panne',
		'ne marche plus',
		'ne fonctionne pas',
		'ne démarre plus',
		'applications arrêtées',
		'quelles applis posent problème',
		'hors ligne',
		'erreur',
		'plantage',
		'bug',
		'problème serveur',
		'consulter les logs',
		'crash',
		'voir les journaux',
		'stopped apps',
		'not working',
		'offline',
		'won’t start',
		'broken',
		'unhealthy',
		'errors',
		'logs',
		'down'
	],
	resources: [
		'mon serveur rame',
		'trop lent',
		'serveur lent',
		'pc lent',
		'ça rame',
		'server is slow',
		'lente',
		'optimiser',
		'optimisation',
		'consommation',
		'mémoire',
		'ram',
		'processeur',
		'ressources',
		'limite cpu',
		'plus rapide',
		'performances',
		'latence',
		'lag',
		'ralentit',
		'slow',
		'optimize',
		'memory',
		'speed up',
		'processor',
		'resources',
		'cpu usage',
		'limits'
	],
	manage: [
		'redémarre',
		'relance',
		'démarrer',
		'lance',
		'arrête',
		'pause',
		'gère',
		'réglages',
		'ouvrir la fiche',
		'redémarrer',
		'arrêter',
		'allumer',
		'reboot',
		'restart',
		'start',
		'stop',
		'stoppe',
		'manage',
		'settings',
		'configure'
	],
	catalogue: [
		'installer',
		'installe',
		'ajouter une appli',
		'ajoute',
		'catalogue',
		'héberger',
		'créer un serveur',
		'nouvelle application',
		'install',
		'add an app',
		'catalog',
		'create a server',
		'new app',
		'host an app'
	],
	updates: [
		'mise à jour',
		'mises à jour',
		'mettre à jour',
		'mets à jour',
		'maj',
		'actualiser les applis',
		'nouvelles versions',
		'update',
		'updates available',
		'upgrade',
		'new versions',
		'outdated'
	],
	minecraft: [
		'joueurs connectés',
		'qui est en ligne',
		'liste blanche',
		'adresse minecraft',
		'rejoindre la partie',
		'serveurs minecraft',
		'mes mondes',
		'minecraft players',
		'whitelist',
		'join game',
		'minecraft address',
		'minecraft servers'
	],
	computers: [
		'mes pc',
		'réveiller mon ordinateur',
		'allumer mon pc',
		'éteindre le pc',
		'mettre en veille',
		'mes ordinateurs',
		'my computers',
		'wake pc',
		'turn off computer',
		'sleep pc',
		'my pcs'
	]
};

export type Topic = keyof typeof examples;
type Vector = Record<string, number>;
type Prototype = { topic: Topic; vector: Vector };
export type IntentModel = { version: 1; prototypes: Prototype[] };

export function normalizeWords(text: string): string {
	return text
		.normalize('NFD')
		.replace(/\p{M}/gu, '')
		.toLowerCase()
		.replace(/[^\p{L}\d]+/gu, ' ')
		.trim();
}

const filler = new Set(
	'a au aux ce cette comment de des du en est et je l la le les ma mes mon pour que qui sur un une vous veux voudrais peux souhaite tu moi the an for i my is are to me can you please'.split(
		' '
	)
);

// Unit vectors make a dot product equal to cosine similarity. Whole words carry more weight than spelling fragments.
function features(text: string): Vector {
	const vector: Vector = {};
	for (const word of new Set(normalizeWords(text).split(' '))) {
		// A single letter left by a contraction (e.g. "t qui" or "won’t") is not a server intent.
		if (word.length < 2 || filler.has(word)) continue;
		vector['w:' + word] = 2;
		const padded = '^' + word + '$';
		for (let i = 0; i + 3 <= padded.length; i++) vector['g:' + padded.slice(i, i + 3)] = 1;
	}
	const norm = Math.hypot(...Object.values(vector));
	for (const key of Object.keys(vector)) vector[key] = vector[key]! / norm;
	return vector;
}

export function buildModel(): IntentModel {
	const prototypes = (Object.keys(examples) as Topic[]).flatMap((topic) =>
		examples[topic].map((phrase) => ({ topic, vector: features(phrase) }))
	);
	return { version: 1, prototypes };
}

export function loadModel(raw: string): IntentModel {
	const model: IntentModel = JSON.parse(raw);
	if (
		model.version !== 1 ||
		!Array.isArray(model.prototypes) ||
		model.prototypes.length === 0 ||
		!model.prototypes.every(
			({ topic, vector }) =>
				typeof topic === 'string' &&
				Object.hasOwn(examples, topic) &&
				vector &&
				typeof vector === 'object' &&
				!Array.isArray(vector) &&
				Object.values(vector).every(Number.isFinite)
		)
	) {
		throw new Error('Invalid local intent model');
	}
	return model;
}

// A named game takes precedence over generic "server status" phrases, even for
// short queries and misspellings. Keep installation requests in the catalogue.
const minecraftVector = features('minecraft');
function mentionsMinecraft(words: string): boolean {
	if (/\b(mc|mine craft|joueurs?|players?|qui joue)\b/.test(words)) return true;
	return words.split(' ').some((word) => {
		if (!word.startsWith('mi') || word.length < 7 || word.length > 11) return false;
		const similarity = Object.entries(features(word)).reduce((sum, [key, value]) => sum + value * (minecraftVector[key] ?? 0), 0);
		return similarity >= 0.38;
	});
}

export function isSensitiveRequest(words: string): boolean {
	return (
		/\b(supprim\w*|effac\w*|detru\w*|format\w*|desinstall\w*|nettoi\w*|vide\w*|delete|erase|wipe|purge|remove|uninstall|reset|prune|shell|terminal|sudo|execute\w*|ignore\w*|rm)\b/.test(
			words
		) || /\b(password|secret|token|key|cle|mot de passe)\b/.test(words)
	);
}

export function asksAboutNestor(words: string): boolean {
	const text = words.replace(/^(salut|bonjour|hey|hello|hi|nestor) /, '');
	if (text === 'qui est nestor' || text === 'who is nestor' || text === 'presente toi') return true;
	const question = text.replace(/ (toi|nestor)$/, '');
	return (
		/^(t|t es|tu es|tes|vous etes|c|c est) (qui|ki)$/.test(question) ||
		/^(tqui|tki|qui es tu|qui etes vous)$/.test(question) ||
		/^comment (tu t appelles|t appelles tu|vous appelez vous)$/.test(question) ||
		/^(c quoi|c koi|c est quoi|quel est) (ton|votre) nom$/.test(question) ||
		/^(who are you|who r u|what s your name|what is your name)$/.test(question)
	);
}

export function inferTopic(model: IntentModel, text: string): Topic | null {
	const words = normalizeWords(text);
	if (!words || isSensitiveRequest(words) || asksAboutNestor(words)) return null;
	if (mentionsMinecraft(words)) {
		if (
			/\b(install\w*|creer?|create|catalog\w*|heberg\w*|host)\b/.test(words) ||
			(/\b(ajout\w*|add|nouveau|new)\b/.test(words) && !/\b(joueurs?|players?|whitelist|liste blanche)\b/.test(words))
		)
			return 'catalogue';
		return 'minecraft';
	}
	if (/\b(comment (vont|va|sont|est)|etat|statut|bilan)\b.*\bserv(eur)?s?\b/.test(words)) return 'status';
	const query = Object.entries(features(words));
	const scores = new Map<Topic, number>();
	for (const { topic, vector } of model.prototypes) {
		const similarity = query.reduce((sum, [key, value]) => sum + value * (vector[key] ?? 0), 0);
		scores.set(topic, Math.max(scores.get(topic) ?? 0, similarity));
	}
	const [best, next] = [...scores.entries()].sort((a, b) => b[1] - a[1]);
	if (!best || best[1] < 0.43 || best[1] - (next?.[1] ?? 0) < 0.07) return null;
	return best[0];
}

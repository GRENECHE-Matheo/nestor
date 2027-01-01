import { m } from '#lib/paraglide/messages.js';
import { installService } from '#lib/services/install-service.js';
import userStore from '#lib/stores/user-store.svelte.js';
import type { InstallContext, InstallQuestion, InstallSource } from '#lib/types/install.js';
import type { Template } from '#lib/types/template.js';

/** What Nestor cannot know on the server: how the person reaches it, their time zone, who they are. */
export function installContext(): InstallContext {
	const user = userStore.current;
	return {
		host: window.location.hostname,
		timeZone: Intl.DateTimeFormat().resolvedOptions().timeZone,
		email: user?.email ?? undefined,
		username: user?.username
	};
}

/** An app of the catalogue, to install. */
export const catalogueSource = (template: Template): InstallSource => ({
	key: template.id,
	name: template.name,
	templateId: template.id,
	plan: (context) => installService.plan(template.id, context),
	install: (context, answers, ports, anotherCopy) => installService.install(template.id, context, answers, ports, anotherCopy)
});

/** The answers that were given, without the fields left empty. */
export const givenAnswers = (answers: Record<string, string>) =>
	Object.fromEntries(Object.entries(answers).filter(([, value]) => value.trim() !== ''));

export const missesAnswer = (questions: InstallQuestion[], answers: Record<string, string>) =>
	questions.some((question) => question.required && !(answers[question.key] ?? '').trim());

/** The usual failures, said plainly; empty for the others. */
export function installErrorReason(error: string): string {
	const text = error.toLowerCase();
	if (text.includes('loses the files of the app')) return m.install_error_old_docker();
	if (text.includes('keeps stopping right after it starts')) return m.install_error_stops();
	if (/port [0-9]+ is already allocated or invalid|conflicting port choices/.test(text)) return m.install_port_busy();
	if (/^build the/.test(text) && /did not complete successfully/.test(text)) return m.install_error_build();
	if (/pull|manifest|image/.test(text) && /not found|unknown|denied/.test(text)) return m.install_error_image();
	if (/port (?:[0-9]+ )?is already allocated|address already in use|only one usage/.test(text)) return m.install_error_port();
	if (/no space left/.test(text)) return m.install_error_space();
	if (/timeout|timed out|deadline/.test(text)) return m.install_error_timeout();
	return '';
}

// The words of a setting's name, such as BOOKS_PATH → books, SONARR_API_KEY → Sonarr.
const FOLDER_WORDS: Record<string, () => string> = {
	books: m.install_folder_books,
	audiobooks: m.install_folder_audiobooks,
	podcasts: m.install_folder_podcasts,
	movies: m.install_folder_movies,
	tv: m.install_folder_tv,
	music: m.install_folder_music,
	downloads: m.install_folder_downloads,
	photos: m.install_folder_photos,
	originals: m.install_folder_photos,
	media: m.install_folder_media,
	data: m.install_folder_media,
	library: m.install_folder_library,
	source: m.install_folder_source
};

function subject(key: string): string {
	return key
		.replace(/_(PATH|DIR|DIRECTORY|LOCATION|FOLDER|ROOT|URL|URI|HOST|API_KEY|APIKEY|TOKEN|KEY)$/, '')
		.toLowerCase()
		.replaceAll('_', ' ');
}
const titleCase = (text: string) => text.replace(/\b\w/g, (letter) => letter.toUpperCase());

export function questionLabel(question: InstallQuestion): string {
	const words = subject(question.key);
	switch (question.kind) {
		case 'folder':
			return m.install_question_folder({ what: FOLDER_WORDS[words]?.() ?? words });
		case 'email':
			return m.install_question_email();
		case 'url':
			return m.install_question_url({ app: titleCase(words) });
		case 'secret':
			return words === 'token' ? m.install_question_token() : m.install_question_secret({ app: titleCase(words) });
		case 'port':
			return m.install_question_port();
		case 'keep':
			return m.install_question_keep();
		case 'terms':
			return m.install_question_terms();
		default:
			return titleCase(question.key.toLowerCase().replaceAll('_', ' '));
	}
}

export function questionHelp(question: InstallQuestion): string {
	switch (question.kind) {
		case 'folder':
			return m.install_question_folder_hint();
		case 'secret':
			return m.install_question_secret_hint();
		case 'port':
			return m.install_question_port_hint();
		case 'keep':
			return m.install_question_keep_hint({ example: question.hint ?? '/app/data' });
		case 'terms':
			return m.install_question_terms_hint();
		default:
			return question.hint ? m.install_question_example({ example: question.hint }) : '';
	}
}

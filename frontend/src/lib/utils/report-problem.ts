// Builds a prefilled GitHub issue for Nestor: the person reviews it on GitHub before anything is sent.

export const NESTOR_REPOSITORY = 'https://github.com/GRENECHE-Matheo/nestor';

export type ReportKind = 'bug' | 'idea';

export type ProblemReport = {
	kind: ReportKind;
	title: string;
	details: string;
	steps?: string;
	technicalInfo?: string;
};

// A browser accepts long addresses, but GitHub refuses very long ones: keep the text well under that.
const MAX_FIELD_LENGTH = 3000;

function clip(text: string): string {
	const trimmed = text.trim();
	return trimmed.length > MAX_FIELD_LENGTH ? `${trimmed.slice(0, MAX_FIELD_LENGTH)}…` : trimmed;
}

/** Version, page and browser: nothing about the account, the server address or the containers. */
export function technicalInfo(version: string | undefined): string {
	const lines = [
		`Nestor : ${version || 'inconnue'}`,
		`Page : ${location.pathname}`,
		`Navigateur : ${navigator.userAgent}`,
		`Langue : ${navigator.language}`,
		`Écran : ${screen.width}×${screen.height} (fenêtre ${innerWidth}×${innerHeight})`
	];
	return lines.join('\n');
}

export function issueUrl(report: ProblemReport): string {
	const url = new URL(`${NESTOR_REPOSITORY}/issues/new`);
	url.searchParams.set('template', report.kind === 'bug' ? 'bug.yml' : 'idee.yml');
	url.searchParams.set('title', clip(report.title));
	url.searchParams.set(report.kind === 'bug' ? 'description' : 'idee', clip(report.details));
	if (report.kind === 'bug' && report.steps?.trim()) url.searchParams.set('steps', clip(report.steps));
	if (report.technicalInfo) url.searchParams.set('environment', report.technicalInfo);
	return url.toString();
}

/** The same report as plain text, for people who prefer to paste it somewhere else. */
export function reportText(report: ProblemReport): string {
	const parts = [report.title.trim(), '', report.details.trim()];
	if (report.kind === 'bug' && report.steps?.trim()) parts.push('', report.steps.trim());
	if (report.technicalInfo) parts.push('', report.technicalInfo);
	return parts.join('\n');
}

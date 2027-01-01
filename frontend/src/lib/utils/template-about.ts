import { getLocale } from '#lib/paraglide/runtime.js';
import type { Template } from '#lib/types/template.js';

/** What an app does: in plain words when Nestor knows it, else as its catalogue describes it. */
export function templateAbout(template: Template): string {
	const about = template.metadata?.about;
	return about?.[getLocale()] ?? about?.['en'] ?? template.description;
}

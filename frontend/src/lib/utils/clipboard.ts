// Copies text to the clipboard, also when Nestor is opened over plain HTTP on the local network.

import { tryCatch } from '#lib/utils/try-catch.js';

/**
 * Browsers only give the clipboard API to HTTPS pages (and localhost), and may refuse it even there. A copy made by a
 * click then still works through a selected, hidden text field: it is put next to the focused element so an open dialog
 * keeps the focus.
 */
export async function copyText(text: string): Promise<void> {
	if (window.isSecureContext && navigator.clipboard) {
		const { error } = await tryCatch(navigator.clipboard.writeText(text));
		if (!error) return;
	}
	const field = document.createElement('textarea');
	field.value = text;
	field.readOnly = true;
	field.setAttribute('aria-hidden', 'true');
	Object.assign(field.style, { position: 'fixed', top: '0', left: '0', opacity: '0', pointerEvents: 'none' });
	const focused = document.activeElement instanceof HTMLElement ? document.activeElement : null;
	(focused?.closest('[role="dialog"], [role="alertdialog"]') ?? document.body).append(field);
	field.select();
	try {
		if (!document.execCommand('copy')) throw new Error('copy refused');
	} finally {
		field.remove();
		focused?.focus({ preventScroll: true });
	}
}

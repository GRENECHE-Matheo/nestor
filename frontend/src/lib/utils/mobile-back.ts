const OVERLAY_STATE_KEY = '__nestorOverlayId';

const OVERLAY_SELECTOR = [
	'[data-slot="dialog-content"][data-state="open"]',
	'[data-slot="drawer-content"][data-state="open"]',
	'[data-slot="sheet-content"][data-state="open"]',
	'[data-slot="alert-dialog-content"][data-state="open"]',
	'[data-slot="dropdown-menu-content"][data-state="open"]',
	'[data-slot="popover-content"][data-state="open"]',
	'[data-slot="context-menu-content"][data-state="open"]',
	'[data-slot="select-content"][data-state="open"]'
].join(', ');

interface OverlayEntry {
	id: number;
	url: string;
}

function getOpenOverlays(): HTMLElement[] {
	return Array.from(document.querySelectorAll<HTMLElement>(OVERLAY_SELECTOR));
}

function getTopOverlay(overlays: HTMLElement[]): HTMLElement | null {
	let best = overlays.at(-1);
	if (!best) return null;
	let bestZ = Number.parseInt(window.getComputedStyle(best).zIndex, 10) || 0;
	for (const el of overlays) {
		const z = Number.parseInt(window.getComputedStyle(el).zIndex, 10) || 0;
		if (z >= bestZ) {
			best = el;
			bestZ = z;
		}
	}
	return best;
}

function currentOverlayId(): number | null {
	const state = window.history.state as Record<string, unknown> | null;
	const id = state?.[OVERLAY_STATE_KEY];
	return typeof id === 'number' ? id : null;
}

/**
 * Intercepts mobile browser/hardware Back presses so they dismiss the topmost open
 * dialog, drawer, sheet, menu, or popover instead of navigating to the previous page.
 */
export function installMobileBackHandler(): () => void {
	let seq = 0;
	let ignorePopCount = 0;
	let skipCleanupPop = 0;
	let navInProgress = false;
	let navTimer: number | null = null;
	const stack: OverlayEntry[] = [];

	function handleOverlayLinkClick(event: MouseEvent) {
		const target = event.target as HTMLElement | null;
		const link = target?.closest<HTMLAnchorElement>('a[href]');
		if (link && (!link.target || link.target === '_self') && link.closest(OVERLAY_SELECTOR) && stack.length > 0) {
			navInProgress = true;
			if (navTimer !== null) window.clearTimeout(navTimer);
			navTimer = window.setTimeout(() => {
				navInProgress = false;
				navTimer = null;
			}, 1000);
		}
	}

	function pushEntry() {
		const id = ++seq;
		const url = window.location.href;
		const base = (window.history.state as Record<string, unknown> | null) ?? {};
		window.history.pushState({ ...base, [OVERLAY_STATE_KEY]: id }, '');
		stack.push({ id, url });
	}

	function syncOverlays() {
		const openCount = getOpenOverlays().length;

		if (openCount > stack.length) {
			while (stack.length < openCount) {
				pushEntry();
			}
			return;
		}

		while (stack.length > openCount) {
			const popped = stack.pop();
			if (!popped) break;

			if (skipCleanupPop > 0) {
				skipCleanupPop--;
				continue;
			}

			// Never undo navigation when the overlay closed because the user tapped a link inside it.
			if (navInProgress || window.location.href !== popped.url) {
				stack.length = 0;
				return;
			}

			if (currentOverlayId() === popped.id) {
				ignorePopCount++;
				window.history.back();
			}
		}
	}

	function handlePopState(event: PopStateEvent) {
		if (ignorePopCount > 0) {
			ignorePopCount--;
			event.stopImmediatePropagation();
			return;
		}

		if (stack.length === 0) {
			return;
		}

		const top = getTopOverlay(getOpenOverlays());
		if (!top) {
			stack.length = 0;
			return;
		}

		event.stopImmediatePropagation();
		stack.pop();
		skipCleanupPop++;

		const escapeEvent = new KeyboardEvent('keydown', {
			key: 'Escape',
			code: 'Escape',
			bubbles: true,
			cancelable: true
		});
		top.dispatchEvent(escapeEvent);

		// If the popup was non-dismissible (Escape ignored), restore its stack entry so Back stays trapped safely.
		window.setTimeout(() => {
			if (skipCleanupPop > 0 && getOpenOverlays().includes(top)) {
				skipCleanupPop--;
				pushEntry();
			}
		}, 120);
	}

	window.addEventListener('popstate', handlePopState, true);
	document.addEventListener('click', handleOverlayLinkClick, true);

	const observer = new MutationObserver(() => {
		syncOverlays();
	});
	observer.observe(document.body, {
		childList: true,
		subtree: true,
		attributes: true,
		attributeFilter: ['data-state']
	});

	syncOverlays();

	return () => {
		observer.disconnect();
		if (navTimer !== null) window.clearTimeout(navTimer);
		document.removeEventListener('click', handleOverlayLinkClick, true);
		window.removeEventListener('popstate', handlePopState, true);
	};
}

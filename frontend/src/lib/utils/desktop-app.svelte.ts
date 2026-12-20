// What the Nestor desktop app tells the page it shows (window.nestorBureau, set by desktop/src-tauri/src/maj.rs and
// liaison.rs): a newer version of the app is ready and which of the app's own pages installs it; whether this PC is
// linked to « Mes PC » and which page links it. In a browser there is nothing.

import { compareVersions } from './release-notes.js';

type DesktopInfo = {
	/** The version of the app itself. */
	versionAppli?: string;
	majPrete?: string | null;
	/** The app's own page that updates it: it restarts on the version ready, or downloads it in front of the user. */
	installer?: string;
	assistant?: string;
	appli?: string;
	pc?: { relie?: boolean; id?: string | null; relier?: string; wol?: string };
};

declare global {
	interface Window {
		nestorBureau?: DesktopInfo;
	}
}

// Only the desktop app's local page may be opened from here (Windows, then Linux).
const LOCAL_PAGES = ['http://tauri.localhost/', 'tauri://localhost/'];

class DesktopApp {
	update = $state<{ version: string; url: string } | null>(null);
	/** The app's version, and its page that updates it, when the page is shown by the desktop app. */
	version = $state<string | null>(null);
	assistantUrl = $state<string | null>(null);
	appPanel = $state<string | null>(null);
	updateUrl = $state<string | null>(null);
	/** This PC, when the page is shown by the desktop app: whether it is linked, and the page that links it. */
	pc = $state<{ linked: boolean; id?: string; linkUrl: string; wolUrl?: string } | null>(null);

	constructor() {
		if (typeof window === 'undefined') return;
		const read = () => {
			const { versionAppli, majPrete, installer, assistant, appli, pc } = window.nestorBureau ?? {};
			this.appPanel = appli && LOCAL_PAGES.some((p) => appli === p + 'index.html?appli=ouvrir') ? appli : null;
			const local = (url?: string) => !!url && LOCAL_PAGES.some((page) => url.startsWith(page));
			this.update = majPrete && installer && local(installer) ? { version: majPrete, url: installer } : null;
			this.assistantUrl =
				assistant && LOCAL_PAGES.some((page) => assistant === page + 'index.html?assistant=1') ? assistant : null;
			this.version = versionAppli ?? null;
			this.updateUrl = installer && local(installer) ? installer : null;
			this.pc =
				pc && pc.relier && local(pc.relier)
					? {
							linked: pc.relie === true,
							id: pc.id ?? undefined,
							linkUrl: pc.relier,
							wolUrl: pc.wol && local(pc.wol) ? pc.wol : undefined
						}
					: null;
		};
		read();
		window.addEventListener('nestor-bureau', read);
	}
}

export const desktopApp = new DesktopApp();

/**
 * The page that updates the desktop app, when this page is shown by it and the app is behind the server (or has its
 * next version ready); null in a browser or when the app is up to date.
 */
export function desktopAppUpdateUrl(serverVersion: string): string | null {
	if (desktopApp.update) return desktopApp.update.url;
	if (!desktopApp.updateUrl || !desktopApp.version) return null;
	return compareVersions(desktopApp.version, serverVersion) < 0 ? desktopApp.updateUrl : null;
}

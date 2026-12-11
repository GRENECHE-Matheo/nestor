// What the Nestor desktop app tells the page it shows (window.nestorBureau, set by desktop/src-tauri/src/maj.rs and
// liaison.rs): a newer version of the app is ready and which of the app's own pages installs it; whether this PC is
// linked to « Mes PC » and which page links it. In a browser there is nothing.

type DesktopInfo = {
	majPrete?: string;
	installer?: string;
	pc?: { relie?: boolean; id?: string | null; relier?: string };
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
	/** This PC, when the page is shown by the desktop app: whether it is linked, and the page that links it. */
	pc = $state<{ linked: boolean; id?: string; linkUrl: string } | null>(null);

	constructor() {
		if (typeof window === 'undefined') return;
		const read = () => {
			const { majPrete, installer, pc } = window.nestorBureau ?? {};
			const local = (url?: string) => !!url && LOCAL_PAGES.some((page) => url.startsWith(page));
			this.update = majPrete && installer && local(installer) ? { version: majPrete, url: installer } : null;
			this.pc =
				pc && pc.relier && local(pc.relier) ? { linked: pc.relie === true, id: pc.id ?? undefined, linkUrl: pc.relier } : null;
		};
		read();
		window.addEventListener('nestor-bureau', read);
	}
}

export const desktopApp = new DesktopApp();

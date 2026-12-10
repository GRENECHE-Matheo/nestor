// What the Nestor desktop app tells the page it shows (window.nestorBureau, set by desktop/src-tauri/src/maj.rs): a
// newer version of the app is ready, and which of the app's own pages installs it. In a browser there is nothing.

type DesktopInfo = { majPrete?: string; installer?: string };

declare global {
	interface Window {
		nestorBureau?: DesktopInfo;
	}
}

// Only the desktop app's local page may be opened from here (Windows, then Linux).
const LOCAL_PAGES = ['http://tauri.localhost/', 'tauri://localhost/'];

class DesktopApp {
	update = $state<{ version: string; url: string } | null>(null);

	constructor() {
		if (typeof window === 'undefined') return;
		const read = () => {
			const { majPrete, installer } = window.nestorBureau ?? {};
			this.update =
				majPrete && installer && LOCAL_PAGES.some((page) => installer.startsWith(page))
					? { version: majPrete, url: installer }
					: null;
		};
		read();
		window.addEventListener('nestor-bureau', read);
	}
}

export const desktopApp = new DesktopApp();

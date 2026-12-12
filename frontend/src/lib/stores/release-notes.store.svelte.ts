/** Whether the release history window is open; it is mounted once, in the app layout. */
class ReleaseNotesView {
	history = $state(false);
	/** Whether the "what's new" window is showing or about to: the welcome assistant waits for it. */
	whatsNew = $state(false);
}

export const releaseNotesView = new ReleaseNotesView();

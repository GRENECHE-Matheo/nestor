/** Whether the release history window is open; it is mounted once, in the app layout. */
class ReleaseNotesView {
	history = $state(false);
}

export const releaseNotesView = new ReleaseNotesView();

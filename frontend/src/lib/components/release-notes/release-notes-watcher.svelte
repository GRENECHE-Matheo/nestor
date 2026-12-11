<script lang="ts">
	import { useQueryClient } from '@tanstack/svelte-query';

	import { queryKeys } from '#lib/query/query-keys.js';
	import versionService from '#lib/services/version-service.js';
	import { releaseNotesView } from '#lib/stores/release-notes.store.svelte.js';
	import userStore from '#lib/stores/user-store.svelte.js';
	import type { ReleaseNote } from '#lib/types/version.js';
	import { compareVersions, isReleaseVersion, releasesSince } from '#lib/utils/release-notes.js';
	import { saveUserPreferences } from '#lib/utils/user-preferences.js';

	import ReleaseNotesDialog from './release-notes-dialog.svelte';
	import WhatsNewDialog from './whats-new-dialog.svelte';

	let { version }: { version: string | undefined } = $props();

	const queryClient = useQueryClient();
	const current = $derived(version?.trim().replace(/^v/, ''));

	let whatsNewOpen = $state(false);
	// The notes of a new version are being fetched: the welcome assistant waits for them too.
	let checking = $state(false);
	$effect(() => {
		releaseNotesView.whatsNew = checking || whatsNewOpen;
	});
	let news = $state<ReleaseNote[]>([]);
	let previous = $state<string>();
	// Checked once per version and visit; the version the user saw is saved as soon as it is known.
	let checkedVersion = '';

	$effect(() => {
		const user = userStore.current;
		if (!user || !isReleaseVersion(current) || checkedVersion === current) return;
		checkedVersion = current;
		const lastSeen = user.preferences?.lastSeenVersion;
		if (!isReleaseVersion(lastSeen)) {
			// First visit: nothing to announce yet.
			void saveUserPreferences({ lastSeenVersion: current });
			return;
		}
		if (compareVersions(current, lastSeen) <= 0) return;
		void saveUserPreferences({ lastSeenVersion: current });
		if (user.preferences?.showWhatsNew === false) return;
		checking = true;
		releaseNotesView.whatsNew = true;
		void queryClient
			.fetchQuery({ queryKey: queryKeys.releaseNotes, queryFn: () => versionService.getReleaseNotes(), staleTime: 5 * 60_000 })
			.then((releases) => {
				news = releasesSince(releases, lastSeen, current);
				previous = lastSeen;
				whatsNewOpen = news.length > 0;
			})
			.catch(() => {
				// No notes reachable: the update simply goes unannounced.
			})
			.finally(() => {
				checking = false;
			});
	});
</script>

{#if current}
	<WhatsNewDialog
		bind:open={whatsNewOpen}
		releases={news}
		version={current}
		{previous}
		onShowHistory={() => {
			whatsNewOpen = false;
			releaseNotesView.history = true;
		}}
	/>
{/if}
<ReleaseNotesDialog bind:open={releaseNotesView.history} />

<script lang="ts">
	import { DownloadIcon } from '#lib/icons/index.js';
	import { m } from '#lib/paraglide/messages.js';
	import { desktopApp } from '#lib/utils/desktop-app.svelte.js';

	// Only in the desktop app, once a newer version of it is ready: one click and the app restarts on it.
</script>

{#if desktopApp.update}
	{@const update = desktopApp.update}
	<button
		type="button"
		title={m.desktop_update_hint({ version: update.version })}
		onclick={() => (window.location.href = update.url)}
		class="inline-flex h-8 items-center gap-2 rounded-full bg-primary px-3.5 text-sm font-medium text-primary-foreground transition-colors hover:bg-primary/90 focus-visible:ring-2 focus-visible:ring-ring focus-visible:outline-hidden"
	>
		<DownloadIcon class="size-4 shrink-0" aria-hidden="true" />
		{m.desktop_update_button()}
	</button>
{/if}

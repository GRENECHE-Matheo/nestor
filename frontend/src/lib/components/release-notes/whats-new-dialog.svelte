<script lang="ts">
	import { mode } from 'mode-watcher';

	import { Button } from '#lib/components/ui/button/index.js';
	import * as Dialog from '#lib/components/ui/dialog/index.js';
	import { DownloadIcon, HistoryIcon } from '#lib/icons/index.js';
	import { m } from '#lib/paraglide/messages.js';
	import type { ReleaseNote } from '#lib/types/version.js';
	import { logoBranding } from '#lib/utils/branding.js';
	import { desktopAppUpdateUrl } from '#lib/utils/desktop-app.svelte.js';
	import { getApplicationLogo } from '#lib/utils/docker.js';
	import { releaseDate } from '#lib/utils/release-notes.js';
	import { resolveLogoColor } from '#lib/utils/theme.svelte.js';

	import ReleaseNoteItems from './release-note-items.svelte';

	let {
		open = $bindable(false),
		releases,
		version,
		previous,
		onShowHistory
	}: {
		open?: boolean;
		/** The releases installed since the user's last visit, newest first. */
		releases: ReleaseNote[];
		version: string;
		previous?: string;
		onShowHistory: () => void;
	} = $props();

	let content = $state<HTMLElement | null>(null);
	const logoColor = $derived(resolveLogoColor(mode.current === 'dark'));
	const logo = $derived(getApplicationLogo(false, logoColor, logoColor, { animated: true, ...logoBranding() }));
	// The server is up to date once this window shows; the app of this PC may still be behind it.
	const appUpdateUrl = $derived(desktopAppUpdateUrl(version));
</script>

<Dialog.Root bind:open>
	<Dialog.Content
		bind:ref={content}
		class="sm:max-w-xl"
		onOpenAutoFocus={(event) => {
			// Nothing to do here but read: no button takes the focus, nor the Enter of someone who was typing.
			event.preventDefault();
			content?.focus();
		}}
	>
		<Dialog.Header>
			<div class="flex items-center gap-4">
				<img src={logo} alt="" class="size-14 shrink-0" />
				<div class="flex flex-col gap-1 text-left">
					<Dialog.Title>{m.whats_new_title({ version })}</Dialog.Title>
					<Dialog.Description>
						{previous ? m.whats_new_since({ version: previous }) : m.whats_new_subtitle()}
					</Dialog.Description>
				</div>
			</div>
		</Dialog.Header>

		<div class="flex max-h-96 flex-col gap-6 overflow-y-auto pr-1">
			{#each releases as release (release.version)}
				<div class="flex flex-col gap-3">
					{#if releases.length > 1}
						<p class="text-xs font-medium tracking-wide text-muted-foreground uppercase">
							{m.release_version({ version: release.version })} · {releaseDate(release)}
						</p>
					{/if}
					<ReleaseNoteItems items={release.items} />
				</div>
			{/each}
		</div>

		<Dialog.Footer>
			<Button variant="ghost" class="sm:mr-auto sm:-ml-2" onclick={onShowHistory}
				><HistoryIcon class="size-4" />{m.release_notes_all()}</Button
			>
			{#if appUpdateUrl}
				<Button variant="outline" onclick={() => (open = false)}>{m.whats_new_later()}</Button>
				<Button title={m.whats_new_update_app_hint()} onclick={() => (window.location.href = appUpdateUrl)}>
					<DownloadIcon class="size-4" />{m.whats_new_update_app()}
				</Button>
			{:else}
				<Button onclick={() => (open = false)}>{m.whats_new_ok()}</Button>
			{/if}
		</Dialog.Footer>
	</Dialog.Content>
</Dialog.Root>

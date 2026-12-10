<script lang="ts">
	import { createQuery } from '@tanstack/svelte-query';

	import * as Dialog from '#lib/components/ui/dialog/index.js';
	import { Skeleton } from '#lib/components/ui/skeleton/index.js';
	import { ExternalLinkIcon } from '#lib/icons/index.js';
	import { m } from '#lib/paraglide/messages.js';
	import { queryKeys } from '#lib/query/query-keys.js';
	import versionService from '#lib/services/version-service.js';
	import { releaseDate, releasesByMonth } from '#lib/utils/release-notes.js';

	import ReleaseNoteItems from './release-note-items.svelte';

	let { open = $bindable(false) }: { open?: boolean } = $props();

	const notesQuery = createQuery(() => ({
		queryKey: queryKeys.releaseNotes,
		queryFn: () => versionService.getReleaseNotes(),
		enabled: open,
		staleTime: 5 * 60_000
	}));
	const releases = $derived(notesQuery.data ?? []);
	const months = $derived(releasesByMonth(releases));

	let chosen = $state<string | null>(null);
	const selected = $derived(releases.find((release) => release.version === chosen) ?? releases[0]);
</script>

<Dialog.Root bind:open>
	<Dialog.Content class="sm:max-w-4xl">
		<Dialog.Header>
			<Dialog.Title>{m.release_notes_title()}</Dialog.Title>
		</Dialog.Header>

		{#if notesQuery.isPending}
			<Skeleton class="h-72 w-full" />
		{:else if notesQuery.isError}
			<p class="text-sm text-muted-foreground">{m.release_notes_unavailable()}</p>
		{:else if !selected}
			<p class="text-sm text-muted-foreground">{m.release_notes_empty()}</p>
		{:else}
			<div class="flex flex-col gap-6 md:flex-row">
				<nav
					class="flex shrink-0 gap-4 overflow-x-auto md:max-h-96 md:w-52 md:flex-col md:overflow-y-auto"
					aria-label={m.release_notes_title()}
				>
					{#each months as group (group.month)}
						<div class="flex shrink-0 flex-col gap-1">
							<span class="px-3 text-xs font-medium text-muted-foreground first-letter:uppercase">{group.month}</span>
							<div class="flex gap-1 md:flex-col">
								{#each group.releases as release (release.version)}
									<button
										type="button"
										class="rounded-lg px-3 py-1.5 text-left text-sm whitespace-nowrap tabular-nums transition-colors {release.version ===
										selected.version
											? 'bg-primary/15 font-semibold text-primary'
											: 'text-foreground/80 hover:bg-muted'}"
										aria-current={release.version === selected.version}
										onclick={() => (chosen = release.version)}
									>
										{release.version}
									</button>
								{/each}
							</div>
						</div>
					{/each}
				</nav>

				<article class="flex min-w-0 flex-1 flex-col gap-5 md:max-h-96 md:overflow-y-auto md:border-l md:pl-6">
					<header class="flex flex-wrap items-baseline justify-between gap-2">
						<div class="flex items-baseline gap-3">
							<h3 class="text-lg font-semibold">{m.release_version({ version: selected.version })}</h3>
							<span class="text-sm text-muted-foreground">{releaseDate(selected)}</span>
						</div>
						{#if selected.url}
							<a
								href={selected.url}
								target="_blank"
								rel="noopener noreferrer"
								class="flex items-center gap-1 text-xs text-muted-foreground transition-colors hover:text-primary"
							>
								<ExternalLinkIcon class="size-3.5" />{m.release_notes_github()}
							</a>
						{/if}
					</header>
					<ReleaseNoteItems items={selected.items} />
				</article>
			</div>
		{/if}
	</Dialog.Content>
</Dialog.Root>

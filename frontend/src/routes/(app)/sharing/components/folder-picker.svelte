<script lang="ts">
	import { Button } from '#lib/components/ui/button/index.js';
	import { Skeleton } from '#lib/components/ui/skeleton/index.js';
	import { ArrowLeftIcon, ArrowRightIcon, FolderOpenIcon } from '#lib/icons/index.js';
	import { m } from '#lib/paraglide/messages.js';
	import type { ServerFolder, ServerFolders } from '#lib/types/file-sharing.js';
	import { extractApiErrorMessage } from '#lib/utils/api.js';
	import { prettyName } from '#lib/utils/home-board.svelte.js';

	/** Finds a folder of the server: those the apps use first, then all the others, one level at a time. */
	let {
		data,
		error,
		inside,
		onEnter,
		onUp,
		onChoose,
		onRetry
	}: {
		data?: ServerFolders;
		error: Error | null;
		/** The folder being looked at; none at the start. */
		inside?: ServerFolder;
		onEnter: (folder: ServerFolder) => void;
		onUp: () => void;
		onChoose: (folder: ServerFolder) => void;
		onRetry: () => void;
	} = $props();

	const nameOf = (path: string) => path.split('/').at(-1) || path;
	const refusal = $derived.by(() => {
		if (data?.refused === 'system') return m.sharing_refused_system();
		return data?.refused === 'settings' ? m.sharing_refused_settings() : '';
	});
	const made = $derived((data?.suggested ?? []).filter((folder) => !folder.path.startsWith('/')));
	const fromApps = $derived((data?.suggested ?? []).filter((folder) => folder.path.startsWith('/')));
</script>

{#snippet row(folder: ServerFolder, text: string | undefined, onClick: () => void, enters: boolean)}
	<li>
		<button
			type="button"
			onclick={onClick}
			class="flex min-h-12 w-full items-center gap-3 px-3 py-2 text-left transition-colors outline-none hover:bg-accent/40 focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-inset"
		>
			<FolderOpenIcon class="size-5 shrink-0 text-primary-text" />
			<span class="grid min-w-0 flex-1">
				<span class="truncate text-sm font-medium">{nameOf(folder.path)}</span>
				{#if text}<span class="truncate text-xs text-muted-foreground">{text}</span>{/if}
			</span>
			{#if enters}<ArrowRightIcon class="size-4 shrink-0 text-muted-foreground" />{/if}
		</button>
	</li>
{/snippet}

{#snippet group(title: string, folders: ServerFolder[])}
	{#if folders.length > 0}
		<section class="flex flex-col gap-2">
			<h3 class="text-sm font-medium">{title}</h3>
			<ul class="divide-y overflow-hidden rounded-xl border">
				{#each folders as folder (folder.path)}
					{@render row(
						folder,
						folder.usedBy?.length ? `${folder.usedBy.map((app) => prettyName(app)).join(', ')} · ${folder.path}` : undefined,
						() => onChoose(folder),
						false
					)}
				{/each}
			</ul>
		</section>
	{/if}
{/snippet}

<div class="flex min-h-72 flex-col gap-5 py-4">
	{#if inside}
		<div class="flex flex-col gap-3 rounded-xl border p-3">
			<div class="flex items-center gap-2">
				<Button variant="ghost" size="icon" class="size-9 shrink-0" aria-label={m.sharing_folder_up()} onclick={onUp}>
					<ArrowLeftIcon class="size-4" />
				</Button>
				<span class="min-w-0 flex-1 font-mono text-sm break-all">{inside.path}</span>
			</div>
			{#if refusal}
				<p class="text-sm text-muted-foreground">{refusal}</p>
			{:else if data}
				<Button class="mobile-layout:h-11" onclick={() => onChoose(inside)}>{m.sharing_choose_this()}</Button>
			{/if}
		</div>
	{/if}

	{#if error}
		<div class="flex flex-wrap items-center gap-3 rounded-xl border p-3 text-sm" role="alert">
			<span class="min-w-0 flex-1">{m.sharing_folders_unavailable()} {extractApiErrorMessage(error)}</span>
			<Button size="sm" variant="outline" onclick={onRetry}>{m.common_retry()}</Button>
		</div>
	{:else if !data}
		<Skeleton class="h-52 w-full" />
	{:else}
		{@render group(m.sharing_folders_before(), made)}
		{@render group(m.sharing_folders_apps(), fromApps)}
		<section class="flex flex-col gap-2">
			{#if !inside}<h3 class="text-sm font-medium">{m.sharing_folders_all()}</h3>{/if}
			{#if data.folders.length > 0}
				<ul class="divide-y overflow-hidden rounded-xl border">
					{#each data.folders as folder (folder.path)}
						{@render row(folder, folder.usedBy?.map((app) => prettyName(app)).join(', '), () => onEnter(folder), true)}
					{/each}
				</ul>
			{:else}
				<p class="text-sm text-muted-foreground">{m.sharing_folders_none()}</p>
			{/if}
			{#if data.truncated}
				<p class="text-xs text-muted-foreground">{m.sharing_folders_more({ count: data.folders.length })}</p>
			{/if}
		</section>
	{/if}
</div>

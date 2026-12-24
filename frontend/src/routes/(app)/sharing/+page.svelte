<script lang="ts">
	import { createQuery, useQueryClient } from '@tanstack/svelte-query';
	import { toast } from 'svelte-sonner';

	import { openConfirmDialog } from '#lib/components/confirm-dialog/index.js';
	import Nestor from '#lib/components/nestor/nestor.svelte';
	import { Button } from '#lib/components/ui/button/index.js';
	import { Skeleton } from '#lib/components/ui/skeleton/index.js';
	import { AddIcon, PauseIcon } from '#lib/icons/index.js';
	import { m } from '#lib/paraglide/messages.js';
	import { fileSharingQuery } from '#lib/query/file-sharing.js';
	import { queryKeys } from '#lib/query/query-keys.js';
	import { APIError } from '#lib/services/api-service.js';
	import { fileSharingService } from '#lib/services/file-sharing-service.js';
	import type { FileShare, FileSharing, FileSharingChange } from '#lib/types/file-sharing.js';
	import { extractApiErrorMessage } from '#lib/utils/api.js';
	import { tryCatch } from '#lib/utils/try-catch.js';

	import Offer from './components/offer.svelte';
	import Opening from './components/opening.svelte';
	import People from './components/people.svelte';
	import ShareDialog from './components/share-dialog.svelte';
	import ShareRow from './components/share-row.svelte';
	import StateNotice from './components/state-notice.svelte';

	const queryClient = useQueryClient();
	const query = createQuery(() => fileSharingQuery());
	const sharing = $derived(query.data);

	let busy = $state(false);
	let open = $state(false);
	let edited = $state<FileShare>();
	const locked = $derived(busy || sharing?.state === 'starting');

	/** Does what was asked, and tells in plain words what went wrong. */
	async function run(action: () => Promise<FileSharing>): Promise<string> {
		busy = true;
		await queryClient.cancelQueries({ queryKey: queryKeys.fileSharing.all });
		const { data, error } = await tryCatch(action());
		busy = false;
		if (!error) {
			queryClient.setQueryData(queryKeys.fileSharing.all, data);
			return '';
		}
		void query.refetch();
		const status = error instanceof APIError ? error.status : undefined;
		if (status === 409) return m.sharing_changed_meanwhile();
		return status === 404 ? m.sharing_folder_missing() : extractApiErrorMessage(error);
	}

	const save = (change: FileSharingChange) => run(() => fileSharingService.save(change));
	const start = () => toggle(() => fileSharingService.start());

	async function toggle(action: () => Promise<FileSharing>) {
		const problem = await run(action);
		if (problem) toast.error(m.common_action_failed(), { description: problem });
	}

	function show(share?: FileShare) {
		edited = share;
		open = true;
	}

	const pause = () =>
		openConfirmDialog({
			title: m.sharing_pause_title(),
			message: m.sharing_pause_text(),
			confirm: { label: m.sharing_pause(), button: 'stop', action: () => toggle(() => fileSharingService.stop()) }
		});
</script>

<div class="mx-auto flex w-full max-w-4xl flex-col gap-6 mobile-layout:gap-4">
	<header class="flex flex-wrap items-end justify-between gap-4">
		<div class="min-w-0 flex-1 basis-72">
			<h1 class="text-2xl font-semibold tracking-tight md:text-3xl mobile-layout:hidden">{m.sharing_title()}</h1>
			<p class="mt-1 text-sm text-muted-foreground">{m.sharing_subtitle()}</p>
		</div>
		{#if sharing && sharing.shares.length > 0}
			<Button class="mobile-layout:h-11 mobile-layout:w-full" disabled={locked} onclick={() => show()}>
				<AddIcon class="size-4" />{m.sharing_add()}
			</Button>
		{/if}
	</header>

	{#if query.isPending}
		<Skeleton class="h-40 w-full" />
		<Skeleton class="h-56 w-full" />
	{:else if !sharing}
		<div class="flex flex-col items-center gap-3 rounded-2xl border p-8 text-center" role="alert">
			<Nestor pose="oops" size={96} />
			<p class="font-medium">{m.sharing_unavailable()}</p>
			<p class="text-sm text-muted-foreground">{extractApiErrorMessage(query.error)}</p>
			<Button variant="outline" onclick={() => query.refetch()}>{m.common_retry()}</Button>
		</div>
	{:else if sharing.shares.length === 0}
		{#if sharing.state === 'failed'}
			<StateNotice {sharing} {busy} onStart={start} />
		{/if}
		<Offer busy={locked} onStart={() => show()} />
	{:else}
		{#if sharing.state !== 'on'}
			<StateNotice {sharing} {busy} onStart={start} />
		{/if}
		<section class="flex flex-col gap-3" aria-labelledby="sharing-folders">
			<h2 id="sharing-folders" class="font-semibold">{m.sharing_folders()}</h2>
			<ul class="divide-y overflow-hidden rounded-2xl border bg-card mobile-layout:rounded-3xl mobile-layout:border-0">
				{#each sharing.shares as share (share.name)}
					<li><ShareRow {share} disabled={locked} onOpen={() => show(share)} /></li>
				{/each}
			</ul>
		</section>
		<Opening port={sharing.port} />
	{/if}

	{#if sharing && sharing.people.length > 0}
		<People {sharing} {locked} {save} />
	{/if}

	{#if sharing?.state === 'on'}
		<Button variant="ghost" class="self-center" disabled={locked} onclick={pause}>
			<PauseIcon class="size-4" />{m.sharing_pause()}
		</Button>
	{/if}
</div>

{#if sharing && open}
	<ShareDialog bind:open {sharing} share={edited} {save} />
{/if}

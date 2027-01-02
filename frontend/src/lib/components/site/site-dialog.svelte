<script lang="ts">
	import { page } from '$app/state';
	import { createMutation, createQuery, useQueryClient } from '@tanstack/svelte-query';
	import { onDestroy, untrack } from 'svelte';

	import { installContext, installErrorReason } from '#lib/components/install/install.js';
	import JobLog from '#lib/components/install/job-log.svelte';
	import Nestor from '#lib/components/nestor/nestor.svelte';
	import { Button, buttonVariants } from '#lib/components/ui/button/index.js';
	import { CopyButton } from '#lib/components/ui/copy-button/index.js';
	import { Input } from '#lib/components/ui/input/index.js';
	import { Label } from '#lib/components/ui/label/index.js';
	import { Progress } from '#lib/components/ui/progress/index.js';
	import * as ResponsiveDialog from '#lib/components/ui/responsive-dialog/index.js';
	import { ExternalLinkIcon, GlobeIcon, HomeIcon, UploadIcon } from '#lib/icons/index.js';
	import { m } from '#lib/paraglide/messages.js';
	import { containerInventoryQuery } from '#lib/query/containers.js';
	import { installsQuery, jobEnded } from '#lib/query/installs.js';
	import { appReferencesQuery } from '#lib/query/projects.js';
	import { queryKeys } from '#lib/query/query-keys.js';
	import { installService } from '#lib/services/install-service.js';
	import { uploadService } from '#lib/services/upload-service.js';
	import { LOCAL_DOCKER_ENVIRONMENT_ID } from '#lib/stores/environment.store.svelte.js';
	import { appOrigin } from '#lib/stores/private-address.svelte.js';
	import type { InstallJob } from '#lib/types/install.js';
	import type { ChunkedUploadProgress } from '#lib/types/ui/upload.js';
	import { extractApiErrorMessage } from '#lib/utils/api.js';
	import { bytes } from '#lib/utils/formatting.js';
	import { slugify } from '#lib/utils/home-board.svelte.js';

	import {
		canChangeSites,
		chosenSite,
		dragsFiles,
		droppedSite,
		obstacleText,
		packSite,
		proposedName,
		shownSites,
		SiteRefused,
		type DroppedSite,
		type ShownSite
	} from './site.js';

	let {
		open = $bindable(false),
		dropped,
		target,
		started
	}: {
		open?: boolean;
		/** What was dropped on the page; missing while the person chooses it in this window. */
		dropped?: DroppedSite;
		/** The website that gets a new version. */
		target?: ShownSite;
		/** A change that was started before, to see how it goes. */
		started?: InstallJob;
	} = $props();

	const env = LOCAL_DOCKER_ENVIRONMENT_ID;
	const KIND = 'site-archive';
	const client = useQueryClient();
	const inventory = createQuery(() => ({ ...containerInventoryQuery(env), enabled: open && canChangeSites() }));
	const references = createQuery(() => appReferencesQuery(env));
	const sites = $derived(canChangeSites() ? shownSites(inventory.data?.data ?? [], references.data ?? []) : []);

	// --- Sending it ------------------------------------------------------------------------------

	let sent = $state(0);
	let uploadId = '';
	let sending = new AbortController();
	const send = createMutation(() => ({
		mutationFn: async (site: DroppedSite) => {
			sent = 0;
			forget();
			sending = new AbortController();
			const { signal } = sending;
			const archive = await packSite(site, signal);
			const progress = ({ bytesDone, totalBytes }: ChunkedUploadProgress) => (sent = Math.round((bytesDone / totalBytes) * 100));
			uploadId = await uploadService.uploadFile(env, KIND, archive, progress, signal);
			if (signal.aborted) forget();
			signal.throwIfAborted();
			const plan = await installService.planSite(uploadId);
			if (plan.obstacle) throw new SiteRefused(plan.obstacle);
			return { plan, uploadId };
		},
		onSuccess: ({ plan }, site) => {
			name = proposedName(plan.title, site.name);
			const same = sites.find((one) => [site.name, name].some((word) => sameName(word, one.name)));
			replaced = target?.projectId ?? same?.projectId ?? '';
		},
		onError: forget
	}));

	function sameName(one: string, other: string): boolean {
		const [a, b] = [one, other].map((word) => slugify(word) || word.trim().toLowerCase());
		return !!a && a === b;
	}

	/** An archive that is not put online has no reason to stay on the server. */
	function forget() {
		if (uploadId) void uploadService.deleteSession(env, KIND, uploadId).catch(() => undefined);
		uploadId = '';
	}
	onDestroy(() => {
		sending.abort();
		forget();
	});

	function take(site?: DroppedSite) {
		if (site) send.mutate(site);
	}
	untrack(() => take(dropped));

	// --- Putting it online -----------------------------------------------------------------------

	let name = $state('');
	/** The website that gets this as its new version; empty for a new one. */
	let replaced = $state('');
	let jobId = $state(untrack(() => started?.id));

	const start = createMutation(() => ({
		mutationFn: async () => {
			// From here on the archive belongs to the install, even if this window closes.
			const taken = uploadId;
			uploadId = '';
			try {
				if (replaced) return await installService.replaceSite(replaced, taken, installContext());
				return await installService.installSite(name.trim(), taken, installContext());
			} catch (error) {
				uploadId = taken;
				if (sending.signal.aborted) forget();
				throw error;
			}
		},
		onSuccess: (job) => {
			jobId = job.id;
			void client.invalidateQueries({ queryKey: installsQuery().queryKey });
		}
	}));
	const jobQuery = createQuery(() => ({
		// Whether someone looks is part of the question: the server tells the end of an install until it is seen.
		queryKey: ['install', 'job', jobId, open],
		queryFn: () => installService.job(jobId ?? '', !open),
		enabled: !!jobId,
		placeholderData: (former?: InstallJob) => (former?.id === jobId ? former : undefined),
		refetchInterval: (query) => (jobEnded(query.state.data) ? false : 1000),
		refetchOnWindowFocus: false,
		refetchOnReconnect: false,
		gcTime: 0
	}));
	const job = $derived(jobQuery.data);
	$effect(() => {
		if (!jobEnded(job) || jobQuery.isPlaceholderData) return;
		void client.invalidateQueries({ queryKey: installsQuery().queryKey });
		void client.invalidateQueries({ queryKey: queryKeys.projects.listPrefix(env) });
		void client.invalidateQueries({ queryKey: queryKeys.containers.listPrefix(env) });
	});

	const plan = $derived(send.data?.plan);
	const shownName = $derived(job?.name ?? started?.name ?? sites.find((one) => one.projectId === replaced)?.name ?? name);
	const moving = $derived(job?.moving ?? started?.moving ?? !!replaced);
	const port = $derived(job?.ports?.[0]?.host);
	const address = $derived(job?.state === 'done' && port ? appOrigin(page.url.hostname, port) : undefined);

	const stage = $derived.by(() => {
		if (job?.state === 'done') return 'done';
		if (job?.state === 'failed') return 'failed';
		if (jobId || start.isPending) return 'working';
		if (send.isPending) return 'sending';
		return plan ? 'ready' : 'choosing';
	});
	const title = $derived.by(() => {
		if (stage === 'done') return moving ? m.install_moved({ name: shownName }) : m.site_online({ name: shownName });
		if (target && !jobId) return m.site_version_of({ name: target.name });
		return m.site_put_online();
	});
	const refusal = $derived.by(() => {
		if (!send.error) return '';
		return send.error instanceof SiteRefused ? obstacleText(send.error.obstacle) : extractApiErrorMessage(send.error);
	});
	const ready = $derived(!!replaced || !!name.trim());

	// While this window is open, what is dropped anywhere on the page is for it.
	const takes = $derived(stage === 'choosing' || stage === 'ready');
	let over = $state(false);
	let leaving: ReturnType<typeof setTimeout> | undefined;

	function dragOver(event: DragEvent) {
		if (!event.dataTransfer || !dragsFiles(event)) return;
		event.preventDefault();
		event.stopPropagation();
		event.dataTransfer.dropEffect = takes ? 'copy' : 'none';
		over = takes;
		// A drag that leaves the window does not always say so, but it stops calling.
		clearTimeout(leaving);
		leaving = setTimeout(() => (over = false), 600);
	}

	function drop(event: DragEvent) {
		if (!event.dataTransfer || !dragsFiles(event)) return;
		event.preventDefault();
		event.stopPropagation();
		over = false;
		if (takes) take(droppedSite(event.dataTransfer));
	}

	let folderInput = $state<HTMLInputElement | null>(null);
	let zipInput = $state<HTMLInputElement | null>(null);
	const picksFolders = typeof HTMLInputElement !== 'undefined' && 'webkitdirectory' in HTMLInputElement.prototype;
</script>

{#snippet buttons()}
	<div class="flex justify-end gap-2">
		{#if stage === 'ready'}
			<Button variant="ghost" onclick={() => (open = false)}>{m.common_cancel()}</Button>
			<Button type="submit" form="site-form" disabled={!ready}>{replaced ? m.site_replace() : m.site_start()}</Button>
		{:else if stage === 'sending'}
			<Button variant="ghost" onclick={() => (open = false)}>{m.common_cancel()}</Button>
		{:else}
			<Button variant="ghost" onclick={() => (open = false)}>{m.common_close()}</Button>
		{/if}
	</div>
{/snippet}

<svelte:window ondragovercapture={dragOver} ondropcapture={drop} />

<ResponsiveDialog.Root bind:open {title} contentClass="sm:max-w-lg" footer={buttons}>
	<div class="flex flex-col gap-4 py-2">
		{#if stage === 'choosing'}
			{#if refusal}
				<div role="alert" class="flex items-center gap-3 rounded-2xl border border-warning/40 bg-warning/5 p-3">
					<Nestor pose="oops" size={64} class="shrink-0" />
					<p class="min-w-0 text-sm wrap-anywhere">{refusal}</p>
				</div>
			{/if}
			<div
				class={[
					'flex flex-col items-center gap-3 rounded-2xl border-2 border-dashed p-6 text-center transition-colors',
					over ? 'border-primary bg-primary/10' : 'border-border'
				]}
			>
				<span class="flex size-12 items-center justify-center rounded-2xl bg-primary/15 text-primary">
					<UploadIcon class="size-6" />
				</span>
				<p class="font-medium pointer-coarse:hidden">{m.site_drop_zone()}</p>
				<div class="flex flex-wrap justify-center gap-2">
					{#if picksFolders}
						<Button class="pointer-coarse:hidden" onclick={() => folderInput?.click()}>{m.site_choose_folder()}</Button>
					{/if}
					<Button variant="outline" onclick={() => zipInput?.click()}>{m.site_choose_zip()}</Button>
				</div>
				<input
					bind:this={folderInput}
					type="file"
					webkitdirectory
					class="hidden"
					aria-label={m.site_choose_folder()}
					onchange={(event) => {
						take(chosenSite(event.currentTarget.files));
						event.currentTarget.value = '';
					}}
				/>
				<input
					bind:this={zipInput}
					type="file"
					accept=".zip,application/zip"
					class="hidden"
					aria-label={m.site_choose_zip()}
					onchange={(event) => {
						take(chosenSite(event.currentTarget.files));
						event.currentTarget.value = '';
					}}
				/>
			</div>
			<p class="text-xs text-muted-foreground">{m.site_what()}</p>
		{:else if stage === 'sending'}
			<div class="flex flex-col items-center gap-3 p-4 text-center">
				<Nestor pose="take" size={104} />
				<p class="font-medium">{m.site_reading()}</p>
				<Progress value={sent} class="max-w-60" aria-label={m.uploading()} />
			</div>
		{:else if stage === 'ready' && plan}
			<div class="flex items-center gap-3">
				<Nestor pose="happy" size={64} class="shrink-0" />
				<div class="min-w-0 text-sm">
					<p class="font-medium">{m.site_found()}</p>
					<p class="text-xs text-muted-foreground">
						{m.site_contents({ pages: plan.pages, files: plan.files, size: bytes.format(plan.size) ?? '' })}
					</p>
					{#if plan.folder}
						<p class="text-xs wrap-anywhere text-muted-foreground">{m.site_found_in({ folder: plan.folder })}</p>
					{/if}
				</div>
			</div>
			{#if plan.partial}<p class="text-sm text-warning">{m.site_partial()}</p>{/if}
			<form
				id="site-form"
				class="grid gap-4"
				onsubmit={(event) => {
					event.preventDefault();
					if (ready && !start.isPending) start.mutate();
				}}
			>
				{#if sites.length > 0 && !target}
					<div class="grid gap-1.5">
						<Label for="site-kind">{m.site_kind()}</Label>
						<select
							id="site-kind"
							bind:value={replaced}
							class="h-10 w-full min-w-0 rounded-md border border-input bg-background/60 px-3 text-sm shadow-xs outline-none focus-visible:ring-2 focus-visible:ring-ring"
						>
							<option value="">{m.site_new()}</option>
							{#each sites as site (site.projectId)}
								<option value={site.projectId}>{m.site_kind_version({ name: site.name })}</option>
							{/each}
						</select>
					</div>
				{/if}
				{#if replaced}
					<p class="text-sm text-muted-foreground">{m.site_replace_hint()}</p>
				{:else}
					<div class="grid gap-1.5">
						<Label for="site-name">{m.site_name()}</Label>
						<Input id="site-name" bind:value={name} maxlength={60} required autocomplete="off" />
					</div>
					<p class="flex items-center gap-2 text-xs text-muted-foreground">
						<HomeIcon class="size-4 shrink-0" />{m.site_home_only()}
					</p>
				{/if}
				{#if start.error}
					<p role="alert" class="text-sm wrap-anywhere text-destructive">{extractApiErrorMessage(start.error)}</p>
				{/if}
			</form>
		{:else if stage === 'working'}
			<div
				class="flex flex-col items-center gap-2 rounded-2xl border border-primary/30 bg-primary/5 p-6 text-center"
				role="status"
			>
				<Nestor pose="work" size={112} />
				<p class="font-medium wrap-anywhere">
					{moving ? m.install_moving({ name: shownName }) : m.site_working({ name: shownName })}
				</p>
				{#if jobQuery.isError}
					<p role="alert" class="text-sm text-destructive">{extractApiErrorMessage(jobQuery.error)}</p>
					<Button variant="outline" onclick={() => void jobQuery.refetch()}>{m.common_retry()}</Button>
				{/if}
			</div>
		{:else if stage === 'done'}
			<div class="flex flex-col items-center gap-3 text-center">
				<Nestor pose="happy" size={104} />
				{#if job?.silent}
					<p class="text-sm text-muted-foreground">{m.install_silent({ name: shownName })}</p>
				{/if}
				{#if address}
					<div class="flex w-full min-w-0 items-center gap-2 rounded-xl border bg-muted/40 px-3 py-2">
						<GlobeIcon class="size-4 shrink-0 text-primary" />
						<span class="min-w-0 flex-1 truncate text-left font-mono text-sm select-all">{address}</span>
						<CopyButton text={address} />
					</div>
					<a href={address} target="_blank" rel="external noopener noreferrer" class={buttonVariants({ class: 'w-full' })}>
						<ExternalLinkIcon class="size-4" />{m.site_open()}
					</a>
				{/if}
				<p class="text-xs text-muted-foreground">{m.site_home_only()}</p>
			</div>
		{:else}
			<div class="flex flex-col items-center gap-2 rounded-2xl border border-destructive/30 bg-destructive/5 p-6 text-center">
				<Nestor pose="oops" size={112} />
				<p class="font-medium">
					{moving ? m.origin_failed({ name: shownName }) : m.site_failed({ name: shownName })}
				</p>
				{#if job?.restored}<p class="text-sm">{m.origin_restored()}</p>{/if}
				{#if installErrorReason(job?.error ?? '')}<p class="text-sm">{installErrorReason(job?.error ?? '')}</p>{/if}
				<p class="max-w-full text-xs wrap-anywhere text-muted-foreground">{job?.error}</p>
				<JobLog log={job?.log} open />
			</div>
		{/if}
	</div>
</ResponsiveDialog.Root>

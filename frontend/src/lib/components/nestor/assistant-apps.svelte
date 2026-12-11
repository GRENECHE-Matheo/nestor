<script lang="ts">
	import { goto } from '$app/navigation';
	import { resolve } from '$app/paths';
	import { page } from '$app/state';
	import { createQuery } from '@tanstack/svelte-query';
	import { toast } from 'svelte-sonner';

	import { Input } from '#lib/components/ui/input/index.js';
	import { ArrowRightIcon } from '#lib/icons/index.js';
	import { m } from '#lib/paraglide/messages.js';
	import { containerInventoryQuery } from '#lib/query/containers.js';
	import { LOCAL_DOCKER_ENVIRONMENT_ID } from '#lib/stores/environment.store.svelte.js';
	import userStore from '#lib/stores/user-store.svelte.js';
	import { hasPermission } from '#lib/utils/auth.js';
	import { buildHome, detectApps, type HomeTile, type DetectedApp } from '#lib/utils/home-board.svelte.js';
	import { interfaceMode } from '#lib/utils/interface-mode.svelte.js';
	import { tryCatch } from '#lib/utils/try-catch.js';

	import { normalizeWords } from './intent.js';

	let {
		topic,
		question,
		userId,
		close
	}: {
		topic: 'status' | 'issues' | 'manage' | 'resources';
		question: string;
		userId: string;
		close: () => void;
	} = $props();

	const env = LOCAL_DOCKER_ENVIRONMENT_ID;
	const allowed = $derived(userStore.current?.id === userId && hasPermission('containers:read', env));
	const inventory = createQuery(() => ({ ...containerInventoryQuery(env), enabled: allowed }));
	const apps = $derived.by(() => {
		if (!allowed || !inventory.data) return [];
		const detected = detectApps(inventory.data.data, page.url.hostname, page.url.origin, m.home_games_group());
		return buildHome(detected, userStore.current?.preferences?.homeBoard, m.home_apps_group()).tiles.filter(
			(tile): tile is HomeTile & { detected: DetectedApp } => !!tile.detected && !tile.hidden
		);
	});

	const matches = $derived.by(() => {
		const words = ' ' + normalizeWords(question) + ' ';
		return apps.filter((tile) => {
			const name = normalizeWords(tile.name);
			return name.length > 0 && words.includes(' ' + name + ' ');
		});
	});
	const stopped = $derived(apps.filter((tile) => tile.detected.container.state !== 'running').length);
	const issues = $derived(
		apps.filter((tile) => tile.detected.container.state !== 'running' || tile.detected.container.health === 'unhealthy')
	);
	const candidates = $derived.by(() => {
		if (matches.length) return matches;
		if (topic === 'issues') return issues;
		return apps;
	});
	let filter = $state('');
	const results = $derived(
		candidates.filter((tile) => normalizeWords(tile.name + ' ' + tile.detected.container.name).includes(normalizeWords(filter)))
	);

	async function showApp(tile: HomeTile) {
		if (!allowed || !tile.detected) return;
		const request = { userId, tileId: tile.id, containerId: tile.detected.container.id };
		close();
		if (page.url.pathname !== resolve('/(app)/home')) {
			const { error } = await tryCatch(goto(resolve('/(app)/home')));
			if (error || page.url.pathname !== resolve('/(app)/home')) {
				toast.error(m.app_no_longer_available());
				return;
			}
		}
		interfaceMode.requestedApp = request;
	}
</script>

{#if !allowed}
	<p>{m.nestor_no_access()}</p>
{:else if inventory.isError}
	<p>{m.nestor_unavailable()}</p>
{:else if inventory.isPending}
	<p>{m.common_loading()}</p>
{:else if !apps.length}
	<p>{m.nestor_no_apps()}</p>
{:else}
	<p class="font-medium">{m.nestor_summary({ count: apps.length, stopped, unhealthy: issues.length - stopped })}</p>
	{#if topic === 'resources'}
		<p>{m.nestor_resources_guide()}</p>
	{:else if topic === 'manage'}
		<p>{m.nestor_manage_guide()}</p>
	{:else if topic === 'issues'}
		<p>{m.nestor_issue_guide()}</p>
	{/if}
	{#if matches.length > 1}
		<p>{m.nestor_choose()}</p>
	{/if}
	{#if candidates.length > 5}
		<Input bind:value={filter} placeholder={m.search()} aria-label={m.search()} />
	{/if}
	{#if candidates.length && !results.length}
		<p>{m.nestor_no_apps()}</p>
	{/if}
	<div class="grid max-h-48 gap-1 overflow-y-auto empty:hidden">
		{#each results as tile (tile.id)}
			{@const container = tile.detected.container}
			<button
				type="button"
				class="flex items-center justify-between gap-2 rounded-lg bg-background p-2 text-left hover:bg-accent"
				onclick={() => showApp(tile)}
			>
				<span class="min-w-0">
					<span class="block truncate font-medium">{tile.name}</span>
					{#if container.name !== tile.name}<span class="block truncate text-xs text-muted-foreground">{container.name}</span
						>{/if}
				</span>
				<span class="ml-auto text-right text-xs text-muted-foreground">
					{#if container.state !== 'running'}{m.home_status_stopped()}
					{:else if container.health === 'unhealthy'}{m.home_status_unhealthy()}
					{:else if container.health === 'starting'}{m.home_status_starting()}
					{:else}{m.home_status_running()}{/if}
				</span>
				<ArrowRightIcon class="size-4 shrink-0" />
			</button>
		{/each}
	</div>
{/if}

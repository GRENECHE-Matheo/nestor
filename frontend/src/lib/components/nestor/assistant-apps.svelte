<script lang="ts">
	import { page } from '$app/state';
	import { createQuery } from '@tanstack/svelte-query';

	import ContainerResources from '#lib/components/containers/container-resources.svelte';
	import { Button } from '#lib/components/ui/button/index.js';
	import { Input } from '#lib/components/ui/input/index.js';
	import { ArrowRightIcon } from '#lib/icons/index.js';
	import { m } from '#lib/paraglide/messages.js';
	import { containerInventoryQuery } from '#lib/query/containers.js';
	import { queryKeys } from '#lib/query/query-keys.js';
	import { containerService } from '#lib/services/container-service.js';
	import { LOCAL_DOCKER_ENVIRONMENT_ID } from '#lib/stores/environment.store.svelte.js';
	import userStore from '#lib/stores/user-store.svelte.js';
	import { hasPermission } from '#lib/utils/auth.js';
	import { buildHome, detectApps, type HomeTile, type DetectedApp } from '#lib/utils/home-board.svelte.js';
	import { interfaceMode } from '#lib/utils/interface-mode.svelte.js';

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
	const allowed = $derived(userStore.current?.id === userId && hasPermission('containers:list', env));
	const canExplain = $derived(hasPermission('containers:read', env));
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

	let selectedId = $state('');
	const selected = $derived(apps.find((tile) => tile.detected.container.id === selectedId));
	const details = createQuery(() => ({
		queryKey: queryKeys.containers.detail(env, selectedId),
		queryFn: () => containerService.getContainerForEnvironment(env, selectedId),
		enabled: !!selected,
		staleTime: 0
	}));
	const status = $derived(details.data?.state);
	const health = $derived(status?.health);
	const lastCode = $derived(health?.log?.at(-1)?.exitCode);
	const diagnosis = $derived.by(() => {
		if (status?.status === 'paused') return m.nestor_paused();
		if (status?.status === 'restarting') return m.nestor_restarting();
		if (!status?.running) return m.nestor_stopped();
		switch (health?.status) {
			case 'unhealthy':
				return m.nestor_unhealthy({ count: health.failingStreak });
			case 'starting':
				return m.nestor_starting();
			case 'healthy':
				return m.nestor_healthy();
			default:
				return m.nestor_unchecked();
		}
	});

	async function showApp(tile: HomeTile) {
		if (!allowed || !tile.detected) return;
		const request = { userId, tileId: tile.id, containerId: tile.detected.container.id };
		close();
		await interfaceMode.showApp(request);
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
{:else if selected}
	{@const tile = selected}
	<div class="flex items-center gap-2">
		<Button size="sm" variant="outline" onclick={() => (selectedId = '')}>{m.common_back()}</Button>
		<strong class="truncate">{tile.name}</strong>
	</div>
	{#if details.isError}
		<p>{m.nestor_unavailable()}</p>
		<Button size="sm" variant="outline" onclick={() => void details.refetch()}>{m.common_retry()}</Button>
	{:else if !status}
		<p role="status">{m.common_loading()}</p>
	{:else}
		<p>{diagnosis}</p>
		{#if health?.status === 'unhealthy' && lastCode != null}
			<p class="text-xs text-muted-foreground">{m.nestor_check_code({ code: lastCode })}</p>
		{/if}
		{#if topic === 'resources' && status.running && status.status === 'running' && hasPermission('containers:update', env)}
			{#key selectedId}
				<ContainerResources
					guided
					simple={interfaceMode.simple}
					appName={tile.name}
					containerName={tile.detected.container.name}
					running
					environmentId={env}
					containerId={selectedId}
					image={tile.detected.container.image}
					environment={details.data?.config?.env ?? []}
				/>
			{/key}
		{/if}
	{/if}
	<Button size="sm" variant="outline" class="max-w-full" onclick={() => showApp(tile)}
		><span class="truncate">{m.home_manage_app({ name: tile.name })}</span><ArrowRightIcon /></Button
	>
{:else}
	<p class="font-medium">{m.nestor_summary({ count: apps.length, stopped, unhealthy: issues.length - stopped })}</p>
	{#if topic === 'resources'}
		<p>{m.nestor_resources_guide()}</p>
	{:else if topic === 'manage'}
		<p>{m.nestor_manage_guide()}</p>
	{:else if topic === 'issues' && candidates.length}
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
				onclick={() => {
					if (canExplain && (topic === 'issues' || topic === 'resources')) selectedId = container.id;
					else void showApp(tile);
				}}
			>
				<span class="min-w-0">
					<span class="block truncate font-medium">{tile.name}</span>
					{#if !interfaceMode.simple && container.name !== tile.name}<span class="block truncate text-xs text-muted-foreground"
							>{container.name}</span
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

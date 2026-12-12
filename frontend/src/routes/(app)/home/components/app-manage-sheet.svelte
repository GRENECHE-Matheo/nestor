<script lang="ts">
	import { resolve } from '$app/paths';
	import { createMutation, createQuery, useQueryClient } from '@tanstack/svelte-query';
	import { toast } from 'svelte-sonner';

	import ContainerResources from '#lib/components/containers/container-resources.svelte';
	import AppLink from '#lib/components/install/app-link.svelte';
	import { Button } from '#lib/components/ui/button/index.js';
	import { CopyButton } from '#lib/components/ui/copy-button/index.js';
	import * as Sheet from '#lib/components/ui/sheet/index.js';
	import { EditIcon, FileTextIcon, PlayIcon, RestartIcon, StopIcon } from '#lib/icons/index.js';
	import { m } from '#lib/paraglide/messages.js';
	import { queryKeys } from '#lib/query/query-keys.js';
	import { containerService } from '#lib/services/container-service.js';
	import { extractApiErrorMessage } from '#lib/utils/api.js';
	import { hasPermission } from '#lib/utils/auth.js';
	import type { HomeTile } from '#lib/utils/home-board.svelte.js';
	import { interfaceMode } from '#lib/utils/interface-mode.svelte.js';

	import AppIcon from './app-icon.svelte';
	import type { TileStatus } from './app-tile.svelte';

	let {
		open = $bindable(false),
		tile,
		status,
		environmentId,
		onHide,
		onEditTile
	}: {
		open?: boolean;
		tile: HomeTile | null;
		status?: { status: TileStatus; label?: string };
		environmentId: string;
		onHide: () => void;
		onEditTile: () => void;
	} = $props();

	const container = $derived(tile?.detected?.container);
	const running = $derived(container?.state === 'running');

	const simple = $derived(interfaceMode.simple);
	const minecraft = $derived(/minecraft/i.test(container?.image ?? ''));
	const canTune = $derived(hasPermission('containers:update', environmentId));
	const statusColor = $derived.by(() => {
		if (!running) return 'bg-destructive';
		if (status?.status === 'warn') return 'bg-warning';
		return 'bg-success';
	});
	const queryClient = useQueryClient();
	// The full details carry the environment variables (Minecraft's memory, for instance).
	const detailsQuery = createQuery(() => ({
		queryKey: queryKeys.containers.detail(environmentId, container?.id ?? ''),
		queryFn: () => containerService.getContainerForEnvironment(environmentId, container!.id),
		enabled: open && !!container && minecraft && canTune
	}));

	type Action = 'start' | 'stop' | 'restart';
	const actionMutation = createMutation(() => ({
		mutationFn: (action: Action) => {
			const id = container!.id;
			if (action === 'start') return containerService.startContainer(id, environmentId);
			if (action === 'stop') return containerService.stopContainer(id, environmentId);
			return containerService.restartContainer(id, environmentId);
		},
		onSuccess: () => queryClient.invalidateQueries({ queryKey: queryKeys.containers.listPrefix(environmentId) }),
		onError: (error) => toast.error(m.manage_action_failed(), { description: extractApiErrorMessage(error) })
	}));

	const can = (permission: string) => hasPermission(permission, environmentId);
</script>

<Sheet.Root bind:open>
	<Sheet.Content class="flex w-full flex-col overflow-y-auto sm:max-w-md">
		{#if tile && container}
			<Sheet.Header>
				<div class="flex items-center gap-3 pr-6">
					<AppIcon name={tile.name} icon={tile.icon} class="size-11 shrink-0 text-xl" />
					<div class="min-w-0">
						<Sheet.Title><span class="block truncate">{tile.name}</span></Sheet.Title>
						<Sheet.Description
							><span class="block truncate text-xs">{simple ? m.manage_short_help() : container.image}</span></Sheet.Description
						>
					</div>
				</div>
			</Sheet.Header>

			<div class="flex flex-col gap-6 px-4 pb-6">
				{#if tile.url && (running || !simple)}
					<AppLink url={tile.url} label={m.home_open_app({ name: tile.name })} />
					{#if tile.detected?.setupUrl && tile.detected.setupUrl !== tile.url}
						<AppLink secondary url={tile.detected.setupUrl} label={m.install_setup()} />
					{/if}
				{/if}

				<div class="flex flex-wrap items-center gap-2">
					<span class="mr-auto flex items-center gap-2 text-sm">
						<span class="size-2.5 rounded-full {statusColor}"></span>
						{status?.label}
					</span>
					{#if running}
						{#if can('containers:restart')}
							<Button
								size="sm"
								variant="outline"
								disabled={actionMutation.isPending}
								onclick={() => actionMutation.mutate('restart')}
							>
								<RestartIcon class="size-4" />{m.common_restart()}
							</Button>
						{/if}
						{#if can('containers:stop')}
							<Button
								size="sm"
								variant="outline"
								disabled={actionMutation.isPending}
								onclick={() => actionMutation.mutate('stop')}
							>
								<StopIcon class="size-4" />{m.common_stop()}
							</Button>
						{/if}
					{:else if can('containers:start')}
						<Button size="sm" disabled={actionMutation.isPending} onclick={() => actionMutation.mutate('start')}>
							<PlayIcon class="size-4" />{m.common_start()}
						</Button>
					{/if}
				</div>

				{#if tile.detected?.game}
					<section class="flex flex-col gap-2">
						<h3 class="text-sm font-semibold">{m.manage_connect_title()}</h3>
						{#if tile.address}
							<div class="flex items-center gap-2 rounded-lg border bg-muted/40 px-3 py-2">
								<span class="flex-1 font-mono text-sm select-all">{tile.address}</span>
								<CopyButton text={tile.address} />
							</div>
							<p class="text-xs text-muted-foreground">{m.manage_connect_hint()}</p>
						{:else}
							<p class="text-xs text-muted-foreground">{m.manage_no_address()}</p>
						{/if}
					</section>
				{/if}

				{#if canTune && open}
					<section class="flex flex-col gap-3">
						<h3 class="text-sm font-semibold">{m.resources_title()}</h3>
						{#if minecraft && detailsQuery.isError}
							<p role="alert" class="text-sm text-destructive">{extractApiErrorMessage(detailsQuery.error)}</p>
							<Button variant="outline" onclick={() => void detailsQuery.refetch()}>{m.common_retry()}</Button>
						{:else if minecraft && !detailsQuery.data}
							<p role="status">{m.common_loading()}</p>
						{:else}
							{#key container.id}
								<ContainerResources
									guided
									{simple}
									running={running && status?.status === 'up' && !actionMutation.isPending}
									{environmentId}
									containerId={container.id}
									appName={tile?.name ?? container.name}
									containerName={container.name}
									image={container.image}
									environment={detailsQuery.data?.config?.env ?? []}
								/>
							{/key}
						{/if}
					</section>
				{/if}

				<div class="flex flex-wrap gap-2 border-t pt-4">
					<Button
						size="sm"
						variant="ghost"
						href={resolve(`/(app)/containers/[containerId]?env=${encodeURIComponent(environmentId)}`, {
							containerId: container.id
						})}
					>
						<FileTextIcon class="size-4" />{m.manage_details()}
					</Button>
					<Button size="sm" variant="ghost" onclick={onEditTile}>
						<EditIcon class="size-4" />{m.home_edit_app()}
					</Button>
				</div>
				<div class="grid justify-items-start gap-1">
					<Button size="sm" variant="outline" onclick={onHide}>{m.apps_hide()}</Button>
					<p class="text-xs text-muted-foreground">{m.apps_hide_hint()}</p>
				</div>
			</div>
		{/if}
	</Sheet.Content>
</Sheet.Root>

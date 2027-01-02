<script lang="ts">
	import { resolve } from '$app/paths';
	import { page } from '$app/state';
	import { createMutation, createQuery, useQueryClient } from '@tanstack/svelte-query';
	import { toast } from 'svelte-sonner';

	import AppIcon from '#lib/components/app-icon.svelte';
	import ContainerResources from '#lib/components/containers/container-resources.svelte';
	import AppAccess from '#lib/components/install/app-access.svelte';
	import AppChange from '#lib/components/install/app-change.svelte';
	import OriginCard from '#lib/components/repository/origin-card.svelte';
	import OriginDialog from '#lib/components/repository/origin-dialog.svelte';
	import SiteCard from '#lib/components/site/site-card.svelte';
	import SiteDialog from '#lib/components/site/site-dialog.svelte';
	import type { ShownSite } from '#lib/components/site/site.js';
	import TakeoverDialog from '#lib/components/takeover/takeover-dialog.svelte';
	import CopyDialog from '#lib/components/trial/copy-dialog.svelte';
	import { canCopyApps, trialCopies } from '#lib/components/trial/trial.js';
	import { Button, buttonVariants } from '#lib/components/ui/button/index.js';
	import { CopyButton } from '#lib/components/ui/copy-button/index.js';
	import { Label } from '#lib/components/ui/label/index.js';
	import * as Sheet from '#lib/components/ui/sheet/index.js';
	import { Spinner } from '#lib/components/ui/spinner/index.js';
	import {
		BackupIcon,
		CopyIcon,
		EditIcon,
		ExternalLinkIcon,
		FileTextIcon,
		PlayIcon,
		RestartIcon,
		StopIcon,
		SettingsIcon,
		TrashIcon
	} from '#lib/icons/index.js';
	import { m } from '#lib/paraglide/messages.js';
	import { queryKeys } from '#lib/query/query-keys.js';
	import { containerService } from '#lib/services/container-service.js';
	import { takeoverService } from '#lib/services/takeover-service.js';
	import { LOCAL_DOCKER_ENVIRONMENT_ID } from '#lib/stores/environment.store.svelte.js';
	import userStore from '#lib/stores/user-store.svelte.js';
	import type { AppReference, InstallJob } from '#lib/types/install.js';
	import { extractApiErrorMessage } from '#lib/utils/api.js';
	import { startErrorText } from '#lib/utils/app-backups.js';
	import { canReachAccessSurfaceUrl, userHasPermission } from '#lib/utils/auth.js';
	import type { HomeGroup, HomeTile } from '#lib/utils/home-board.svelte.js';
	import { interfaceMode } from '#lib/utils/interface-mode.svelte.js';

	import type { TileStatus } from './app-tile.svelte';

	let {
		open = $bindable(false),
		tile,
		status,
		references,
		referenceError,
		environmentId,
		groups,
		moving,
		onMove,
		onNewGroup,
		onHide,
		onEditTile
	}: {
		open?: boolean;
		tile: HomeTile | null;
		references?: AppReference[];
		referenceError: boolean;
		status?: { status: TileStatus; label?: string };
		environmentId: string;
		groups: HomeGroup[];
		/** The app is changing group on the server. */
		moving: boolean;
		onMove: (groupId: string) => void;
		onNewGroup: () => void;
		onHide: () => void;
		onEditTile: () => void;
	} = $props();

	const container = $derived(tile?.detected?.container);
	const running = $derived(container?.state === 'running');
	const projectName = $derived(tile?.detected?.project);
	const project = $derived(projectName ? references?.find((p) => (p.composeProjectName || p.name) === projectName) : undefined);
	const can = (permission: string) =>
		[
			{ type: 'project' as const, id: project?.id },
			{ type: 'container' as const, id: container?.name }
		].some(({ type, id }) => userHasPermission(userStore.current, permission, environmentId, { type, id: id ?? '' }));
	let change = $state<{ app: AppReference; container: string }>();
	let changeOpen = $state(false);
	let taking = $state(false);
	let copied = $state.raw<{ projectId: string; projectName: string; name: string }>();
	let copying = $state(false);
	let changed = $state.raw<{ projectId: string; name: string; commit?: string }>();
	let changing = $state(false);
	let siteChange = $state.raw<{ target: ShownSite; started?: InstallJob }>();
	let changingSite = $state(false);
	function changeSite(started?: InstallJob) {
		if (!project || !tile) return;
		siteChange = { target: { projectId: project.id, name: tile.name }, started };
		changingSite = true;
		open = false;
	}
	// A copy is there to try things already.
	const isCopy = $derived(groups.some((group) => trialCopies(group.space).some((app) => app.projectId === project?.id)));
	const outside = createQuery(() => ({
		queryKey: queryKeys.takeover.apps,
		queryFn: () => takeoverService.apps(),
		enabled: open && !!container && !project && !!references && !referenceError && !!userStore.current?.isGlobalAdmin,
		staleTime: 15000
	}));
	const candidate = $derived(
		outside.data?.find((a) => a.containerId === container?.id || a.containers.includes(container?.name ?? ''))
	);

	const simple = $derived(interfaceMode.simple);
	const minecraft = $derived(/minecraft/i.test(container?.image ?? ''));
	const canTune = $derived(can('containers:update'));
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
		onError: (error) => {
			const reason = extractApiErrorMessage(error);
			const said = interfaceMode.adjustable ? reason : m.manage_action_ask();
			toast.error(m.manage_action_failed(), { description: startErrorText(reason) ?? said });
		}
	}));

	const NEW_GROUP = 'new';

	function pickGroup(select: HTMLSelectElement) {
		const picked = select.value;
		if (picked === NEW_GROUP) {
			select.value = tile?.section ?? '';
			onNewGroup();
		} else onMove(picked);
	}
</script>

{#snippet groupPicker(section: string)}
	<div class="flex items-center gap-3">
		<Label for="app-group" class="mr-auto">{m.home_app_group()}</Label>
		{#if moving}<Spinner tone="primary" />{/if}
		<select
			id="app-group"
			value={section}
			disabled={moving}
			onchange={(event) => pickGroup(event.currentTarget)}
			class="h-10 max-w-3/5 min-w-0 rounded-md border border-input bg-background/60 px-3 text-sm shadow-xs outline-none focus-visible:ring-2 focus-visible:ring-ring"
		>
			{#each groups as group (group.id)}
				<option value={group.id}>{group.name}</option>
			{/each}
			<option value={NEW_GROUP}>+ {m.home_add_group()}</option>
		</select>
	</div>
{/snippet}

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

			<div class="flex flex-col gap-4 px-4 pb-6">
				{#if !interfaceMode.adjustable || tile.detected?.site}
					{#if tile.url && running}
						<a href={tile.url} target="_blank" rel="external noopener noreferrer" class={buttonVariants()}>
							<ExternalLinkIcon class="size-4" />{m.open()}
						</a>
					{/if}
				{:else if tile.url && running && open}
					{#key container.id}
						<AppAccess
							name={tile.name}
							url={tile.url}
							setupUrl={tile.detected?.setupUrl}
							pages={tile.detected?.webPages}
							containerId={container.id}
							dnsPort={tile.detected?.dnsPort}
						/>
					{/key}
				{:else if !running}
					<p class="text-sm text-muted-foreground">{m.start_for_setup()}</p>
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

				{#if project && tile.detected?.site && !project.isArchived && environmentId === LOCAL_DOCKER_ENVIRONMENT_ID}
					<SiteCard
						projectId={project.id}
						versions={tile.detected.site}
						url={tile.url}
						onNewVersion={() => changeSite()}
						onStarted={changeSite}
					/>
				{:else if project && open && !project.isArchived && environmentId === LOCAL_DOCKER_ENVIRONMENT_ID}
					{#key project.id}
						<OriginCard
							projectId={project.id}
							onChange={(commit) => {
								if (!project || !tile) return;
								changed = { projectId: project.id, name: tile.name, commit };
								changing = true;
								open = false;
							}}
						/>
					{/key}
				{/if}
				{#if project && can('projects:read')}
					<div class="grid gap-1">
						<Button
							variant="outline"
							href={resolve(`/(app)/projects/[projectId]?env=${encodeURIComponent(environmentId)}&tab=compose`, {
								projectId: project.id
							})}
						>
							<SettingsIcon class="size-4" />{m.installation_settings()}
						</Button>
						<p class="text-xs text-muted-foreground">{m.installation_settings_hint()}</p>
					</div>
					{#if canReachAccessSurfaceUrl(page.data['permissionsManifest'], resolve('/(app)/backups'), userStore.current)}
						<Button variant="outline" href={resolve(`/(app)/backups?app=${encodeURIComponent(project.id)}`)}>
							<BackupIcon class="size-4" />{m.backups()}
						</Button>
					{/if}
					{#if canCopyApps() && !isCopy && !project.isArchived}
						<div class="grid gap-1">
							<Button
								variant="outline"
								onclick={() => {
									if (!project || !tile) return;
									copied = { projectId: project.id, projectName: project.name, name: tile.name };
									copying = true;
									open = false;
								}}
							>
								<CopyIcon class="size-4" />{m.copy_try()}
							</Button>
							<p class="text-xs text-muted-foreground">{m.copy_try_hint()}</p>
						</div>
					{/if}
				{:else if !project && candidate && userStore.current?.isGlobalAdmin && can('projects:create')}
					<div class="grid gap-2 rounded-xl border p-3">
						<p class="text-sm">{m.manage_external_app()}</p>
						<Button variant="outline" onclick={() => (taking = true)}>{m.takeover_button()}</Button>
					</div>
				{:else if referenceError}
					<p role="alert" class="text-sm text-warning">{m.cannot_refresh_apps()}</p>
				{/if}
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
					<details class="rounded-xl border p-3" open={!simple}>
						<summary class="cursor-pointer text-sm font-semibold">{m.resources_title()}</summary>
						<div class="mt-3 grid gap-3">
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
						</div>
					</details>
				{/if}

				{@render groupPicker(tile.section)}

				<div class="flex flex-wrap gap-2 border-t pt-4">
					{#if can('containers:read')}
						<Button
							size="sm"
							variant="ghost"
							href={resolve(`/(app)/containers/[containerId]?env=${encodeURIComponent(environmentId)}`, {
								containerId: container.id
							})}
						>
							<FileTextIcon class="size-4" />{m.manage_details()}
						</Button>
					{/if}
					<Button size="sm" variant="ghost" onclick={onEditTile}>
						<EditIcon class="size-4" />{m.home_edit_app()}
					</Button>
				</div>
				<div class="grid justify-items-start gap-1">
					<Button size="sm" variant="outline" onclick={onHide}>{m.apps_hide()}</Button>
					<p class="text-xs text-muted-foreground">{m.apps_hide_hint()}</p>
				</div>
				{#if project && userStore.current?.isGlobalAdmin && !referenceError && !project.isArchived}
					<div class="grid justify-items-start gap-1 border-t pt-4">
						<Button
							size="sm"
							variant="outline"
							onclick={() => {
								if (!project || !container) return;
								change = { app: project, container: container.name };
								changeOpen = true;
							}}><TrashIcon class="size-4 text-destructive" />{m.uninstall()}</Button
						>
						<p class="text-xs text-muted-foreground">{m.uninstall_summary()}</p>
					</div>
				{/if}
			</div>
		{:else if tile?.url}
			<Sheet.Header>
				<div class="flex items-center gap-3 pr-6">
					<AppIcon name={tile.name} icon={tile.icon} class="size-11 shrink-0 text-xl" />
					<Sheet.Title><span class="block truncate">{tile.name}</span></Sheet.Title>
				</div>
				<Sheet.Description>{m.app_link_explain()}</Sheet.Description>
			</Sheet.Header>
			<div class="grid min-w-0 gap-4 px-4 pb-6">
				{#if open}<AppAccess name={tile.name} url={tile.url} />{/if}
				{@render groupPicker(tile.section)}
				<Button variant="outline" onclick={onEditTile}>
					<EditIcon class="size-4" />{m.home_edit_app()}
				</Button>
			</div>
		{/if}
	</Sheet.Content>
</Sheet.Root>

{#if changeOpen && change}
	<AppChange app={change.app} container={change.container} bind:open={changeOpen} onDone={() => (open = false)} />
{/if}
{#if copied}
	{#key copied}
		<CopyDialog bind:open={copying} app={copied} />
	{/key}
{/if}
{#if changed}
	{#key changed}
		<OriginDialog bind:open={changing} {...changed} />
	{/key}
{/if}
{#if siteChange && changingSite}
	{#key siteChange}
		<SiteDialog bind:open={changingSite} {...siteChange} />
	{/key}
{/if}
{#if taking && candidate}
	<TakeoverDialog
		containerId={candidate.containerId}
		bind:open={taking}
		onDone={() => {
			open = false;
			void queryClient.invalidateQueries({ queryKey: queryKeys.projects.listPrefix(environmentId) });
		}}
	/>
{/if}

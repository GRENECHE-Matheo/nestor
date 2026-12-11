<script lang="ts">
	import { page } from '$app/state';
	import { createQuery } from '@tanstack/svelte-query';
	import { onMount } from 'svelte';
	import { toast } from 'svelte-sonner';
	import { flip } from 'svelte/animate';

	import { Button } from '#lib/components/ui/button/index.js';
	import { Card } from '#lib/components/ui/card/index.js';
	import * as InputGroup from '#lib/components/ui/input-group/index.js';
	import { Input } from '#lib/components/ui/input/index.js';
	import { Kbd } from '#lib/components/ui/kbd/index.js';
	import { AddIcon, ArrowDownIcon, ArrowUpIcon, EditIcon, SearchIcon, TrashIcon, WidgetAddIcon } from '#lib/icons/index.js';
	import { m } from '#lib/paraglide/messages.js';
	import { containerInventoryQuery } from '#lib/query/containers.js';
	import { LOCAL_DOCKER_ENVIRONMENT_ID } from '#lib/stores/environment.store.svelte.js';
	import userStore from '#lib/stores/user-store.svelte.js';
	import type { HomeBoard, HomeWidgetType } from '#lib/types/user.js';
	import { hasPermission } from '#lib/utils/auth.js';
	import {
		addSection,
		buildHome,
		changeApp,
		changeSection,
		DEFAULT_SECTION_ID,
		detectApps,
		forgetApp,
		homeWidgets,
		iconCatalog,
		moveSection,
		newId,
		placeTiles,
		probe,
		removeSection,
		type HomeGroup,
		type HomeTile
	} from '#lib/utils/home-board.svelte.js';
	import { interfaceMode } from '#lib/utils/interface-mode.svelte.js';
	import { matchesShortcutEvent } from '#lib/utils/navigation.js';
	import { saveUserPreferences } from '#lib/utils/user-preferences.js';

	import AppDialog, { type AppDialogResult } from './components/app-dialog.svelte';
	import AppManageSheet from './components/app-manage-sheet.svelte';
	import AppTile, { type TileStatus } from './components/app-tile.svelte';
	import ClockWidget from './components/clock-widget.svelte';
	import ContainersWidget from './components/containers-widget.svelte';
	import NotesWidget from './components/notes-widget.svelte';
	import SystemWidget from './components/system-widget.svelte';
	import WeatherWidget from './components/weather-widget.svelte';

	onMount(() => void iconCatalog.load());

	// --- Data ---------------------------------------------------------------------------------------

	const canSeeContainers = $derived(hasPermission('containers:read', LOCAL_DOCKER_ENVIRONMENT_ID));
	const containersQuery = createQuery(() => ({
		...containerInventoryQuery(LOCAL_DOCKER_ENVIRONMENT_ID),
		enabled: canSeeContainers,
		refetchInterval: 15_000
	}));
	const containers = $derived(containersQuery.data?.data ?? []);

	const board = $derived(userStore.current?.preferences?.homeBoard);
	const detected = $derived(detectApps(containers, page.url.hostname, page.url.origin, m.home_games_group()));
	const layout = $derived(buildHome(detected, board, m.home_apps_group()));
	const widgets = $derived(homeWidgets(board));
	const shownWidgets = $derived(widgets.filter((widget) => !widget.hidden && (widget.type !== 'containers' || canSeeContainers)));

	function save(next: HomeBoard) {
		void saveUserPreferences({ homeBoard: next });
	}

	// --- Greeting -----------------------------------------------------------------------------------

	const greeting = $derived.by(() => {
		const hour = new Date().getHours();
		const base =
			hour >= 5 && hour < 12
				? m.dashboard_greeting_morning()
				: hour >= 12 && hour < 18
					? m.dashboard_greeting_afternoon()
					: hour >= 18 && hour < 23
						? m.dashboard_greeting_evening()
						: m.welcome_back();
		const name = userStore.current?.displayName?.trim() || userStore.current?.username?.trim();
		return name
			? m.dashboard_greeting_with_name({ greeting: base, name })
			: m.dashboard_greeting_without_name({ greeting: base });
	});

	// --- Status dots --------------------------------------------------------------------------------

	// Apps added by hand are checked from this browser: it tells whether *you* can reach them.
	let reachable = $state<Record<string, boolean>>({});
	const probeTargets = $derived(
		JSON.stringify(
			[
				...new Set(
					layout.tiles
						.filter((tile) => tile.manual && !tile.hidden && tile.url && /^https?:/i.test(tile.url))
						.map((tile) => tile.url!)
				)
			].toSorted()
		)
	);
	$effect(() => {
		const urls = JSON.parse(probeTargets) as string[];
		if (urls.length === 0) return;
		let stopped = false;
		const run = async () => {
			const results = await Promise.all(urls.map(async (url) => [url, await probe(url)] as const));
			if (!stopped) reachable = { ...reachable, ...Object.fromEntries(results) };
		};
		void run();
		const timer = setInterval(run, 60_000);
		return () => {
			stopped = true;
			clearInterval(timer);
		};
	});

	function tileStatus(tile: HomeTile): { status: TileStatus; label?: string } {
		const container = tile.detected?.container;
		if (container) {
			if (container.state !== 'running') return { status: 'down', label: m.home_status_stopped() };
			if (container.health === 'unhealthy') return { status: 'warn', label: m.home_status_unhealthy() };
			if (container.health === 'starting') return { status: 'warn', label: m.home_status_starting() };
			return { status: 'up', label: m.home_status_running() };
		}
		if (!tile.url || !/^https?:/i.test(tile.url)) return { status: 'none' };
		const up = reachable[tile.url];
		if (up === undefined) return { status: 'pending' };
		return up ? { status: 'up', label: m.home_status_reachable() } : { status: 'down', label: m.home_status_unreachable() };
	}

	// --- Search -------------------------------------------------------------------------------------

	let search = $state('');
	let searchInput = $state<HTMLInputElement | null>(null);
	const query = $derived(search.trim().toLowerCase());
	const matches = $derived(
		query
			? layout.tiles.filter(
					(tile) => !tile.hidden && [tile.name, tile.description, tile.url].some((text) => text?.toLowerCase().includes(query))
				)
			: []
	);
	const webSearch = $derived(`https://duckduckgo.com/?q=${encodeURIComponent(search.trim())}`);

	function onSearchKey(event: KeyboardEvent) {
		if (event.key === 'Escape') {
			search = '';
			return;
		}
		if (event.key !== 'Enter' || !query) return;
		const target = matches.find((tile) => tile.url)?.url ?? webSearch;
		window.open(target, '_blank', 'noopener,noreferrer');
	}

	function onWindowKey(event: KeyboardEvent) {
		if (event.defaultPrevented || userStore.current?.preferences?.keyboardShortcutsEnabled === false) return;
		const typing =
			event.target instanceof HTMLElement && event.target.closest('input, textarea, select, [contenteditable="true"]');
		if (matchesShortcutEvent(['mod', 'e'], event)) {
			event.preventDefault();
			editing = !editing;
		} else if (event.key === '/' && !typing) {
			event.preventDefault();
			searchInput?.focus();
		}
	}

	// --- Managing an app (start, stop, memory…) --------------------------------------------------------

	// Kept by tile ID: the container behind it gets a new ID when it is recreated.
	let manageId = $state<string | null>(null);
	let manageOpen = $state(false);
	const manageTile = $derived(layout.tiles.find((tile) => tile.id === manageId) ?? null);

	function manage(tile: HomeTile) {
		manageId = tile.id;
		manageOpen = true;
	}

	$effect(() => {
		const request = interfaceMode.requestedApp;
		if (!request || containersQuery.isLoading) return;
		interfaceMode.requestedApp = null;
		if (request.userId !== userStore.current?.id || !canSeeContainers) return;
		const tile = layout.tiles.find((item) => item.id === request.tileId && !item.hidden);
		if (containersQuery.isError || tile?.detected?.container.id !== request.containerId) {
			toast.error(m.app_no_longer_available());
			return;
		}
		manage(tile);
	});

	// --- Editing ------------------------------------------------------------------------------------

	let editing = $state(false);
	let dialogOpen = $state(false);
	let dialogTile = $state<HomeTile | null>(null);
	let dialogSection = $state(DEFAULT_SECTION_ID);
	let renaming = $state<string | null>(null);

	function openApp(tile: HomeTile) {
		dialogTile = tile;
		dialogSection = tile.section;
		dialogOpen = true;
	}

	function newApp(section = DEFAULT_SECTION_ID) {
		dialogTile = null;
		dialogSection = section;
		dialogOpen = true;
	}

	function saveApp(result: AppDialogResult) {
		if (dialogTile) {
			save(changeApp(board, dialogTile.id, { ...result, hidden: false }));
		} else {
			save(changeApp(board, newId('m-'), { ...result, manual: true }));
		}
	}

	function addGroup() {
		const id = newId('s-');
		save(addSection(board, layout.groups, id, m.home_add_group()));
		renaming = id;
	}

	function renameGroup(group: HomeGroup, name: string) {
		renaming = null;
		const trimmed = name.trim();
		if (trimmed && trimmed !== group.name) save(changeSection(board, layout.groups, group.id, { name: trimmed }));
	}

	function toggleWidget(type: HomeWidgetType) {
		save({ ...board, widgets: widgets.map((widget) => (widget.type === type ? { ...widget, hidden: !widget.hidden } : widget)) });
	}

	// --- Drag and drop ------------------------------------------------------------------------------

	let dragId = $state<string | null>(null);
	let dropTarget = $state<{ section: string; index: number } | null>(null);

	// While dragging, tiles make room live where the dragged tile would land.
	const shownGroups = $derived.by(() => {
		const dragged = dragId ? layout.tiles.find((tile) => tile.id === dragId) : undefined;
		if (!dragged || !dropTarget) return layout.groups;
		return layout.groups.map((group) => {
			const tiles = group.tiles.filter((tile) => tile.id !== dragged.id);
			if (group.id === dropTarget!.section) tiles.splice(Math.min(dropTarget!.index, tiles.length), 0, dragged);
			return { ...group, tiles };
		});
	});

	function dragStart(event: DragEvent, tile: HomeTile) {
		dragId = tile.id;
		event.dataTransfer?.setData('text/plain', tile.id);
		if (event.dataTransfer) event.dataTransfer.effectAllowed = 'move';
	}

	function dragOverTile(event: DragEvent, group: HomeGroup, tile: HomeTile) {
		if (!dragId) return;
		event.preventDefault();
		if (tile.id === dragId) return;
		const others =
			layout.groups.find((candidate) => candidate.id === group.id)?.tiles.filter((other) => other.id !== dragId) ?? [];
		const rect = (event.currentTarget as HTMLElement).getBoundingClientRect();
		const index = others.findIndex((other) => other.id === tile.id) + (event.clientX > rect.left + rect.width / 2 ? 1 : 0);
		if (dropTarget?.section !== group.id || dropTarget.index !== index) dropTarget = { section: group.id, index };
	}

	function dragOverGroup(event: DragEvent, group: HomeGroup) {
		if (!dragId) return;
		event.preventDefault();
		if (event.target !== event.currentTarget) return;
		const count = group.tiles.filter((tile) => tile.id !== dragId).length;
		if (dropTarget?.section !== group.id || dropTarget.index !== count) dropTarget = { section: group.id, index: count };
	}

	function drop(event: DragEvent) {
		event.preventDefault();
		const target = dropTarget && shownGroups.find((group) => group.id === dropTarget!.section);
		if (dragId && target) {
			let next = placeTiles(
				board,
				target.id,
				target.tiles.map((tile) => tile.id)
			);
			next = changeApp(next, dragId, { hidden: false });
			save(next);
		}
		dragEnd();
	}

	function dragEnd() {
		dragId = null;
		dropTarget = null;
	}

	const nothingShown = $derived(layout.groups.every((group) => group.tiles.length === 0));
	// Fixed column counts, like Homarr's board (10 columns on a wide screen).
	const tileGrid = 'grid grid-cols-3 gap-3 @md:grid-cols-4 @2xl:grid-cols-6 @4xl:grid-cols-8 @6xl:grid-cols-10';
</script>

<svelte:window onkeydown={onWindowKey} />

<div class="@container flex w-full flex-col gap-6 p-4 pb-16 md:p-6 lg:p-8">
	<header class="flex flex-col gap-4 @4xl:flex-row @4xl:items-center @4xl:justify-between">
		<h1 class="text-2xl font-semibold tracking-tight md:text-3xl">{greeting}</h1>
		<div class="flex w-full items-center gap-2 @4xl:w-auto">
			<InputGroup.Root class="min-w-0 flex-1 @4xl:w-96 @4xl:flex-none">
				<InputGroup.Addon>
					<SearchIcon aria-hidden="true" />
				</InputGroup.Addon>
				<InputGroup.Input
					bind:ref={searchInput}
					bind:value={search}
					onkeydown={onSearchKey}
					placeholder={m.home_search_placeholder()}
					aria-label={m.home_search_placeholder()}
				/>
				<InputGroup.Addon align="inline-end">
					<Kbd>/</Kbd>
				</InputGroup.Addon>
			</InputGroup.Root>
			<Button variant="outline" onclick={() => newApp()} title={m.home_add_app()}>
				<AddIcon class="size-4" /><span class="hidden sm:inline">{m.home_add_app()}</span>
			</Button>
			<Button variant={editing ? 'default' : 'outline'} onclick={() => (editing = !editing)}>
				<EditIcon class="size-4" /><span class="hidden sm:inline">{editing ? m.home_edit_done() : m.home_edit()}</span>
			</Button>
		</div>
	</header>

	{#if query}
		<section class="flex flex-col gap-3">
			{#if matches.length > 0}
				<div class={tileGrid}>
					{#each matches as tile (tile.id)}
						{@const dot = tileStatus(tile)}
						<AppTile
							{tile}
							status={dot.status}
							statusLabel={dot.label}
							onManage={tile.detected ? () => manage(tile) : undefined}
						/>
					{/each}
				</div>
			{/if}
			<a
				href={webSearch}
				target="_blank"
				rel="noopener noreferrer"
				class="flex items-center gap-2 self-start rounded-xl border border-border/60 bg-card/60 px-4 py-2.5 text-sm backdrop-blur-md transition-colors hover:border-primary/40"
			>
				<SearchIcon class="size-4 text-primary" />
				{m.home_search_web({ query: search.trim() })}
			</a>
		</section>
	{:else}
		{#if editing}
			<div class="flex flex-col gap-3 rounded-xl border border-dashed border-primary/40 bg-primary/5 px-4 py-3 text-sm">
				<span class="text-muted-foreground">{m.home_edit_hint()}</span>
				<div class="flex flex-wrap items-center gap-2">
					<WidgetAddIcon class="size-4 text-primary" />
					<span class="font-medium">{m.home_widgets()} :</span>
					{#each widgets as widget (widget.type)}
						<button
							type="button"
							class="rounded-full border px-3 py-1 text-xs transition-colors {widget.hidden
								? 'border-border/60 text-muted-foreground hover:border-primary/40'
								: 'border-primary/50 bg-primary/15 text-primary'}"
							aria-pressed={!widget.hidden}
							onclick={() => toggleWidget(widget.type)}
						>
							{{
								clock: m.home_widget_clock,
								weather: m.home_widget_weather,
								system: m.home_widget_system,
								containers: m.home_widget_containers,
								notes: m.home_widget_notes
							}[widget.type]()}
						</button>
					{/each}
				</div>
			</div>
		{/if}

		{#if shownWidgets.length > 0}
			<section class="grid grid-cols-1 gap-4 @xl:grid-cols-2 @6xl:grid-cols-4">
				{#each shownWidgets as widget (widget.type)}
					<Card variant="glass" class={widget.type === 'notes' ? '@xl:col-span-2' : ''}>
						<div class="h-full min-h-40 p-4">
							{#if widget.type === 'clock'}
								<ClockWidget />
							{:else if widget.type === 'weather'}
								<WeatherWidget weather={board?.weather} onChange={(weather) => save({ ...board, weather })} />
							{:else if widget.type === 'system'}
								<SystemWidget />
							{:else if widget.type === 'containers'}
								<ContainersWidget {containers} loading={containersQuery.isLoading} />
							{:else if widget.type === 'notes'}
								<NotesWidget notes={board?.notes ?? ''} onChange={(notes) => save({ ...board, notes })} />
							{/if}
						</div>
					</Card>
				{/each}
			</section>
		{/if}

		{#if nothingShown && !editing && !containersQuery.isLoading}
			<Card variant="glass">
				<div class="flex flex-col items-center gap-3 px-6 py-12 text-center">
					<h2 class="text-lg font-semibold">{m.home_empty_title()}</h2>
					<p class="max-w-md text-sm text-muted-foreground">{m.home_empty_text()}</p>
					<div class="flex gap-2">
						<Button onclick={() => newApp()}><AddIcon class="size-4" />{m.home_add_app()}</Button>
						{#if layout.hidden.length > 0}
							<Button variant="outline" onclick={() => (editing = true)}>{m.home_hidden_apps()} ({layout.hidden.length})</Button>
						{/if}
					</div>
				</div>
			</Card>
		{/if}

		{#each shownGroups as group, groupIndex (group.id)}
			{#if editing || group.tiles.length > 0}
				<section class="flex flex-col gap-3" aria-label={group.name}>
					<div class="flex items-center gap-2">
						{#if renaming === group.id}
							<!-- svelte-ignore a11y_autofocus -->
							<Input
								value={group.name}
								maxlength={64}
								autofocus
								class="h-8 w-64"
								aria-label={m.home_rename_group()}
								onblur={(event) => renameGroup(group, event.currentTarget.value)}
								onkeydown={(event) => {
									if (event.key === 'Enter') renameGroup(group, event.currentTarget.value);
									if (event.key === 'Escape') renaming = null;
								}}
							/>
						{:else}
							<button
								type="button"
								class="flex items-center gap-1.5 text-sm font-semibold tracking-wide text-muted-foreground uppercase transition-colors hover:text-foreground"
								aria-expanded={!group.collapsed}
								onclick={() => save(changeSection(board, layout.groups, group.id, { collapsed: !group.collapsed }))}
							>
								<ArrowDownIcon class="size-3.5 transition-transform {group.collapsed ? '-rotate-90' : ''}" />
								{group.name}
								<span class="text-xs font-normal normal-case">{group.tiles.length}</span>
							</button>
						{/if}
						{#if editing && renaming !== group.id}
							<div class="ml-1 flex items-center gap-0.5">
								<Button
									variant="ghost"
									size="icon"
									class="size-7"
									title={m.home_rename_group()}
									onclick={() => (renaming = group.id)}
								>
									<EditIcon class="size-3.5" />
								</Button>
								<Button
									variant="ghost"
									size="icon"
									class="size-7"
									title={m.home_move_group_up()}
									disabled={groupIndex === 0}
									onclick={() => save(moveSection(board, layout.groups, group.id, -1))}
								>
									<ArrowUpIcon class="size-3.5" />
								</Button>
								<Button
									variant="ghost"
									size="icon"
									class="size-7"
									title={m.home_move_group_down()}
									disabled={groupIndex === shownGroups.length - 1}
									onclick={() => save(moveSection(board, layout.groups, group.id, 1))}
								>
									<ArrowDownIcon class="size-3.5" />
								</Button>
								{#if group.id !== DEFAULT_SECTION_ID}
									<Button
										variant="ghost"
										size="icon"
										class="size-7"
										title={m.home_delete_group()}
										onclick={() => save(removeSection(board, layout.groups, group.id))}
									>
										<TrashIcon class="size-3.5" />
									</Button>
								{/if}
							</div>
						{/if}
					</div>

					{#if !group.collapsed || editing}
						<div
							class="{tileGrid} {editing ? 'min-h-28 rounded-2xl border border-dashed border-border/50 p-2' : ''}"
							role="list"
							ondragover={(event) => dragOverGroup(event, group)}
							ondrop={drop}
						>
							{#each group.tiles as tile (tile.id)}
								{@const dot = tileStatus(tile)}
								<div role="listitem" animate:flip={{ duration: 180 }} ondragover={(event) => dragOverTile(event, group, tile)}>
									<AppTile
										{tile}
										{editing}
										status={dot.status}
										statusLabel={dot.label}
										dragging={dragId === tile.id}
										onEdit={() => openApp(tile)}
										onManage={tile.detected ? () => manage(tile) : undefined}
										ondragstart={(event: DragEvent) => dragStart(event, tile)}
										ondragend={dragEnd}
									/>
								</div>
							{/each}
							{#if editing}
								<button
									type="button"
									class="flex aspect-square w-full flex-col items-center justify-center gap-2 rounded-2xl border border-dashed border-border/70 text-sm text-muted-foreground transition-colors hover:border-primary/50 hover:text-primary"
									onclick={() => newApp(group.id)}
								>
									<AddIcon class="size-7" />
									{m.home_add_app()}
								</button>
							{/if}
						</div>
					{/if}
				</section>
			{/if}
		{/each}

		{#if editing}
			<div class="flex">
				<Button variant="outline" onclick={addGroup}><AddIcon class="size-4" />{m.home_add_group()}</Button>
			</div>

			{#if layout.hidden.length > 0}
				<Card variant="glass">
					<div class="flex flex-col gap-3 p-4">
						<div>
							<h2 class="text-sm font-semibold">{m.home_hidden_apps()} ({layout.hidden.length})</h2>
							<p class="text-xs text-muted-foreground">{m.home_hidden_apps_hint()}</p>
						</div>
						<div class="grid grid-cols-4 gap-2 @2xl:grid-cols-6 @4xl:grid-cols-8 @6xl:grid-cols-12">
							{#each layout.hidden as tile (tile.id)}
								{@const dot = tileStatus(tile)}
								<div class="opacity-70 transition-opacity hover:opacity-100">
									<AppTile
										{tile}
										editing
										compact
										status={dot.status}
										statusLabel={dot.label}
										dragging={dragId === tile.id}
										onEdit={() => save(changeApp(board, tile.id, { hidden: false }))}
										ondragstart={(event: DragEvent) => dragStart(event, tile)}
										ondragend={dragEnd}
									/>
								</div>
							{/each}
						</div>
					</div>
				</Card>
			{/if}
		{/if}
	{/if}
</div>

<AppManageSheet
	bind:open={manageOpen}
	tile={manageTile}
	environmentId={LOCAL_DOCKER_ENVIRONMENT_ID}
	onEditTile={() => {
		manageOpen = false;
		if (manageTile) openApp(manageTile);
	}}
/>

<AppDialog
	bind:open={dialogOpen}
	tile={dialogTile}
	groups={layout.groups}
	section={dialogSection}
	onSave={saveApp}
	onHide={() => dialogTile && save(changeApp(board, dialogTile.id, { hidden: true }))}
	onReset={() => dialogTile && save(forgetApp(board, dialogTile.id))}
	onDelete={() => dialogTile && save(forgetApp(board, dialogTile.id))}
/>

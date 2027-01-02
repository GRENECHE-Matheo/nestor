<script lang="ts">
	import { resolve } from '$app/paths';
	import { page } from '$app/state';
	import { createQuery } from '@tanstack/svelte-query';
	import { onMount } from 'svelte';
	import { toast } from 'svelte-sonner';
	import { flip } from 'svelte/animate';

	import InstallNews from '#lib/components/install/install-news.svelte';
	import Nestor from '#lib/components/nestor/nestor.svelte';
	import SiteDrop from '#lib/components/site/site-drop.svelte';
	import { Button } from '#lib/components/ui/button/index.js';
	import { Card } from '#lib/components/ui/card/index.js';
	import * as InputGroup from '#lib/components/ui/input-group/index.js';
	import { Kbd } from '#lib/components/ui/kbd/index.js';
	import { IsMobile } from '#lib/hooks/is-mobile.svelte.js';
	import { isTouchDevice } from '#lib/hooks/is-touch-device.svelte.js';
	import { appFace } from '#lib/hooks/use-app-faces.svelte.js';
	import { useHomeGroups } from '#lib/hooks/use-home-groups.svelte.js';
	import { AddIcon, EditIcon, ExternalLinkIcon, SearchIcon, WidgetAddIcon } from '#lib/icons/index.js';
	import { m } from '#lib/paraglide/messages.js';
	import { containerInventoryQuery } from '#lib/query/containers.js';
	import { appReferencesQuery, projectBackupsOverviewQuery } from '#lib/query/projects.js';
	import { LOCAL_DOCKER_ENVIRONMENT_ID } from '#lib/stores/environment.store.svelte.js';
	import userStore from '#lib/stores/user-store.svelte.js';
	import type { HomeBoard, HomeWidgetType } from '#lib/types/user.js';
	import { appBackupLabel, urgency } from '#lib/utils/app-backups.js';
	import { canReachAccessSurfaceUrl, hasPermission, isGlobalAdmin } from '#lib/utils/auth.js';
	import {
		buildHome,
		changeApp,
		changeSection,
		DEFAULT_SECTION_ID,
		detectApps,
		forgetApp,
		homeWidgets,
		iconCatalog,
		newId,
		probe,
		swapSections,
		type HomeGroup,
		type HomeTile
	} from '#lib/utils/home-board.svelte.js';
	import { interfaceMode } from '#lib/utils/interface-mode.svelte.js';
	import { matchesShortcutEvent } from '#lib/utils/navigation.js';
	import { saveUserPreferences } from '#lib/utils/user-preferences.js';

	import AppDialog, { type AppDialogResult } from './components/app-dialog.svelte';
	import AppManageSheet from './components/app-manage-sheet.svelte';
	import AppTile, { type TileStatus } from './components/app-tile.svelte';
	import BackupNotice from './components/backup-notice.svelte';
	import ClockWidget from './components/clock-widget.svelte';
	import ContainersWidget from './components/containers-widget.svelte';
	import GroupDialog from './components/group-dialog.svelte';
	import GroupHeader from './components/group-header.svelte';
	import NotesWidget from './components/notes-widget.svelte';
	import RemoteNotice from './components/remote-notice.svelte';
	import SystemWidget from './components/system-widget.svelte';
	import TrialDialog from './components/trial-dialog.svelte';
	import UsageNotice from './components/usage-notice.svelte';
	import WeatherWidget from './components/weather-widget.svelte';

	const isMobile = new IsMobile();

	onMount(() => void iconCatalog.load());

	// --- Data ---------------------------------------------------------------------------------------

	const catalogue = resolve('/(app)/projects/templates');
	const canBrowse = $derived(canReachAccessSurfaceUrl(page.data['permissionsManifest'], catalogue, userStore.current));
	const canSeeContainers = $derived(hasPermission('containers:list', LOCAL_DOCKER_ENVIRONMENT_ID));
	const containersQuery = createQuery(() => ({
		...containerInventoryQuery(LOCAL_DOCKER_ENVIRONMENT_ID),
		enabled: canSeeContainers,
		refetchInterval: 15_000
	}));
	const containers = $derived(canSeeContainers ? (containersQuery.data?.data ?? []) : []);

	const board = $derived(userStore.current?.preferences?.homeBoard);
	const references = createQuery(() => appReferencesQuery(LOCAL_DOCKER_ENVIRONMENT_ID));
	const archived = $derived(
		new Set((references.data ?? []).filter((p) => p.isArchived).map((p) => p.composeProjectName || p.name))
	);
	const detected = $derived(
		detectApps(containers, page.url.hostname, page.url.origin, m.home_games_group()).filter(
			(app) => !app.project || !archived.has(app.project)
		)
	);
	const homeGroups = useHomeGroups({
		layout: () => layout,
		apps: () => references.data,
		onTooSmall: (group, tile) => openGroup(group, [tile.id], m.home_group_too_small({ group: group.name, app: tile.name }))
	});
	const layout = $derived(buildHome(homeGroups.loading ? [] : detected, board, m.home_apps_group(), homeGroups.spaces));
	const widgets = $derived(
		homeWidgets(board).filter((widget) => {
			// The tiles already say it all to someone who only uses apps.
			if (widget.type === 'containers') return canSeeContainers && interfaceMode.adjustable;
			return widget.type !== 'system' || hasPermission('system:read', LOCAL_DOCKER_ENVIRONMENT_ID);
		})
	);
	const shownWidgets = $derived(widgets.filter((widget) => !widget.hidden));

	const attention = $derived(
		layout.tiles.find(
			(tile) => !tile.hidden && tile.detected?.container.health === 'unhealthy' && tile.detected.container.state === 'running'
		)
	);
	const backupsPage = resolve('/(app)/backups');
	const canSeeBackups = $derived(canReachAccessSurfaceUrl(page.data['permissionsManifest'], backupsPage, userStore.current));
	const backups = createQuery(() => ({
		...projectBackupsOverviewQuery(LOCAL_DOCKER_ENVIRONMENT_ID),
		enabled: interfaceMode.simple && canSeeBackups,
		refetchInterval: 60_000
	}));
	/** Several apps of a group can be backed up and brought back together. */
	function groupBackups(group: HomeGroup): string | undefined {
		if (!canSeeBackups || group.id === DEFAULT_SECTION_ID) return undefined;
		const projects = new Set((references.data ?? []).map((p) => p.composeProjectName || p.name));
		const apps = new Set(group.tiles.flatMap((tile) => tile.detected?.project ?? []).filter((name) => projects.has(name)));
		return apps.size > 1 ? resolve(`/(app)/backups?group=${encodeURIComponent(group.id)}`) : undefined;
	}
	function appName(projectId: string, projectName: string): string {
		const project = references.data?.find((p) => p.id === projectId);
		const composeName = project?.composeProjectName || project?.name || projectName;
		return appFace(
			layout.tiles.filter((tile) => tile.detected?.project === composeName),
			projectName
		).name;
	}
	const unsaved = $derived.by(() => {
		const app = (backups.data?.apps ?? [])
			.filter((app) => urgency(app) > 0)
			.toSorted((one, other) => urgency(other) - urgency(one))[0];
		return app && { app, name: appName(app.projectId, app.projectName) };
	});
	const guidePose = $derived.by(() => {
		if (editing) return 'take';
		if (attention || unsaved) return 'oops';
		return 'wave';
	});
	const unavailable = $derived(canSeeContainers && containersQuery.isError);

	function save(next: HomeBoard) {
		void saveUserPreferences({ homeBoard: next });
	}

	// --- Greeting -----------------------------------------------------------------------------------

	const greeting = $derived.by(() => {
		const hour = new Date().getHours();
		let base = m.dashboard_greeting_evening();
		if (hour >= 5 && hour < 12) base = m.dashboard_greeting_morning();
		else if (hour >= 12 && hour < 18) base = m.dashboard_greeting_afternoon();
		const name = userStore.current?.displayName?.trim() || userStore.current?.username?.trim();
		return name
			? m.dashboard_greeting_with_name({ greeting: base, name })
			: m.dashboard_greeting_without_name({ greeting: base });
	});

	// --- Status dots --------------------------------------------------------------------------------

	// Apps added by hand are checked from this browser: it tells whether *you* can reach them.
	let reachable = $state<Record<string, boolean>>({});
	function canProbe(url: string | null): url is string {
		return !!url && (/^https:\/\//i.test(url) || (page.url.protocol === 'http:' && /^http:\/\//i.test(url)));
	}

	const probeTargets = $derived(
		JSON.stringify(
			[
				...new Set(layout.tiles.filter((tile) => tile.manual && !tile.hidden && canProbe(tile.url)).map((tile) => tile.url!))
			].toSorted()
		)
	);
	$effect(() => {
		const urls = JSON.parse(probeTargets) as string[];
		if (urls.length === 0) return;
		let stopped = false;
		let pending = false;
		const run = async () => {
			if (document.hidden || pending) return;
			pending = true;
			const results = await Promise.all(urls.map(async (url) => [url, await probe(url)] as const));
			pending = false;
			if (!stopped) reachable = Object.fromEntries(results);
		};
		void run();
		const timer = setInterval(run, 60_000);
		document.addEventListener('visibilitychange', run);
		return () => {
			stopped = true;
			document.removeEventListener('visibilitychange', run);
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
		if (!canProbe(tile.url)) return { status: 'none' };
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
		const target = matches[0];
		if (target?.detected) manage(target);
		else if (target?.url) window.open(target.url, '_blank', 'noopener,noreferrer');
		else if (target) openApp(target);
		else if (!interfaceMode.simple) window.open(webSearch, '_blank', 'noopener,noreferrer');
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
		if (manageOpen && !manageTile && !containersQuery.isFetching) manageOpen = false;
	});
	/** The website whose panel is open: a folder dropped then is its new version. */
	const managedSite = $derived.by(() => {
		const app = manageOpen ? manageTile : null;
		if (!app?.detected?.site) return undefined;
		const project = references.data?.find((p) => (p.composeProjectName || p.name) === app.detected?.project);
		return project && { projectId: project.id, name: app.name };
	});

	$effect(() => {
		const request = interfaceMode.requestedApp;
		if (!request || containersQuery.isLoading || homeGroups.loading) return;
		const tile = layout.tiles.find((item) => item.id === request.tileId && !item.hidden);
		const found = tile?.detected?.container.id === request.containerId;
		// What is shown first may date from before the app was installed.
		if (!found && containersQuery.isFetching) return;
		interfaceMode.requestedApp = null;
		if (request.userId !== userStore.current?.id || !canSeeContainers) return;
		if (containersQuery.isError || !tile || !found) {
			toast.error(m.app_no_longer_available());
			return;
		}
		manage(tile);
	});

	// --- Editing ------------------------------------------------------------------------------------

	let editing = $state(false);
	let droppedUrl = $state('');
	let dialogOpen = $state(false);
	let dialogTile = $state<HomeTile | null>(null);
	let dialogSection = $state(DEFAULT_SECTION_ID);

	function openApp(tile: HomeTile) {
		dialogTile = tile;
		dialogSection = tile.section;
		dialogOpen = true;
	}

	function newApp(section = DEFAULT_SECTION_ID, url = '') {
		droppedUrl = url;
		dialogTile = null;
		dialogSection = section;
		dialogOpen = true;
	}

	function dropLink(event: DragEvent) {
		if (pickedUp || !event.dataTransfer) return;
		event.preventDefault();
		const uri = event.dataTransfer
			.getData('text/uri-list')
			.split(/\r?\n/)
			.find((line) => line && !line.startsWith('#'));
		const text = (uri || event.dataTransfer.getData('text/plain')).trim();
		if (/^https?:\/\//i.test(text)) newApp(DEFAULT_SECTION_ID, text);
	}

	function saveApp({ section, ...change }: AppDialogResult) {
		if (!dialogTile) {
			save(changeApp(board, newId('m-'), { ...change, section, manual: true }));
			return;
		}
		save(changeApp(board, dialogTile.id, { ...change, hidden: false }));
		if (section && section !== dialogTile.section) moveTo(dialogTile, section);
	}

	function toggleWidget(type: HomeWidgetType) {
		save({
			...board,
			widgets: homeWidgets(board).map((widget) => (widget.type === type ? { ...widget, hidden: !widget.hidden } : widget))
		});
	}

	// --- Groups -------------------------------------------------------------------------------------

	let groupWindow = $state.raw<{ group: HomeGroup | null; preset: string[]; notice?: string }>();
	let groupWindowOpen = $state(false);
	let newGroupId = $state('');
	// The one just made here, or the one another page leads to.
	const soughtGroupId = $derived(page.url.searchParams.get('group') || newGroupId);
	let reachedGroupId = '';

	/** Brings a group into view once: the page then stays where the person scrolls it. */
	function reach(section: HTMLElement, groupId: string) {
		if (groupId !== soughtGroupId || groupId === reachedGroupId) return;
		reachedGroupId = groupId;
		const center = () => section.scrollIntoView({ block: 'center', behavior: 'smooth' });
		center();
		// What stands above it may still be loading, and push it away.
		const settling = new ResizeObserver(center);
		settling.observe(section.parentElement!);
		const events = ['wheel', 'touchstart', 'pointerdown', 'keydown'];
		const stop = () => {
			settling.disconnect();
			for (const event of events) window.removeEventListener(event, stop);
		};
		for (const event of events) window.addEventListener(event, stop, { passive: true });
		setTimeout(stop, 4000);
	}

	let trialGroupId = $state('');
	let trialOpen = $state(false);
	const trialGroup = $derived(layout.groups.find((group) => group.id === trialGroupId && group.space?.trialEndsAt));

	function openGroup(group: HomeGroup | null, preset: string[] = [], notice?: string) {
		groupWindow = { group, preset, notice };
		groupWindowOpen = true;
	}

	function moveTo(tile: HomeTile, groupId: string) {
		const target = layout.groups.find((group) => group.id === groupId);
		if (target) void homeGroups.move(tile, target);
	}

	// --- Drag and drop ------------------------------------------------------------------------------

	const NEW_GROUP = 'new';
	let dragId = $state<string | null>(null);
	let dropTarget = $state<{ section: string; index: number } | null>(null);
	// The tile picked up, known before the page shows the drag: a quick flick is over an instant later.
	let pickedUp: string | null = null;
	const dragged = $derived(dragId ? layout.tiles.find((tile) => tile.id === dragId) : undefined);

	/** Where a tile is now: nowhere if it is hidden. */
	function placeOf(tile: HomeTile) {
		const index = layout.groups.find((group) => group.id === tile.section)?.tiles.findIndex((item) => item.id === tile.id) ?? -1;
		return index < 0 ? null : { section: tile.section, index };
	}

	/** The tiles of a group once this one has landed in it. */
	function landed(group: HomeGroup, tile: HomeTile, index: number): HomeTile[] {
		const tiles = group.tiles.filter((other) => other.id !== tile.id);
		tiles.splice(Math.min(index, tiles.length), 0, tile);
		return tiles;
	}

	const shownGroups = $derived.by(() => {
		const tile = dragged;
		const target = dropTarget;
		const shown = layout.groups.filter((group) => editing || group.made || group.tiles.length > 0);
		if (!tile) return shown;
		// An app can always be taken out of its group.
		const outside = layout.groups.find((group) => group.id === DEFAULT_SECTION_ID)!;
		if (!shown.includes(outside)) shown.push(outside);
		// The dragged tile keeps its place, dimmed, and also shows where it would land. An empty group only lights up: a drop
		// is lost when what is under the pointer goes away.
		return shown.map((group) =>
			group.id === target?.section && (editing || group.tiles.length > 0)
				? { ...group, tiles: landed(group, tile, target.index) }
				: group
		);
	});

	const newGroupVariant = $derived.by(() => {
		if (dropTarget?.section === NEW_GROUP) return 'default';
		return dragged ? 'outline' : 'ghost';
	});

	function dragStart(event: DragEvent, tile: HomeTile) {
		event.dataTransfer?.setData('text/plain', tile.id);
		if (event.dataTransfer) event.dataTransfer.effectAllowed = 'move';
		pickedUp = tile.id;
		dropTarget = null;
		// A page that changes before the browser has started the drag cancels it.
		setTimeout(() => {
			if (pickedUp !== tile.id) return;
			dragId = tile.id;
			dropTarget ??= placeOf(tile);
		});
	}

	function dragOverTile(event: DragEvent, group: HomeGroup, tile: HomeTile) {
		if (!pickedUp) return;
		event.preventDefault();
		event.stopPropagation();
		if (tile.id === pickedUp) {
			// Over where it would land already, or back over its own place.
			if (dropTarget?.section !== group.id) dropTarget = placeOf(tile);
			return;
		}
		const others = group.tiles.filter((other) => other.id !== pickedUp);
		const rect = (event.currentTarget as HTMLElement).getBoundingClientRect();
		const index = others.findIndex((other) => other.id === tile.id) + (event.clientX > rect.left + rect.width / 2 ? 1 : 0);
		if (dropTarget?.section !== group.id || dropTarget.index !== index) dropTarget = { section: group.id, index };
	}

	/** Anywhere else in a group is its end, except between two tiles: the place found over them still holds. */
	function dragOverGroup(event: DragEvent, group: HomeGroup) {
		if (!pickedUp) return;
		event.preventDefault();
		const last = (event.currentTarget as HTMLElement).querySelector('[role="listitem"]:last-of-type')?.getBoundingClientRect();
		const past = last && (event.clientY > last.bottom || (event.clientY > last.top && event.clientX > last.right));
		if (dropTarget?.section === group.id && !past) return;
		const count = group.tiles.filter((tile) => tile.id !== pickedUp).length;
		if (dropTarget?.section !== group.id || dropTarget.index !== count) dropTarget = { section: group.id, index: count };
	}

	function dragOverNewGroup(event: DragEvent) {
		if (!pickedUp) return;
		event.preventDefault();
		event.stopPropagation();
		if (dropTarget?.section !== NEW_GROUP) dropTarget = { section: NEW_GROUP, index: 0 };
	}

	function drop(event: DragEvent) {
		if (!pickedUp) return;
		event.preventDefault();
		event.stopPropagation();
		const tile = layout.tiles.find((item) => item.id === pickedUp);
		const place = dropTarget;
		dragEnd();
		if (!tile || !place) return;
		if (place.section === NEW_GROUP) {
			openGroup(null, [tile.id]);
			return;
		}
		const target = layout.groups.find((group) => group.id === place.section);
		const order = target && landed(target, tile, place.index).map((item) => item.id);
		if (order && order.join() !== target.tiles.map((item) => item.id).join()) void homeGroups.move(tile, target, order);
	}

	function dragEnd() {
		pickedUp = null;
		dragId = null;
		dropTarget = null;
	}

	const nothingShown = $derived(layout.groups.every((group) => group.tiles.length === 0));
	// Fixed column counts, like Homarr's board (10 columns on a wide screen).
	const tileGrid = 'grid grid-cols-3 gap-3 @md:grid-cols-4 @2xl:grid-cols-6 @4xl:grid-cols-8 @6xl:grid-cols-10';
</script>

{#snippet widgetCards()}
	{#if shownWidgets.length > 0}
		<section class="grid grid-cols-1 gap-4 @xl:grid-cols-2 @6xl:grid-cols-4 mobile-layout:gap-3">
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
{/snippet}

<!-- The pointer only moves again once a drag is over: some browsers do not say so when the dragged tile has changed places. -->
<svelte:window onkeydown={onWindowKey} onpointermove={() => dragId && dragEnd()} />

<SiteDrop target={managedSite} onTake={() => (manageOpen = false)} />

<div class="@container flex w-full flex-col gap-6 p-4 pb-16 md:p-6 lg:p-8 mobile-layout:gap-5 mobile-layout:p-0">
	<header class="flex flex-col gap-4 @6xl:flex-row @6xl:items-center @6xl:justify-between mobile-layout:gap-3">
		<div class="flex flex-wrap items-center justify-between gap-3">
			<h1 class="min-w-0 text-2xl font-semibold tracking-tight wrap-anywhere md:text-3xl mobile-layout:text-xl">{greeting}</h1>
			{#if interfaceMode.adjustable}
				<div
					class="inline-flex rounded-full border bg-muted/40 p-1 mobile-layout:border-0 mobile-layout:bg-(--m3-surface-container-high)"
					role="group"
					aria-label={m.welcome_mode_question()}
				>
					{#each [true, false] as simple (simple)}
						<button
							type="button"
							class="rounded-full px-3 py-1 text-xs font-medium text-muted-foreground transition-colors hover:text-foreground aria-pressed:bg-background aria-pressed:text-foreground aria-pressed:shadow-sm mobile-layout:aria-pressed:bg-(--m3-active-pill) mobile-layout:aria-pressed:text-primary mobile-layout:aria-pressed:shadow-none"
							aria-pressed={interfaceMode.simple === simple}
							onclick={() => {
								if (interfaceMode.simple !== simple) void interfaceMode.setSimple(simple);
							}}
						>
							{simple ? m.welcome_simple_title() : m.welcome_advanced_title()}
						</button>
					{/each}
				</div>
			{/if}
		</div>
		<div class="flex w-full items-center gap-2 @6xl:w-auto">
			<InputGroup.Root class="min-w-0 flex-1 @6xl:w-72 @6xl:flex-none mobile-layout:h-12">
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
				<InputGroup.Addon align="inline-end" class="mobile-layout:hidden">
					<Kbd>/</Kbd>
				</InputGroup.Addon>
			</InputGroup.Root>
			{#if canBrowse}
				<Button
					href={catalogue}
					size={isMobile.current ? 'icon' : 'default'}
					aria-label={m.nav_add_app()}
					title={m.nav_add_app()}
					class="mobile-layout:size-12"
				>
					<AddIcon class="size-4 mobile-layout:size-5" /><span class="hidden sm:inline">{m.nav_add_app()}</span>
				</Button>
			{/if}
			{#if !interfaceMode.simple || query}
				<Button
					variant={isMobile.current ? 'secondary' : 'outline'}
					size="icon"
					onclick={() => newApp()}
					title={m.add_shortcut()}
					aria-label={m.add_shortcut()}
					class="mobile-layout:size-12"
				>
					<ExternalLinkIcon class="size-4" />
				</Button>
			{/if}
			<Button
				aria-label={editing ? m.home_edit_done() : m.home_edit()}
				variant={editing ? 'default' : isMobile.current ? 'secondary' : 'outline'}
				size={isMobile.current ? 'icon' : 'default'}
				onclick={() => (editing = !editing)}
				class="mobile-layout:size-12"
			>
				<EditIcon class="size-4" /><span class="hidden sm:inline">{editing ? m.home_edit_done() : m.home_edit()}</span>
			</Button>
		</div>
	</header>

	{#if unavailable}
		<div class="flex flex-wrap items-center gap-3 rounded-xl border border-warning/40 bg-warning/5 p-3 text-sm" role="alert">
			<Nestor pose="oops" size={44} />
			<span class="flex-1">{m.cannot_refresh_apps()}</span>
			<Button size="sm" variant="outline" disabled={containersQuery.isFetching} onclick={() => void containersQuery.refetch()}
				>{m.common_retry()}</Button
			>
		</div>
	{/if}
	<InstallNews />
	<BackupNotice />
	<RemoteNotice />
	<UsageNotice {appName} />
	{#if interfaceMode.simple && !query && (interfaceMode.adjustable || editing || attention)}
		<div
			class="flex flex-wrap items-center gap-3 rounded-2xl border border-primary/20 bg-linear-to-r from-primary/10 to-card/60 px-4 py-3 mobile-layout:rounded-3xl mobile-layout:border-0 mobile-layout:bg-(--m3-surface-container)"
		>
			<Nestor pose={guidePose} size={58} animate="hover" />
			<div class="min-w-40 flex-1 text-sm wrap-anywhere">
				{#if editing}
					<p class="font-medium">{m.home_edit_hint()}</p>
				{:else if attention && !unavailable}
					<p class="font-medium">{m.app_reports_trouble({ name: attention.name })}</p>
					<Button size="inline" variant="link" onclick={() => attention && manage(attention)}
						>{m.home_manage_app({ name: attention.name })}</Button
					>
				{:else if unsaved}
					<p class="font-medium">{unsaved.name}</p>
					<p class="text-muted-foreground">{appBackupLabel(unsaved.app)}</p>
					<Button size="inline" variant="link" href={resolve(`/(app)/backups?app=${encodeURIComponent(unsaved.app.projectId)}`)}
						>{m.app_backups_see()}</Button
					>
				{:else}
					<p class="font-medium">{m.shortcut_guide()}</p>
					{#if interfaceMode.adjustable}
						<button
							type="button"
							class="text-xs text-muted-foreground hover:underline"
							onclick={() => (interfaceMode.assistant = true)}>{m.interface_assistant()}</button
						>
					{/if}
				{/if}
			</div>
			<button
				type="button"
				class="flex min-h-11 items-center gap-2 rounded-xl border border-dashed border-primary/50 bg-background/50 px-4 text-sm font-medium hover:bg-primary/10 mobile-layout:w-full mobile-layout:justify-center mobile-layout:rounded-full mobile-layout:border-0 mobile-layout:bg-(--m3-active-pill) mobile-layout:text-primary"
				ondragover={(event) => {
					if (!pickedUp) event.preventDefault();
				}}
				ondrop={dropLink}
				onclick={() => newApp()}
			>
				<ExternalLinkIcon class="size-4 text-primary" />{m.add_or_drop_link()}
			</button>
		</div>
	{/if}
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
							onEdit={() => (tile.url ? manage(tile) : openApp(tile))}
						/>
					{/each}
				</div>
			{/if}
			<a
				href={webSearch}
				target="_blank"
				rel="noopener noreferrer"
				class="flex items-center gap-2 self-start rounded-xl border border-border/60 bg-card px-4 py-2.5 text-sm transition-colors hover:border-primary/40"
			>
				<SearchIcon class="size-4 text-primary" />
				{m.home_search_web({ query: search.trim() })}
			</a>
		</section>
	{:else}
		{#if editing}
			<div class="flex flex-col gap-3 rounded-xl border border-dashed border-primary/40 bg-primary/5 px-4 py-3 text-sm">
				{#if canSeeContainers}
					<div class="flex flex-wrap items-center gap-3">
						<Button
							size="sm"
							variant={board?.showAll ? 'outline' : 'default'}
							aria-pressed={!!board?.showAll}
							onclick={() => save({ ...board, showAll: !board?.showAll })}
							>{board?.showAll ? m.apps_auto_stop() : m.apps_manage_all()}</Button
						>
						<p class="min-w-48 flex-1 text-xs text-muted-foreground">
							{board?.showAll ? m.apps_auto_stop_hint() : m.apps_auto_hint()}
						</p>
					</div>
				{/if}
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
								containers: interfaceMode.simple ? m.home_apps_group : m.home_widget_containers,
								notes: m.home_widget_notes
							}[widget.type]()}
						</button>
					{/each}
				</div>
			</div>
		{/if}

		<!-- Someone who only uses apps finds them first. -->
		{#if interfaceMode.adjustable}{@render widgetCards()}{/if}

		{#if nothingShown && !unavailable && !editing && !containersQuery.isLoading}
			<Card variant="glass">
				<div class="flex flex-col items-center gap-3 px-6 py-12 text-center">
					<h2 class="text-lg font-semibold">{m.home_empty_title()}</h2>
					<p class="max-w-md text-sm text-muted-foreground">{m.home_empty_text()}</p>
					{#if isGlobalAdmin()}
						<Button variant="link" size="inline" href={resolve('/(app)/backups?recover=1')}>{m.old_server_button()}</Button>
					{/if}
					<div class="flex gap-2">
						<Button onclick={() => newApp()}><AddIcon class="size-4" />{m.add_shortcut()}</Button>
						{#if layout.hidden.length > 0}
							<Button variant="outline" onclick={() => (editing = true)}>{m.home_hidden_apps()} ({layout.hidden.length})</Button>
						{/if}
					</div>
				</div>
			</Card>
		{/if}

		{#each shownGroups as group, groupIndex (group.id)}
			{@const editable = homeGroups.canEdit(group)}
			{@const landing = !!dragId && dropTarget?.section === group.id}
			<section
				class="flex flex-col gap-3 {homeGroups.managed && group.space
					? 'rounded-2xl border border-primary/25 bg-primary/5 p-3'
					: ''}"
				aria-label={group.name}
				{@attach (section) => reach(section, group.id)}
				ondragover={(event) => dragOverGroup(event, group)}
				ondrop={drop}
			>
				<div class="flex flex-wrap items-center justify-between gap-2">
					<GroupHeader
						{group}
						{editable}
						backupsHref={groupBackups(group)}
						first={groupIndex === 0}
						last={groupIndex === shownGroups.length - 1}
						busy={homeGroups.isBusy(group.id)}
						onToggle={() => save(changeSection(board, layout.groups, group.id, { collapsed: !group.collapsed }))}
						onEdit={() => openGroup(group)}
						onTrial={() => {
							trialGroupId = group.id;
							trialOpen = true;
						}}
						onMove={(step) => save(swapSections(board, layout.groups, group.id, shownGroups[groupIndex + step]!.id))}
						onRemove={() => homeGroups.remove(group)}
					/>
					{#if groupIndex === 0}
						<Button
							size="sm"
							variant={newGroupVariant}
							class="ml-auto mobile-layout:h-10"
							onclick={() => openGroup(null)}
							ondragover={dragOverNewGroup}
							ondrop={drop}
						>
							<AddIcon class="size-4" />{m.home_add_group()}
						</Button>
					{/if}
				</div>

				{#if !group.collapsed || editing || landing}
					{#if editing || group.tiles.length > 0}
						<div class="{tileGrid} {editing ? 'min-h-28 rounded-2xl border border-dashed border-border/50 p-2' : ''}" role="list">
							{#each group.tiles as tile (tile.id)}
								{@const dot = tileStatus(tile)}
								<div role="listitem" animate:flip={{ duration: 180 }} ondragover={(event) => dragOverTile(event, group, tile)}>
									<AppTile
										{tile}
										{editing}
										status={dot.status}
										statusLabel={dot.label}
										dragging={dragId === tile.id}
										draggable={editing || !isTouchDevice.current}
										onEdit={() => (!editing && tile.url ? manage(tile) : openApp(tile))}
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
									{m.add_shortcut()}
								</button>
							{/if}
						</div>
					{:else}
						<div
							class="flex min-h-20 flex-wrap items-center justify-center gap-x-2 gap-y-1 rounded-2xl border border-dashed p-4 text-sm transition-colors {landing
								? 'border-primary bg-primary/10 text-primary-text'
								: 'border-border/70 text-muted-foreground'}"
						>
							{#if dragged}
								{m.spaces_drop_here()}
							{:else}
								{m.home_group_empty()}
								{#if editable}
									<Button size="inline" variant="link" onclick={() => openGroup(group)}>{m.home_group_choose_apps()}</Button>
								{/if}
							{/if}
						</div>
					{/if}
				{/if}
			</section>
		{/each}

		{#if !interfaceMode.adjustable}{@render widgetCards()}{/if}

		{#if editing}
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
	references={references.data}
	referenceError={references.isError}
	tile={manageTile}
	status={manageTile ? tileStatus(manageTile) : undefined}
	environmentId={LOCAL_DOCKER_ENVIRONMENT_ID}
	groups={layout.groups}
	moving={!!manageTile && homeGroups.isBusy(manageTile.section)}
	onMove={(groupId) => manageTile && moveTo(manageTile, groupId)}
	onNewGroup={() => {
		if (!manageTile) return;
		manageOpen = false;
		openGroup(null, [manageTile.id]);
	}}
	onHide={() => {
		if (!manageTile) return;
		manageOpen = false;
		save(changeApp(board, manageTile.id, { hidden: true }));
	}}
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
	initialUrl={droppedUrl}
	onSave={saveApp}
	onHide={() => dialogTile && save(changeApp(board, dialogTile.id, { hidden: true }))}
	onReset={() => dialogTile && save(forgetApp(board, dialogTile.id))}
	onDelete={() => dialogTile && save(forgetApp(board, dialogTile.id))}
/>

{#key trialGroupId}
	{#if trialGroup}
		<TrialDialog
			bind:open={trialOpen}
			group={trialGroup}
			original={(projectId) => {
				const project = references.data?.find((item) => item.id === projectId);
				return project && appName(project.id, project.name);
			}}
			onSetDays={(days) => homeGroups.setTrial(trialGroup, days)}
			onDelete={() => homeGroups.removeTrial(trialGroup)}
		/>
	{/if}
{/key}

{#key groupWindow}
	{#if groupWindow}
		{@const { group, preset, notice } = groupWindow}
		<GroupDialog
			bind:open={groupWindowOpen}
			{group}
			{layout}
			{preset}
			{notice}
			canShare={homeGroups.canShare(group)}
			onSave={async (draft) => {
				const id = await homeGroups.update(group, draft);
				if (!group) newGroupId = id;
			}}
		/>
	{/if}
{/key}

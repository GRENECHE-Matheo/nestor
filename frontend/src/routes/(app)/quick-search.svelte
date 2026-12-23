<script lang="ts">
	import { page } from '$app/state';
	import { createQuery } from '@tanstack/svelte-query';
	import { mode } from 'mode-watcher';

	import * as Command from '#lib/components/ui/command/index.js';
	import {
		getAvailableMobileNavItems,
		getNavigationTitleForPath,
		navigationItems,
		type NavigationItem
	} from '#lib/config/navigation-config.js';
	import { HomeIcon, SearchIcon, SettingsIcon } from '#lib/icons/index.js';
	import { m } from '#lib/paraglide/messages.js';
	import { containerInventoryQuery } from '#lib/query/containers.js';
	import { resourceSearchQuery } from '#lib/query/search.js';
	import { settingsCategoriesQuery } from '#lib/query/settings.js';
	import settingsStore from '#lib/stores/config-store.svelte.js';
	import { environmentStore, LOCAL_DOCKER_ENVIRONMENT_ID } from '#lib/stores/environment.store.svelte.js';
	import userStore from '#lib/stores/user-store.svelte.js';
	import type { PodmanStatus } from '#lib/types/podman.js';
	import type { PermissionsManifest } from '#lib/types/role.js';
	import type { User } from '#lib/types/user.js';
	import { extractApiErrorMessage } from '#lib/utils/api.js';
	import { canReachAccessSurfaceUrl, hasPermission } from '#lib/utils/auth.js';
	import { environmentName } from '#lib/utils/environments.js';
	import { buildHome, detectApps, iconCatalog } from '#lib/utils/home-board.svelte.js';
	import { interfaceMode } from '#lib/utils/interface-mode.svelte.js';
	import { formatShortcutKeys, matchesShortcutEvent } from '#lib/utils/navigation.js';
	import { debounced } from '#lib/utils/ws.js';

	import { excludedSearchEnvironments, resourceTypes, searchableResourceTypes } from './quick-search-resources';

	let {
		open = $bindable(false),
		user,
		permissionsManifest,
		swarmEnabled,
		podmanStatuses
	}: {
		open?: boolean;
		user: User | null | undefined;
		permissionsManifest: PermissionsManifest | null | undefined;
		swarmEnabled: boolean | undefined;
		podmanStatuses: Record<string, PodmanStatus>;
	} = $props();

	let query = $state('');
	let resourceSearch = $state('');
	const setResourceSearch = debounced((value: string) => (resourceSearch = value), 300);

	function setOpen(value: boolean) {
		open = value;
		if (value) return;
		query = '';
		resourceSearch = '';
		setResourceSearch('');
	}

	function setQuery(value: string) {
		query = value;
		setResourceSearch(value.trim());
	}

	const pages = $derived(
		getAvailableMobileNavItems({ swarmEnabled, podmanStatuses, user: user ?? null, accessManifest: permissionsManifest })
	);

	const categoriesQuery = createQuery(() => ({ ...settingsCategoriesQuery(), enabled: open }));

	// The apps of the home page, so Ctrl+K opens them from anywhere.
	const appsQuery = createQuery(() => ({
		...containerInventoryQuery(LOCAL_DOCKER_ENVIRONMENT_ID),
		enabled: open && hasPermission('containers:list', LOCAL_DOCKER_ENVIRONMENT_ID)
	}));
	const apps = $derived(
		open
			? buildHome(
					detectApps(appsQuery.data?.data ?? [], page.url.hostname, page.url.origin, m.home_games_group()),
					userStore.current?.preferences?.homeBoard,
					m.home_apps_group()
				).groups.flatMap((group) => group.tiles.flatMap((tile) => (tile.url ? [{ ...tile, url: tile.url }] : [])))
			: []
	);
	$effect(() => {
		if (open) void iconCatalog.load();
	});
	const settings = $derived(
		(categoriesQuery.data ?? [])
			.filter(
				(category) =>
					!permissionsManifest?.accessSurfaces?.length || canReachAccessSurfaceUrl(permissionsManifest, category.url, user)
			)
			.flatMap((category) => category.settings.map((setting) => ({ category, setting })))
	);

	const activeTypes = $derived(
		interfaceMode.adjustable
			? searchableResourceTypes({
					swarm: !!swarmEnabled,
					podman: environmentStore.shown.some((env) => podmanStatuses[env.id]),
					podmanQuadlets: environmentStore.shown.some((env) => podmanStatuses[env.id]?.quadletsSupported),
					user,
					accessManifest: permissionsManifest
				})
			: []
	);
	const resourcesQuery = createQuery(() => ({
		...resourceSearchQuery(environmentStore.shownKey, environmentStore.shown, resourceSearch, activeTypes),
		enabled: open && resourceSearch.length > 0 && activeTypes.length > 0
	}));
	const found = $derived(resourceSearch ? resourcesQuery.data : undefined);
	const excludedEnvironments = $derived(found ? excludedSearchEnvironments(environmentStore.shown, activeTypes) : []);
	const resourceGroups = $derived(
		Object.entries(resourceTypes).flatMap(([name, type]) => {
			const items = (found?.results ?? []).flatMap((result) => {
				if (result.type !== name) return [];
				const href = type.href(result, { user, accessManifest: permissionsManifest });
				return href ? [{ result, href }] : [];
			});
			return items.length > 0 ? [{ name, type, items }] : [];
		})
	);
	const searchError = $derived(resourcesQuery.error ?? categoriesQuery.error);

	function sectionLabel(item: NavigationItem): string | undefined {
		if (navigationItems.swarmItems.includes(item)) return m.swarm();
		if (navigationItems.podmanItems.includes(item)) return m.podman();
		return undefined;
	}

	function handleKeydown(event: KeyboardEvent) {
		if (event.defaultPrevented) return;
		if (userStore.current?.preferences?.keyboardShortcutsEnabled === false) return;
		if (!matchesShortcutEvent(['mod', 'k'], event)) return;
		event.preventDefault();
		setOpen(!open);
	}
</script>

<svelte:window onkeydown={handleKeydown} />

{#snippet pageItem(item: NavigationItem, parentTitle?: string)}
	<Command.LinkItem
		href={item.url}
		value={parentTitle ? `${parentTitle} ${item.title}` : item.title}
		keywords={[item.url]}
		onSelect={() => setOpen(false)}
	>
		<item.icon />
		{#if parentTitle}
			<span class="text-muted-foreground">{parentTitle} /</span>
		{/if}
		<span class="flex-1 truncate">{item.title}</span>
		{#if item.shortcut && userStore.current?.preferences?.keyboardShortcutsEnabled !== false}
			<Command.Shortcut>{formatShortcutKeys(item.shortcut).join('+')}</Command.Shortcut>
		{/if}
	</Command.LinkItem>
{/snippet}

<Command.Dialog bind:open={() => open, setOpen} title={m.quick_search()} description={m.quick_search_placeholder()}>
	<Command.Input bind:value={() => query, setQuery} placeholder={m.quick_search_placeholder()} />
	<Command.List>
		<Command.Empty>{resourcesQuery.isFetching ? m.searching() : m.common_no_results_found()}</Command.Empty>
		{#if searchError}
			<p class="px-4 py-2 text-sm text-destructive" role="alert">{extractApiErrorMessage(searchError)}</p>
		{/if}
		{#if found?.failedEnvironments.length}
			<p class="px-4 py-2 text-xs text-muted-foreground" role="status">
				{m.unavailable_agents()}{m.colon()}
				{found.failedEnvironments.map((failure) => failure.environment.name).join(', ')}
			</p>
		{/if}
		{#if excludedEnvironments.length}
			<p class="px-4 py-2 text-xs text-muted-foreground" role="status">
				{m.all_environments_excluded({
					count: excludedEnvironments.length,
					limit: settingsStore.current?.allEnvironmentsLimit ?? 0
				})}
			</p>
		{/if}
		{#if apps.length > 0}
			<Command.Group heading={m.home_apps_group()}>
				{#each apps as app (app.id)}
					{@const icon = iconCatalog.url(app.icon, mode.current !== 'light')}
					<Command.LinkItem
						href={app.url}
						target="_blank"
						rel="noopener noreferrer"
						value={`${app.name} ${app.description ?? ''}`}
						keywords={[app.url]}
						onSelect={() => setOpen(false)}
					>
						{#if icon}
							<img src={icon} alt="" class="size-4 object-contain" />
						{:else}
							<HomeIcon />
						{/if}
						<span class="flex-1 truncate">{app.name}</span>
						<span class="truncate text-xs text-muted-foreground">{app.description ?? app.url}</span>
					</Command.LinkItem>
				{/each}
			</Command.Group>
		{/if}
		<Command.Group heading={m.pages()}>
			{#each pages as item (item.url)}
				{@render pageItem(item, sectionLabel(item))}
				{#each item.items ?? [] as child (child.url)}
					{@render pageItem(child, item.title)}
				{/each}
			{/each}
		</Command.Group>
		{#each resourceGroups as group (group.name)}
			<Command.Group heading={group.type.heading()}>
				{#each group.items as { result, href } (`${result.environmentId}:${result.id}`)}
					{@const name = result.name || result.id.replace('sha256:', '').slice(0, 12)}
					{@const detail = group.type.detail ? group.type.detail(result) : result.detail}
					<!-- The server already matched these rows, so the search term is a keyword to keep the client filter from hiding them. -->
					<Command.LinkItem
						{href}
						value={`${group.name} ${name} ${result.environmentId} ${result.id}`}
						keywords={[resourceSearch]}
						onSelect={() => setOpen(false)}
					>
						<group.type.icon />
						<span class="flex-1 truncate">{name}</span>
						<span class="truncate text-xs text-muted-foreground">
							{[result.environmentId && environmentName(result.environmentId), detail].filter(Boolean).join(' · ')}
						</span>
					</Command.LinkItem>
				{/each}
			</Command.Group>
		{/each}
		{#if query.trim()}
			<Command.Group heading={m.settings()}>
				{#each settings as { category, setting } (`${category.id}:${setting.key}`)}
					<Command.LinkItem
						href={category.url}
						value={`${setting.label} ${category.id} ${setting.key}`}
						keywords={setting.keywords}
						onSelect={() => setOpen(false)}
					>
						<SettingsIcon />
						<span class="flex-1 truncate">{setting.label}</span>
						<span class="truncate text-xs text-muted-foreground">
							{getNavigationTitleForPath(category.url) ?? category.title}
						</span>
					</Command.LinkItem>
				{/each}
			</Command.Group>
			<Command.Group>
				<Command.LinkItem
					href={`https://duckduckgo.com/?q=${encodeURIComponent(query.trim())}`}
					target="_blank"
					rel="noopener noreferrer"
					value={`web ${query}`}
					keywords={[query]}
					onSelect={() => setOpen(false)}
				>
					<SearchIcon />
					<span class="flex-1 truncate">{m.home_search_web({ query: query.trim() })}</span>
				</Command.LinkItem>
			</Command.Group>
		{/if}
	</Command.List>
</Command.Dialog>

import { page } from '$app/state';
import { createQuery } from '@tanstack/svelte-query';
import { onMount } from 'svelte';

import { m } from '#lib/paraglide/messages.js';
import { containerInventoryQuery } from '#lib/query/containers.js';
import { hostingGroupsQuery } from '#lib/query/hosting.js';
import { appReferencesQuery } from '#lib/query/projects.js';
import userStore from '#lib/stores/user-store.svelte.js';
import { hasPermission } from '#lib/utils/auth.js';
import {
	buildHome,
	DEFAULT_SECTION_ID,
	detectApps,
	iconCatalog,
	prettyName,
	type HomeTile
} from '#lib/utils/home-board.svelte.js';

/** How an app looks to the user. */
export type AppFace = {
	name: string;
	icon?: string;
	/** What it is made of, when the home page shows several tiles for it. */
	parts: string[];
	/** The Compose service that people know it by: the one its tile opens. */
	service?: string;
	minecraft: boolean;
};

/** A group of the home page, with the projects behind its tiles. */
export type AppGroup = { id: string; name: string; projectIds: string[] };

/** The project Nestor makes to share files. Its own page stands for it: it has no tile on the home page. */
export const SHARING_PROJECT = 'nestor-files';

/** The face of an app out of its tiles: one shown in several parts goes by its own name. */
export function appFace(tiles: HomeTile[], projectName: string): AppFace {
	const shown = tiles.filter((tile) => !tile.hidden);
	const only = shown.length === 1 ? shown[0] : undefined;
	return {
		name: only?.name ?? (projectName === SHARING_PROJECT ? m.sharing_title() : prettyName(projectName)),
		icon: (only ?? shown[0] ?? tiles[0])?.icon,
		parts: only ? [] : shown.map((tile) => tile.name),
		service: (only ?? shown[0] ?? (tiles.length === 1 ? tiles[0] : undefined))?.detected?.service,
		minecraft: tiles.some((tile) => /minecraft/i.test(tile.detected?.container.image ?? ''))
	};
}

/** Gives the apps Nestor manages the name and icon they have on the home page. */
export function useAppFaces(environmentId: string) {
	onMount(() => void iconCatalog.load());

	const containers = createQuery(() => ({
		...containerInventoryQuery(environmentId),
		enabled: hasPermission('containers:list', environmentId),
		refetchInterval: 30_000
	}));
	const references = createQuery(() => appReferencesQuery(environmentId));
	const composeNames = $derived(
		new Map((references.data ?? []).map((project) => [project.id, project.composeProjectName || project.name]))
	);
	const spaces = createQuery(() => hostingGroupsQuery(environmentId));
	const managed = $derived(hasPermission('projects:update', environmentId) && hasPermission('containers:update', environmentId));
	const home = $derived.by(() => {
		const detected = detectApps(containers.data?.data ?? [], page.url.hostname, page.url.origin, m.home_games_group());
		return buildHome(detected, userStore.current?.preferences?.homeBoard, '', { groups: spaces.data, managed });
	});
	const byProject = $derived(Map.groupBy(home.tiles, (tile) => tile.detected?.project ?? ''));
	const groups = $derived.by<AppGroup[]>(() => {
		const ids = new Map([...composeNames].map(([id, name]) => [name, id]));
		return home.groups
			.filter((group) => group.id !== DEFAULT_SECTION_ID)
			.map((group) => ({
				id: group.id,
				name: group.name,
				projectIds: [
					...new Set([
						...group.tiles.flatMap((tile) => ids.get(tile.detected?.project ?? '') ?? []),
						...(managed ? (group.space?.apps ?? []).map((app) => app.projectId) : [])
					])
				]
			}));
	});

	return {
		get tiles() {
			return home.tiles;
		},
		/** The groups made on the home page; the apps outside of them have none. */
		get groups() {
			return groups;
		},
		of(project: { projectId: string; projectName: string }): AppFace {
			return appFace(byProject.get(composeNames.get(project.projectId) ?? project.projectName) ?? [], project.projectName);
		}
	};
}

import { page } from '$app/state';
import { createQuery } from '@tanstack/svelte-query';
import { onMount } from 'svelte';

import { m } from '#lib/paraglide/messages.js';
import { containerInventoryQuery } from '#lib/query/containers.js';
import { appReferencesQuery } from '#lib/query/projects.js';
import userStore from '#lib/stores/user-store.svelte.js';
import { hasPermission } from '#lib/utils/auth.js';
import { buildHome, detectApps, iconCatalog, prettyName, type HomeTile } from '#lib/utils/home-board.svelte.js';

/** How an app looks to the user. */
export type AppFace = {
	name: string;
	icon?: string;
	/** What it is made of, when the home page shows several tiles for it. */
	parts: string[];
	minecraft: boolean;
};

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
	const tiles = $derived.by(() => {
		const detected = detectApps(containers.data?.data ?? [], page.url.hostname, page.url.origin, m.home_games_group());
		return buildHome(detected, userStore.current?.preferences?.homeBoard, '').tiles;
	});
	const byProject = $derived(Map.groupBy(tiles, (tile) => tile.detected?.project ?? ''));

	return {
		get tiles() {
			return tiles;
		},
		of(project: { projectId: string; projectName: string }): AppFace {
			return appFace(byProject.get(composeNames.get(project.projectId) ?? project.projectName) ?? [], project.projectName);
		}
	};
}

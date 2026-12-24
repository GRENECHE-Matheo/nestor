import { createQuery } from '@tanstack/svelte-query';

import { appFace, SHARING_PROJECT, useAppFaces } from '#lib/hooks/use-app-faces.svelte.js';
import { containerInventoryQuery } from '#lib/query/containers.js';
import { appReferencesQuery } from '#lib/query/projects.js';
import { LOCAL_DOCKER_ENVIRONMENT_ID } from '#lib/stores/environment.store.svelte.js';
import type { AccountAccess, AppKey } from '#lib/utils/account-access.js';

/** An app someone can be given. One that Nestor does not manage is given container by container. */
export type AppChoice = {
	id: string;
	keys: AppKey[];
	/** Every way it may have been given: also its containers, from before Nestor managed it. */
	covers: AppKey[];
	name: string;
	icon?: string;
	/** Only shown to someone who already has it: an archived app, or the file sharing, which has its own names and passwords. */
	isSetAside: boolean;
};

export type AppChoices = ReturnType<typeof useAppChoices>;

export function isGiven(app: AppChoice, access: AccountAccess | undefined): boolean {
	return !!access && access.apps !== 'all' && app.covers.some((key) => access.apps.includes(key));
}

/** Every app of this server except Nestor itself, with the name and icon of the home page. */
export function useAppChoices() {
	const env = LOCAL_DOCKER_ENVIRONMENT_ID;
	const faces = useAppFaces(env);
	const containers = createQuery(() => containerInventoryQuery(env));
	const references = createQuery(() => appReferencesQuery(env));

	const list = $derived.by((): AppChoice[] => {
		const inventory = containers.data?.data ?? [];
		const own = inventory.find((entry) => entry.labels['com.getarcaneapp.arcane'] === 'true');
		const ownProject = own?.labels['com.docker.compose.project'];
		const inProject = Map.groupBy(inventory, (entry) => entry.labels['com.docker.compose.project'] ?? '');
		const managed = references.data ?? [];
		const managedNames = new Set(managed.map((project) => project.composeProjectName || project.name));

		const choices = managed
			.filter((project) => (project.composeProjectName || project.name) !== ownProject)
			.map((project): AppChoice => {
				const { name, icon } = faces.of({ projectId: project.id, projectName: project.name });
				const parts = inProject.get(project.composeProjectName || project.name) ?? [];
				const keys: AppKey[] = [`project:${project.id}`];
				const covers = [...keys, ...parts.map((part): AppKey => `container:${(part.names[0] ?? part.id).replace(/^\//, '')}`)];
				return { id: project.id, keys, covers, name, icon, isSetAside: project.isArchived || project.name === SHARING_PROJECT };
			});

		const others = faces.tiles.flatMap((tile) => {
			const { container, project } = tile.detected ?? {};
			if (!container || container.id === own?.id) return [];
			return project && (project === ownProject || managedNames.has(project)) ? [] : [{ tile, container, project }];
		});
		for (const [id, parts] of Map.groupBy(others, ({ container, project }) => project ?? `container:${container.name}`)) {
			const { container, project } = parts[0]!;
			const { name, icon } = appFace(
				parts.map(({ tile }) => tile),
				project ?? container.name
			);
			const keys = parts.map((part): AppKey => `container:${part.container.name}`);
			choices.push({ id, keys, covers: keys, name, icon, isSetAside: false });
		}
		return choices.toSorted((one, other) => one.name.localeCompare(other.name));
	});

	return {
		get list() {
			return list;
		},
		/** The list is complete: an app missing from it no longer exists. */
		get ready() {
			return !!containers.data && !!references.data;
		},
		get loading() {
			return containers.isLoading || references.isLoading;
		},
		retry() {
			void containers.refetch();
			void references.refetch();
		}
	};
}

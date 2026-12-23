import { createQuery } from '@tanstack/svelte-query';

import { appFace, useAppFaces } from '#lib/hooks/use-app-faces.svelte.js';
import { containerInventoryQuery } from '#lib/query/containers.js';
import { appReferencesQuery } from '#lib/query/projects.js';
import { LOCAL_DOCKER_ENVIRONMENT_ID } from '#lib/stores/environment.store.svelte.js';
import type { AppKey } from '#lib/utils/account-access.js';

/** An app someone can be given. One that Nestor does not manage is given container by container. */
export type AppChoice = { id: string; keys: AppKey[]; name: string; icon?: string };

/** Every app of this server except Nestor itself, with the name and icon of the home page. */
export function useAppChoices() {
	const env = LOCAL_DOCKER_ENVIRONMENT_ID;
	const faces = useAppFaces(env);
	const containers = createQuery(() => containerInventoryQuery(env));
	const references = createQuery(() => appReferencesQuery(env));

	const list = $derived.by((): AppChoice[] => {
		const own = (containers.data?.data ?? []).find((entry) => entry.labels['com.getarcaneapp.arcane'] === 'true');
		const ownProject = own?.labels['com.docker.compose.project'];
		const managed = (references.data ?? []).filter((project) => !project.isArchived);
		const managedNames = new Set(managed.map((project) => project.composeProjectName || project.name));

		const choices = managed
			.filter((project) => (project.composeProjectName || project.name) !== ownProject)
			.map((project): AppChoice => {
				const { name, icon } = faces.of({ projectId: project.id, projectName: project.name });
				return { id: project.id, keys: [`project:${project.id}`], name, icon };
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
			choices.push({ id, keys: parts.map((part): AppKey => `container:${part.container.name}`), name, icon });
		}
		return choices.toSorted((one, other) => one.name.localeCompare(other.name));
	});

	return {
		get list() {
			return list;
		},
		get pending() {
			return containers.isPending || references.isPending;
		},
		get error() {
			return containers.error ?? references.error;
		}
	};
}

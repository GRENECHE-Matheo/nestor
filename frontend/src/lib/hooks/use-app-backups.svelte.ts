import { createMutation, createQuery, useQueryClient } from '@tanstack/svelte-query';
import { toast } from 'svelte-sonner';

import { m } from '#lib/paraglide/messages.js';
import { projectBackupsOverviewQuery } from '#lib/query/projects.js';
import { queryKeys } from '#lib/query/query-keys.js';
import { projectService } from '#lib/services/project-service.js';
import { LOCAL_DOCKER_ENVIRONMENT_ID } from '#lib/stores/environment.store.svelte.js';
import type { ProjectBackup, ProjectBackupChoices } from '#lib/types/project.js';
import { backupRefusalText, isWorking } from '#lib/utils/app-backups.js';

type Action = {
	projectId: string;
	run: () => Promise<unknown>;
	/** Says what could not be done. */
	failed: string;
	choices?: ProjectBackupChoices;
};

/** The backups of the apps of this server: where each one stands, and what can be done about it. */
export function useAppBackups() {
	const env = LOCAL_DOCKER_ENVIRONMENT_ID;
	const queryClient = useQueryClient();
	const query = createQuery(() => ({
		...projectBackupsOverviewQuery(env),
		// Copies and returns take a while on the server: they are followed closely until they end.
		refetchInterval: (current) => (current.state.data?.apps.some(isWorking) ? 2_500 : 30_000)
	}));
	const action = createMutation(() => ({
		mutationFn: ({ run }: Action) => run(),
		onError: (error: Error, { failed }: Action) => {
			toast.error(failed, { description: backupRefusalText(error), duration: 10_000 });
		},
		onSettled: (_data: unknown, _error: Error | null, { projectId }: Action) =>
			Promise.all([
				queryClient.invalidateQueries({ queryKey: queryKeys.projects.backupsOverview(env) }),
				queryClient.invalidateQueries({ queryKey: queryKeys.projects.backupListPrefix(env, projectId) })
			])
	}));

	return {
		query,
		/** The app something is being asked for, until the server has answered. */
		get asking() {
			return action.isPending ? action.variables?.projectId : undefined;
		},
		/** What is being saved about an app's data. */
		choosing(projectId: string) {
			return action.isPending && action.variables?.projectId === projectId ? action.variables.choices : undefined;
		},
		backUp(projectId: string, options: { allowMissing?: boolean; choices?: ProjectBackupChoices } = {}) {
			action.mutate({
				projectId,
				failed: m.app_backups_start_failed(),
				run: async () => {
					if (options.choices) await projectService.updateBackupChoices(projectId, options.choices, env);
					await projectService.createBackup(projectId, { allowMissing: options.allowMissing }, env);
				}
			});
		},
		goBack(projectId: string, backup: ProjectBackup) {
			action.mutate({
				projectId,
				failed: m.app_backups_go_back_failed(),
				run: () => projectService.restoreBackup(projectId, backup.id, {}, env)
			});
		},
		remove(projectId: string, backup: ProjectBackup) {
			action.mutate({
				projectId,
				failed: m.app_backups_delete_failed(),
				run: async () => {
					await projectService.deleteBackup(projectId, backup.id, env);
					toast.success(m.app_backups_deleted());
				}
			});
		},
		restart(projectId: string) {
			action.mutate({
				projectId,
				failed: m.app_backups_restart_failed(),
				run: () => projectService.restartProject(projectId, undefined, env)
			});
		},
		choose(projectId: string, choices: ProjectBackupChoices) {
			action.mutate({
				projectId,
				choices,
				failed: m.app_backups_data_failed(),
				run: () => projectService.updateBackupChoices(projectId, choices, env)
			});
		}
	};
}

export type AppBackups = ReturnType<typeof useAppBackups>;

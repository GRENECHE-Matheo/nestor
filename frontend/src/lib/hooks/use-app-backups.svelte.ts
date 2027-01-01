import { createMutation, createQuery, useQueryClient } from '@tanstack/svelte-query';
import { toast } from 'svelte-sonner';

import { m } from '#lib/paraglide/messages.js';
import { projectBackupsOverviewQuery } from '#lib/query/projects.js';
import { queryKeys } from '#lib/query/query-keys.js';
import { projectService } from '#lib/services/project-service.js';
import { LOCAL_DOCKER_ENVIRONMENT_ID } from '#lib/stores/environment.store.svelte.js';
import type { ProjectBackup, ProjectBackupChoices, RestoreProjectBackupRequest } from '#lib/types/project.js';
import { extractApiErrorMessage } from '#lib/utils/api.js';
import { backupRefusalText, isWorking } from '#lib/utils/app-backups.js';

type Action = {
	projectId: string;
	run: () => Promise<unknown>;
	/** Says what could not be done. */
	failed: string;
	choices?: ProjectBackupChoices;
};

/** What is asked for one of several apps at once. */
type Request = { projectId: string; name: string; run: () => Promise<unknown> };

/** The backups of the apps of this server: where each one stands, and what can be done about it. */
export function useAppBackups() {
	const env = LOCAL_DOCKER_ENVIRONMENT_ID;
	const queryClient = useQueryClient();
	const query = createQuery(() => ({
		...projectBackupsOverviewQuery(env),
		// Copies and returns take a while on the server: they are followed closely until they end.
		refetchInterval: (current) => (current.state.data?.searching || current.state.data?.apps.some(isWorking) ? 2_500 : 30_000)
	}));
	const refresh = (projectIds: string[]) =>
		Promise.all([
			queryClient.invalidateQueries({ queryKey: queryKeys.projects.backupsOverview(env) }),
			...projectIds.map((id) => queryClient.invalidateQueries({ queryKey: queryKeys.projects.backupListPrefix(env, id) }))
		]);
	const action = createMutation(() => ({
		mutationFn: ({ run }: Action) => run(),
		onError: (error: Error, { failed }: Action) => {
			toast.error(failed, { description: backupRefusalText(error), duration: 10_000 });
		},
		onSettled: (_data: unknown, _error: Error | null, { projectId }: Action) => refresh([projectId])
	}));

	// The server works on several apps at once, and refuses one without holding back the others.
	const together = createMutation(() => ({
		mutationFn: (requests: Request[]) => Promise.allSettled(requests.map(({ run }) => run())),
		onSuccess: (answers, requests) => {
			const refused = answers.flatMap((answer, index) =>
				answer.status === 'rejected' ? `${requests[index]!.name} : ${backupRefusalText(answer.reason)}` : []
			);
			if (refused.length > 0) {
				toast.error(m.group_backups_some_refused(), { description: refused.join('\n'), duration: 10_000 });
			}
		},
		onSettled: (_data, _error, requests) => refresh(requests.map(({ projectId }) => projectId))
	}));

	const keyNoted = createMutation(() => ({
		mutationFn: () => projectService.noteRecoveredKey(),
		onError: (error: Error) => toast.error(m.manage_action_failed(), { description: extractApiErrorMessage(error) }),
		onSettled: () => refresh([])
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
		goBack(projectId: string, backupId: string, options: Pick<RestoreProjectBackupRequest, 'versions'> = {}) {
			action.mutate({
				projectId,
				failed: m.app_backups_go_back_failed(),
				run: () => projectService.restoreBackup(projectId, backupId, options, env)
			});
		},
		/** Something is being asked for several apps, until the server has answered for each. */
		get askingAll() {
			return together.isPending;
		},
		backUpAll(apps: { projectId: string; name: string }[]) {
			together.mutate(
				apps.map(({ projectId, name }) => ({ projectId, name, run: () => projectService.createBackup(projectId, {}, env) }))
			);
		},
		goBackAll(returns: { projectId: string; name: string; backupId: string }[]) {
			together.mutate(
				returns.map(({ projectId, name, backupId }) => ({
					projectId,
					name,
					run: () => projectService.restoreBackup(projectId, backupId, {}, env)
				}))
			);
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
		/** Starts an app that came back without running. */
		start(projectId: string) {
			action.mutate({
				projectId,
				failed: m.app_backups_restart_failed(),
				run: () => projectService.deployProject(projectId, 'up', undefined, env)
			});
		},
		/** Gives up an app that has not come back on this server. */
		forget(projectId: string) {
			action.mutate({
				projectId,
				failed: m.app_backups_forget_failed(),
				run: () => projectService.destroyProject(projectId, false, env, true)
			});
		},
		noteKey() {
			keyNoted.mutate();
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

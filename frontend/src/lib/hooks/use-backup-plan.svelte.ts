import { createMutation, createQuery, useQueryClient } from '@tanstack/svelte-query';
import { toast } from 'svelte-sonner';

import { useBackupActivity } from '#lib/hooks/use-backup-activity.svelte.js';
import { m } from '#lib/paraglide/messages.js';
import { projectBackupConfigQuery } from '#lib/query/backups.js';
import { queryKeys } from '#lib/query/query-keys.js';
import { systemBackupService } from '#lib/services/system-backup-service.js';
import { LOCAL_DOCKER_ENVIRONMENT_ID } from '#lib/stores/environment.store.svelte.js';
import { GLOBAL_SCOPE } from '#lib/types/role.js';
import { extractApiErrorMessage } from '#lib/utils/api.js';
import { hasPermission } from '#lib/utils/auth.js';
import { changeBackupPlan, readBackupPlan, type BackupPlanChange } from '#lib/utils/backup-plan.js';

/** The automatic backups of all the apps of this server. */
export function useBackupPlan(clockOffset: () => number | undefined) {
	const env = LOCAL_DOCKER_ENVIRONMENT_ID;
	const queryClient = useQueryClient();
	const refresh = () => queryClient.invalidateQueries({ queryKey: queryKeys.projects.backupsOverview(env) });

	// A schedule stops and starts every app, so changing it takes those rights too.
	const allowed = $derived(
		hasPermission('system-backups:read', GLOBAL_SCOPE) &&
			hasPermission('system-backups:update', GLOBAL_SCOPE) &&
			hasPermission('projects:down', env) &&
			hasPermission('projects:deploy', env)
	);
	const config = createQuery(() => ({ ...projectBackupConfigQuery(), enabled: allowed }));
	const plan = $derived.by(() => {
		const offset = clockOffset();
		return config.data && offset !== undefined ? readBackupPlan(config.data.policies, offset) : undefined;
	});

	const change = createMutation(() => ({
		mutationFn: async (wanted: BackupPlanChange) => {
			const latest = await systemBackupService.getProjectConfig();
			return systemBackupService.updateProjectConfig(changeBackupPlan(latest.policies, wanted, clockOffset() ?? 0));
		},
		onSuccess: (saved) => {
			queryClient.setQueryData(projectBackupConfigQuery().queryKey, saved);
			return refresh();
		},
		onError: (error: Error) => {
			toast.error(m.manage_action_failed(), { description: extractApiErrorMessage(error) });
			void config.refetch();
		}
	}));

	const everything = useBackupActivity(
		() => env,
		(activity) => ['run_project_backups', 'scheduled_project_backups'].includes(String(activity.metadata?.['action'])),
		refresh,
		() => 'global-project-backups'
	);
	const run = createMutation(() => ({
		mutationFn: (policyId: string) => systemBackupService.runProjectBackups(policyId),
		onSuccess: (accepted) => everything.accepted(accepted.activityId),
		onError: (error: Error) => toast.error(m.app_backups_start_failed(), { description: extractApiErrorMessage(error) })
	}));

	return {
		/** Unknown to the accounts that cannot change it. */
		get plan() {
			return plan;
		},
		get allowed() {
			return allowed;
		},
		get saving() {
			return change.isPending;
		},
		/** All the apps are being copied. */
		get running() {
			return run.isPending || everything.activeIds.length > 0;
		},
		get canRun() {
			return hasPermission('system-backups:create', GLOBAL_SCOPE);
		},
		change: change.mutateAsync,
		run: run.mutate
	};
}

export type BackupPlanControl = ReturnType<typeof useBackupPlan>;

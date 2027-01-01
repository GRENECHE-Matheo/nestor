import { createMutation, createQuery, useQueryClient } from '@tanstack/svelte-query';
import { toast } from 'svelte-sonner';

import type { BackupPlanControl } from '#lib/hooks/use-backup-plan.svelte.js';
import { m } from '#lib/paraglide/messages.js';
import { projectBackupConfigQuery, s3DestinationAllQuery, systemBackupPoliciesQuery } from '#lib/query/backups.js';
import { queryKeys } from '#lib/query/query-keys.js';
import { s3DestinationService } from '#lib/services/s3-destination-service.js';
import { systemBackupService } from '#lib/services/system-backup-service.js';
import { LOCAL_DOCKER_ENVIRONMENT_ID } from '#lib/stores/environment.store.svelte.js';
import type { ProjectBackupsOverview } from '#lib/types/project.js';
import { extractApiErrorMessage } from '#lib/utils/api.js';
import { isGlobalAdmin } from '#lib/utils/auth.js';
import { sameStorage, toDestination, type StorageForm } from '#lib/utils/away-copies.js';
import { keepNestorHere, keepPlanHere, sendNestorAway, sendPlanAway } from '#lib/utils/backup-plan.js';
import { instantEpochMilliseconds } from '#lib/utils/formatting.js';

/** Past this, a copy that was to leave every day has missed twice. */
const LATE = 50 * 60 * 60 * 1000;

/** The copies of this server that are also kept in an online storage: its apps and Nestor's own settings. */
export function useAwayCopies(overview: () => ProjectBackupsOverview | undefined, control: BackupPlanControl) {
	const queryClient = useQueryClient();
	const allowed = $derived(control.allowed && isGlobalAdmin());
	const nestor = createQuery(() => ({
		...systemBackupPoliciesQuery(),
		enabled: allowed,
		refetchInterval: (current) => {
			const running = current.state.data?.policies.some((policy) => policy.lastRun?.status === 'running');
			return running ? 2_500 : 30_000;
		}
	}));
	const config = createQuery(() => ({ ...projectBackupConfigQuery(), enabled: allowed }));
	const destinations = createQuery(() => ({ ...s3DestinationAllQuery(), enabled: allowed }));

	const nestorPolicy = $derived(nestor.data?.policies.find((policy) => policy.enabled && policy.s3Enabled));
	const appsPolicy = $derived(config.data?.policies.find((policy) => policy.enabled && policy.s3Enabled));
	const destination = $derived(
		destinations.data?.find(({ id }) => id === (nestorPolicy ?? appsPolicy)?.s3DestinationId) ?? undefined
	);
	const state = $derived.by(() => {
		if (nestorPolicy && appsPolicy && nestor.data?.recoveryKeyStored) return 'on';
		return nestorPolicy || appsPolicy ? 'unfinished' : 'off';
	});
	// An app that no schedule copies was left out on purpose, and one still to come back has its copies there.
	const apps = $derived((overview()?.apps ?? []).filter((app) => !app.lost && (app.nextRun || app.awayAt)));
	const without = $derived(apps.filter((app) => !app.awayAt).map((app) => app.projectId));
	const oldest = $derived(
		[nestor.data?.awayAt, ...apps.map((app) => app.awayAt)]
			.filter((at) => at !== undefined)
			.toSorted((one, other) => (instantEpochMilliseconds(one) ?? 0) - (instantEpochMilliseconds(other) ?? 0))
			.at(0)
	);
	const nestorRun = $derived(nestorPolicy?.lastRun);
	const sending = $derived(control.running || nestorRun?.status === 'running');

	const refresh = () =>
		Promise.all([
			queryClient.invalidateQueries({ queryKey: systemBackupPoliciesQuery().queryKey }),
			queryClient.invalidateQueries({ queryKey: projectBackupConfigQuery().queryKey }),
			queryClient.invalidateQueries({ queryKey: s3DestinationAllQuery().queryKey }),
			queryClient.invalidateQueries({ queryKey: queryKeys.projects.backupsOverview(LOCAL_DOCKER_ENVIRONMENT_ID) })
		]);
	const failed = (error: Error) => toast.error(m.manage_action_failed(), { description: extractApiErrorMessage(error) });

	const now = createMutation(() => ({
		mutationFn: async () => {
			const [system, projects] = await Promise.all([systemBackupService.getPolicies(), systemBackupService.getProjectConfig()]);
			const own = system.policies.find((policy) => policy.enabled && policy.s3Enabled);
			if (own) await systemBackupService.create({ policyId: own.id, recoveryKey: '' });
			for (const policy of projects.policies.filter(({ enabled, s3Enabled }) => enabled && s3Enabled)) {
				control.run(policy.id);
			}
		},
		onError: failed,
		onSettled: refresh
	}));

	const start = createMutation(() => ({
		mutationFn: async (s3DestinationId: string) => {
			const clockOffset = overview()?.clockOffset ?? 0;
			const [system, projects] = await Promise.all([systemBackupService.getPolicies(), systemBackupService.getProjectConfig()]);
			await systemBackupService.updateProjectConfig(sendPlanAway(projects.policies, s3DestinationId, clockOffset));
			await systemBackupService.updatePolicies(
				sendNestorAway(system.policies, s3DestinationId, control.plan?.time ?? 0, clockOffset)
			);
		},
		onSuccess: () => now.mutate(),
		onSettled: refresh
	}));

	const stop = createMutation(() => ({
		mutationFn: async () => {
			const [system, projects] = await Promise.all([systemBackupService.getPolicies(), systemBackupService.getProjectConfig()]);
			await systemBackupService.updateProjectConfig(keepPlanHere(projects.policies));
			await systemBackupService.updatePolicies(keepNestorHere(system.policies));
		},
		onError: failed,
		onSettled: refresh
	}));

	return {
		get allowed() {
			return allowed;
		},
		get ready() {
			return !!nestor.data && !!config.data && !!destinations.data && !!control.plan;
		},
		get state() {
			return state;
		},
		get destination() {
			return destination;
		},
		get destinations() {
			return destinations.data ?? [];
		},
		get recoveryKeyStored() {
			return nestor.data?.recoveryKeyStored ?? false;
		},
		/** A server that lost its disk now would lose what changed since: the oldest of the newest copies. */
		get oldest() {
			return oldest;
		},
		get late() {
			return !!oldest && Date.now() - (instantEpochMilliseconds(oldest) ?? 0) > LATE;
		},
		/** The apps that never had a copy there. */
		get without() {
			return without;
		},
		get withoutNestor() {
			return !nestor.data?.awayAt;
		},
		get sending() {
			return sending || now.isPending;
		},
		/** Why the latest copy of Nestor did not leave. */
		get problem() {
			return nestorRun?.status === 'failed' ? nestorRun.error : undefined;
		},
		get saving() {
			return start.isPending || stop.isPending;
		},
		/** Keeps a storage once it was really written to and read from, and tells its ID. */
		async keepStorage(form: StorageForm): Promise<string> {
			const wanted = toDestination(form);
			await s3DestinationService.testConfiguration(wanted);
			const known = sameStorage(await s3DestinationService.listAll(), wanted);
			const kept = known
				? await s3DestinationService.update(known.id, { ...wanted, name: known.name })
				: await s3DestinationService.create(wanted);
			await queryClient.invalidateQueries({ queryKey: s3DestinationAllQuery().queryKey });
			return kept.id;
		},
		start: start.mutateAsync,
		stop: stop.mutateAsync,
		now: now.mutate,
		refresh
	};
}

export type AwayCopies = ReturnType<typeof useAwayCopies>;

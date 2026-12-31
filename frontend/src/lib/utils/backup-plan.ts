import type { SystemBackupPolicy, UpdateSystemBackupPolicy } from '#lib/types/backup.js';
import type { GlobalProjectBackupPolicy, UpdateGlobalProjectBackupPolicy } from '#lib/types/project.js';
import { backupPolicyUpdateFromPolicy } from '#lib/utils/backups.js';
import { formatTime } from '#lib/utils/formatting.js';

/** The automatic backups of all the apps, as the « Sauvegardes » page shows and changes them. */
export type BackupPlan = {
	on: boolean;
	/** Set up in more detail than the page shows: several schedules, other days, chosen apps or volumes. */
	custom: boolean;
	/** Time of the day on this device, in minutes. */
	time: number;
	/** Copies kept for each app; 0 keeps them all. */
	copies: number;
	/** The schedule behind it, once there is one. */
	policy?: GlobalProjectBackupPolicy;
};

export type BackupPlanChange = Partial<Pick<BackupPlan, 'on' | 'time' | 'copies'>> & {
	/** Leaves one app of this server out of the automatic backups, or takes it back in. */
	app?: { projectId: string; included: boolean };
};

const DAY = 24 * 60;
const DAILY = /^(\d{1,2}) (\d{1,2}) \* \* \*$/;
export const USUAL_COPIES = 7;

const newSchedule: UpdateGlobalProjectBackupPolicy = {
	id: '',
	schedule: '',
	retentionCount: USUAL_COPIES,
	enabled: true,
	stopContainers: true,
	localEnabled: true,
	s3Enabled: false,
	selectionMode: 'all',
	projectIds: [],
	volumeSelectionMode: 'all',
	volumes: []
};

function wrapDay(minutes: number): number {
	return ((minutes % DAY) + DAY) % DAY;
}

/** Minutes this device's clock is ahead of the one the schedules follow, itself ahead of UTC by `clockOffset`. */
function lead(clockOffset: number): number {
	return Temporal.Now.zonedDateTimeISO().offsetNanoseconds / 60e9 - clockOffset;
}

function dailyTime(schedule: string, clockOffset: number): number | undefined {
	const match = DAILY.exec(schedule.trim());
	return match ? wrapDay(Number(match[2]) * 60 + Number(match[1]) + lead(clockOffset)) : undefined;
}

function dailySchedule(time: number, clockOffset: number): string {
	const minutes = wrapDay(time - lead(clockOffset));
	return `${minutes % 60} ${Math.floor(minutes / 60)} * * *`;
}

const plain = (policy: GlobalProjectBackupPolicy) =>
	DAILY.test(policy.schedule.trim()) && policy.selectionMode !== 'allowlist' && policy.volumeSelectionMode === 'all';

export function readBackupPlan(policies: GlobalProjectBackupPolicy[], clockOffset: number): BackupPlan {
	const enabled = policies.filter((policy) => policy.enabled);
	const on = enabled.length > 0;
	const policy = on ? enabled[0] : policies.find(plain);
	return {
		on,
		custom: enabled.length > 1 || (on && !plain(enabled[0]!)),
		time: (policy && dailyTime(policy.schedule, clockOffset)) ?? 3 * 60,
		copies: policy?.retentionCount ?? USUAL_COPIES,
		policy
	};
}

const projectKey = (projectId: string) => `0:${projectId}`;

/** Whether the schedule of all the apps leaves this one out. */
export function leftOut(plan: BackupPlan, projectId: string): boolean {
	return plan.policy?.selectionMode === 'blocklist' && plan.policy.projectIds.includes(projectKey(projectId));
}

function projectPolicyUpdate(policy: GlobalProjectBackupPolicy): UpdateGlobalProjectBackupPolicy {
	return {
		...backupPolicyUpdateFromPolicy(policy, true),
		selectionMode: policy.selectionMode,
		projectIds: policy.projectIds,
		volumeSelectionMode: policy.volumeSelectionMode,
		volumes: policy.volumes
	};
}

/** Every schedule as the server wants them back, with the change made to the one behind the plan. */
export function changeBackupPlan(
	policies: GlobalProjectBackupPolicy[],
	change: BackupPlanChange,
	clockOffset: number
): UpdateGlobalProjectBackupPolicy[] {
	const plan = readBackupPlan(policies, clockOffset);
	const { app, ...settings } = change;
	const next = { ...plan, ...settings };
	let excluded = plan.policy?.selectionMode === 'blocklist' ? plan.policy.projectIds : [];
	if (app) {
		excluded = excluded.filter((key) => key !== projectKey(app.projectId));
		if (!app.included) excluded = [...excluded, projectKey(app.projectId)];
	}
	const updated: UpdateGlobalProjectBackupPolicy = {
		...(plan.policy ? projectPolicyUpdate(plan.policy) : newSchedule),
		enabled: next.on,
		schedule: dailySchedule(next.time, clockOffset),
		retentionCount: next.copies,
		selectionMode: excluded.length > 0 ? 'blocklist' : 'all',
		projectIds: excluded
	};
	const others = policies.filter((policy) => policy.id !== plan.policy?.id).map(projectPolicyUpdate);
	return [...others, updated];
}

/** Every schedule of the apps, sending its copies to a storage too. The automatic backups start when they were off. */
export function sendPlanAway(
	policies: GlobalProjectBackupPolicy[],
	s3DestinationId: string,
	clockOffset: number
): UpdateGlobalProjectBackupPolicy[] {
	const running = policies.some((policy) => policy.enabled)
		? policies.map(projectPolicyUpdate)
		: changeBackupPlan(policies, { on: true }, clockOffset);
	return running.map((policy) => (policy.enabled ? { ...policy, s3Enabled: true, s3DestinationId } : policy));
}

export function keepPlanHere(policies: GlobalProjectBackupPolicy[]): UpdateGlobalProjectBackupPolicy[] {
	return policies.map((policy) => ({
		...projectPolicyUpdate(policy),
		localEnabled: true,
		s3Enabled: false,
		s3DestinationId: ''
	}));
}

const nestorPolicyUpdate = (policy: SystemBackupPolicy): UpdateSystemBackupPolicy => ({
	...backupPolicyUpdateFromPolicy(policy),
	selectionMode: policy.selectionMode,
	environmentIds: policy.environmentIds
});

/** The schedules of Nestor's own copies, one of them sending to a storage: an hour after the apps when it is a new one. */
export function sendNestorAway(
	policies: SystemBackupPolicy[],
	s3DestinationId: string,
	appsTime: number,
	clockOffset: number
): UpdateSystemBackupPolicy[] {
	const sending = policies.find((policy) => policy.enabled) ?? policies[0];
	const base: UpdateSystemBackupPolicy = sending
		? nestorPolicyUpdate(sending)
		: {
				id: '',
				schedule: dailySchedule(appsTime + 60, clockOffset),
				retentionCount: USUAL_COPIES,
				enabled: true,
				localEnabled: true,
				s3Enabled: true,
				selectionMode: 'all',
				environmentIds: []
			};
	const others = policies.filter((policy) => policy !== sending).map(nestorPolicyUpdate);
	return [...others, { ...base, enabled: true, s3Enabled: true, s3DestinationId }];
}

export function keepNestorHere(policies: SystemBackupPolicy[]): UpdateSystemBackupPolicy[] {
	return policies.map((policy) => ({ ...nestorPolicyUpdate(policy), localEnabled: true, s3Enabled: false, s3DestinationId: '' }));
}

/** A time of the day, in minutes, as this person reads times. */
export function timeOfDay(minutes: number): string {
	const at = Temporal.Now.plainDateISO().toZonedDateTime({
		timeZone: Temporal.Now.timeZoneId(),
		plainTime: { hour: Math.floor(minutes / 60), minute: minutes % 60 }
	});
	return formatTime(at.toInstant(), { includeSeconds: false });
}

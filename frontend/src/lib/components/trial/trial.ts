import { m } from '#lib/paraglide/messages.js';
import { isSessionCancelledError } from '#lib/services/api-service.js';
import { projectService } from '#lib/services/project-service.js';
import { LOCAL_DOCKER_ENVIRONMENT_ID } from '#lib/stores/environment.store.svelte.js';
import type { HostingGroup, HostingGroupApp } from '#lib/types/hosting.js';
import type { ProjectTrial, ProjectTrialCheck, TrialObstacle } from '#lib/types/trial.js';
import { hasPermission } from '#lib/utils/auth.js';

/** After how many days a trial can stop. */
export const TRIAL_DAYS = [1, 3, 7, 30] as const;

export function trialDaysText(days: number): string {
	switch (days) {
		case 1:
			return m.trial_in_a_day();
		case 7:
			return m.trial_in_a_week();
		case 30:
			return m.trial_in_a_month();
		default:
			return m.trial_in_days({ days });
	}
}

/** The apps of a group that are copies made to try something; none once the group is there to stay. */
export function trialCopies(space: HostingGroup | undefined): HostingGroupApp[] {
	return space?.trialEndsAt ? space.apps.filter((app) => app.copyOf) : [];
}

const NEEDED = [
	'projects:read',
	'projects:update',
	'projects:create',
	'projects:deploy',
	'projects:backup',
	'projects:restore',
	'projects:delete',
	'volumes:create',
	'containers:read',
	'containers:update'
];

/** A copy reads all the app holds and leaves a new app on the server, so it takes rights over all of it. */
export function canCopyApps(): boolean {
	return NEEDED.every((permission) => hasPermission(permission, LOCAL_DOCKER_ENVIRONMENT_ID));
}

const LOOK_EVERY_MS = 2000;
const MISSED_LOOKS = 100;

/** Why a copy that was begun did not get to run. Without a trial, Nestor was stopped in the middle of it. */
export class CopyError extends Error {
	constructor(readonly trial: ProjectTrial | undefined) {
		super(trial?.reason ?? m.copy_interrupted());
		this.name = 'CopyError';
	}
}

/** Waits for a copy being made to run. It goes on by itself: only this page follows it. */
export async function followCopy(projectId: string, environmentId: string): Promise<ProjectTrial> {
	for (let missed = 0; ;) {
		await new Promise((resolve) => setTimeout(resolve, LOOK_EVERY_MS));
		let check: ProjectTrialCheck;
		try {
			check = await projectService.checkTrial(projectId, environmentId);
		} catch (error) {
			// The server or the network may be away for a moment.
			if (isSessionCancelledError(error) || ++missed > MISSED_LOOKS) throw error;
			continue;
		}
		missed = 0;
		if (check.copy?.state === 'running') continue;
		if (check.copy?.state === 'done') return check.copy;
		throw new CopyError(check.copy);
	}
}

/** Why an app cannot have a copy beside it, in plain words. */
export function obstacleText(obstacle: TrialObstacle | string | undefined): string | undefined {
	switch (obstacle) {
		case 'unique':
			return m.copy_obstacle_unique();
		case 'network':
			return m.copy_obstacle_network();
		case 'device':
			return m.copy_obstacle_device();
		case 'docker':
			return m.copy_obstacle_docker();
		case 'shared':
			return m.copy_obstacle_shared();
		case 'files':
			return m.copy_obstacle_files();
		case 'server':
			return m.copy_obstacle_server();
		case 'disk':
			return m.copy_obstacle_disk();
		case 'crash':
			return m.copy_obstacle_crash();
		default:
			return undefined;
	}
}

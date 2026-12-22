import { m } from '#lib/paraglide/messages.js';
import type { ProjectBackup, ProjectBackupSkip, ProjectBackupStatus, ProjectRestoreStatus } from '#lib/types/project.js';
import { extractApiErrorField, extractApiErrorMessage, extractApiErrorValue } from '#lib/utils/api.js';
import { formatRelativeTime, instantEpochMilliseconds } from '#lib/utils/formatting.js';

/** Where the backups of an app stand; the first ones matter most. */
export type AppBackupState = 'restoring' | 'copying' | 'stuck' | 'asleep' | 'failed' | 'late' | 'never' | 'saved';

/** A return that failed and left the app out of place; a copy made since means that someone sorted it out. */
function isStuck(app: ProjectBackupStatus): boolean {
	const restore = app.lastRestore;
	if (!restore?.unsettled) return false;
	const saved = instantEpochMilliseconds(app.lastGood?.createdAt) ?? 0;
	return saved < (instantEpochMilliseconds(restore.endedAt ?? restore.startedAt) ?? 0);
}

export function appBackupState(app: ProjectBackupStatus): AppBackupState {
	if (app.lastRestore?.status === 'running') return 'restoring';
	if (app.lastRun?.status === 'running') return 'copying';
	if (isStuck(app)) return 'stuck';
	if (app.asleep) return 'asleep';
	if (app.lastRun) return 'failed';
	if (app.late) return 'late';
	return app.lastGood ? 'saved' : 'never';
}

export function isWorking(app: ProjectBackupStatus): boolean {
	return ['restoring', 'copying'].includes(appBackupState(app));
}

export function needsAttention(app: ProjectBackupStatus): boolean {
	return ['stuck', 'asleep', 'failed', 'late'].includes(appBackupState(app));
}

export function appBackupLabel(app: ProjectBackupStatus): string {
	const when = formatRelativeTime(app.lastGood?.createdAt);
	switch (appBackupState(app)) {
		case 'restoring':
			return m.app_backups_going_back();
		case 'copying':
			return m.app_backups_copying();
		case 'stuck':
			return m.app_backups_stuck();
		case 'asleep':
			return app.asleep === 'saving' ? m.app_backups_not_saving() : m.app_backups_not_running();
		case 'failed':
			return m.app_backups_failed();
		case 'late':
			return m.app_backups_late({ when });
		case 'never':
			return m.app_backups_never();
		case 'saved':
			return Date.now() - (instantEpochMilliseconds(app.lastGood?.createdAt) ?? 0) < 60_000
				? m.app_backups_saved_now()
				: m.app_backups_saved({ when });
	}
}

/** The end of a path, which is what people know a folder by. */
export function pathEnd(path: string, length = 1): string {
	return path.split(/[\\/]/).filter(Boolean).slice(-length).join('/');
}

/** Why a copy failed, in plain words. */
export function backupErrorText(backup: ProjectBackup): string {
	switch (backup.errorCode) {
		case 'diskFull':
			return m.app_backups_error_disk_full();
		case 'tooBig':
			return m.app_backups_error_too_big();
		case 'missing':
			return m.app_backups_error_missing({ what: pathEnd(backup.errorAbout ?? '') });
		case 'compose':
			return m.app_backups_error_compose();
		case 'interrupted':
			return m.app_backups_error_interrupted();
		default:
			return m.app_backups_error_other();
	}
}

function obstacleText(obstacle: string | undefined, name = ''): string | undefined {
	switch (obstacle) {
		case 'busy':
			return m.app_backups_refused_busy();
		case 'folder':
			return m.app_backups_refused_folder({ name });
		case 'volume':
			return m.app_backups_refused_volume({ name });
		case 'paused':
			return m.app_backups_refused_paused({ name });
		case 'nestor':
			return m.app_backups_refused_nestor();
		default:
			return undefined;
	}
}

/** Why the server refused a copy or a return, in plain words. */
export function backupRefusalText(error: unknown): string {
	return obstacleText(extractApiErrorField(error), extractApiErrorValue(error)) ?? extractApiErrorMessage(error);
}

/** Why a return failed once it had started. */
export function restoreErrorText(restore: ProjectRestoreStatus): string {
	return obstacleText(restore.obstacle, restore.obstacleBy) ?? restore.error ?? '';
}

export function skipText(reason: ProjectBackupSkip | undefined): string | undefined {
	switch (reason) {
		case 'tooBig':
			return m.app_backups_skip_too_big();
		case 'readOnly':
			return m.app_backups_skip_read_only();
		case 'missing':
			return m.app_backups_skip_missing();
		case 'protected':
			return m.app_backups_skip_protected();
		default:
			return undefined;
	}
}

import { m } from '#lib/paraglide/messages.js';
import type {
	ProjectBackup,
	ProjectBackupSkip,
	ProjectBackupStatus,
	ProjectImage,
	ProjectRestoreStatus
} from '#lib/types/project.js';
import { extractApiErrorField, extractApiErrorMessage, extractApiErrorValue } from '#lib/utils/api.js';
import { bytes, formatRelativeTime, instantEpochMilliseconds } from '#lib/utils/formatting.js';

/** Where the backups of an app stand; the first ones matter most. */
export type AppBackupState =
	| 'restoring'
	| 'copying'
	| 'lost'
	| 'stuck'
	| 'asleep'
	| 'failed'
	| 'late'
	| 'partial'
	| 'never'
	| 'saved';

export function appBackupState(app: ProjectBackupStatus): AppBackupState {
	if (app.lastRestore?.status === 'running') return 'restoring';
	if (app.lastRun?.status === 'running') return 'copying';
	if (app.lost) return 'lost';
	if (app.lastRestore?.unsettled) return 'stuck';
	if (app.asleep) return 'asleep';
	if (app.lastRun) return 'failed';
	if (app.late) return 'late';
	if (copyGap(app.lastGood)) return 'partial';
	return app.lastGood ? 'saved' : 'never';
}

/** What a good copy lacks: files that could not be read, or its place online. */
export function copyGap(copy: ProjectBackup | undefined): 'unread' | 'offline' | undefined {
	if (copy?.unread) return 'unread';
	return copy?.s3DestinationId && !copy.remoteSnapshotId ? 'offline' : undefined;
}

export function isWorking(app: ProjectBackupStatus): boolean {
	return ['restoring', 'copying'].includes(appBackupState(app));
}

/** How much an app needs someone: 0 when all is well, and more when it matters more. */
export function urgency(app: ProjectBackupStatus): number {
	return ['partial', 'late', 'failed', 'asleep', 'stuck', 'lost'].indexOf(appBackupState(app)) + 1;
}

/** The bytes that the latest copy leaves out for being too big, without anyone having asked for it. */
export function leftAside(app: ProjectBackupStatus): number {
	const parts = [...(app.lastGood?.folders ?? []), ...(app.lastGood?.volumes ?? [])];
	return parts.reduce((total, part) => total + (part.skipped === 'tooBig' ? (part.size ?? 0) : 0), 0);
}

function savedLabel(app: ProjectBackupStatus, when: string): string {
	const justNow = Date.now() - (instantEpochMilliseconds(app.lastGood?.createdAt) ?? 0) < 60_000;
	const saved = justNow ? m.app_backups_saved_now() : m.app_backups_saved({ when });
	const aside = leftAside(app);
	const notes = [
		saved,
		aside > 0 ? m.app_backups_left_aside({ size: bytes.format(aside) ?? '' }) : undefined,
		app.fuller ? m.app_backups_smaller() : undefined
	];
	return notes.filter(Boolean).join(' · ');
}

export function appBackupLabel(app: ProjectBackupStatus): string {
	const when = formatRelativeTime(app.lastGood?.createdAt);
	switch (appBackupState(app)) {
		case 'restoring':
			return app.lost ? m.app_backups_coming_back() : m.app_backups_going_back();
		case 'copying':
			return m.app_backups_copying();
		case 'lost':
			return app.lastGood ? m.app_backups_awaited({ when }) : m.app_backups_lost();
		case 'stuck':
			return m.app_backups_stuck();
		case 'asleep':
			return app.asleep === 'saving' ? m.app_backups_not_saving() : m.app_backups_not_running();
		case 'failed':
			return m.app_backups_failed();
		case 'late':
			return m.app_backups_late({ when });
		case 'partial':
			return copyGap(app.lastGood) === 'unread' ? m.app_backups_incomplete() : m.app_backups_offline();
		case 'never':
			return m.app_backups_never();
		case 'saved':
			return savedLabel(app, when);
	}
}

/** The end of a path, which is what people know a folder by. */
export function pathEnd(path: string, length = 1): string {
	return path.split(/[\\/]/).filter(Boolean).slice(-length).join('/');
}

/** The version of an app among those of its services, as people write it: the one of the service they know it by. */
export function appVersion(images: ProjectImage[] | undefined, service: string | undefined): string | undefined {
	const known = images?.find((image) => image.service === service) ?? (images?.length === 1 ? images[0] : undefined);
	return known?.version?.replace(/^v(?=\d)/, '');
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

/** What a good copy lacks, in plain words. */
export function copyGapText(copy: ProjectBackup): string {
	if (copy.unread) return m.app_backups_incomplete_text({ name: pathEnd(copy.unread, 2) });
	return copy.errorCode === 'diskFull' ? m.app_backups_offline_room() : m.app_backups_offline_text();
}

/** What kept Docker from starting an app, in plain words for the usual reasons. */
export function startErrorText(error = ''): string | undefined {
	const folder =
		/bind source path does not exist: ([^;\n]+)/.exec(error)?.[1] ??
		/(?:fulfil mount request: open |error mounting ")([^":\n]+)[^\n]*?no such file/.exec(error)?.[1];
	if (folder) return m.app_backups_start_folder({ name: pathEnd(folder) });
	const port = /:(\d{2,5})\b[^\n]{0,40}?(?:port is already allocated|address already in use|only one usage)/i.exec(error)?.[1];
	if (port) return m.app_backups_start_port({ port });
	if (/manifest unknown|pull access denied|failed to resolve reference [^\n]*not found/i.test(error)) {
		return m.app_backups_start_image();
	}
	return undefined;
}

function obstacleText(obstacle: string | undefined, name = ''): string | undefined {
	switch (obstacle) {
		case 'diskFull':
			return m.app_backups_error_disk_full();
		case 'interrupted':
			return m.app_backups_return_interrupted();
		case 'unread':
			return m.app_backups_return_unread({ name: pathEnd(name, 2) });
		case 'busy':
			return m.app_backups_refused_busy();
		case 'folder':
			return name ? m.app_backups_refused_folder({ name }) : m.app_backups_refused_folder_other();
		case 'volume':
			return m.app_backups_refused_volume({ name });
		case 'paused':
			return m.app_backups_refused_paused({ name });
		case 'version':
			return m.app_backups_error_version({ version: name });
		case 'named':
			return m.app_backups_error_named({ version: name });
		case 'nestor':
			return m.app_backups_refused_nestor();
		default:
			return undefined;
	}
}

/** Why the server refused a copy or a return, in plain words. */
export function backupRefusalText(error: unknown): string {
	const message = extractApiErrorMessage(error);
	return obstacleText(extractApiErrorField(error), extractApiErrorValue(error)) ?? startErrorText(message) ?? message;
}

/** Why a return failed once it had started, when it is one of the known reasons. */
export function restoreErrorText(restore: ProjectRestoreStatus): string | undefined {
	return obstacleText(restore.obstacle, restore.obstacleBy) ?? startErrorText(restore.error);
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

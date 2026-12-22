import { m } from '#lib/paraglide/messages.js';
import type { HostingAppReason } from '#lib/types/hosting.js';
import { extractApiErrorField, extractApiErrorMessage } from '#lib/utils/api.js';

/** Why an app cannot join a group that has a share, in plain words. */
export function reasonText(reason: HostingAppReason | undefined): string {
	switch (reason) {
		case 'not-running':
			return m.spaces_reason_not_running();
		case 'nestor':
			return m.spaces_reason_nestor();
		default:
			return '';
	}
}

/** Why the server refused a change to a group, in plain words. */
export function refusalText(error: unknown): string {
	switch (extractApiErrorField(error)) {
		case 'name':
			return m.home_group_name_taken();
		case 'share':
			return m.home_group_share_too_small();
		case 'server':
			return m.home_group_server_full();
		case 'app':
			return m.home_group_app_refused();
		default:
			return extractApiErrorMessage(error);
	}
}

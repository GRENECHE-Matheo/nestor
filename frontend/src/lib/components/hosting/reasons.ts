import { m } from '#lib/paraglide/messages.js';
import type { HostingAppReason } from '#lib/types/hosting.js';

/** Why an app cannot join a space, in plain words. */
export function reasonText(reason: HostingAppReason | undefined): string {
	switch (reason) {
		case 'not-running':
			return m.spaces_reason_not_running();
		case 'several-containers':
			return m.spaces_reason_several();
		case 'nestor':
			return m.spaces_reason_nestor();
		default:
			return '';
	}
}

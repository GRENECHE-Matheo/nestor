import type { RemoteAccess } from '#lib/types/remote-access.js';

const WARN_BEFORE = 21 * 24 * 60 * 60 * 1000;

/** The private network asks for a new sign-in from time to time: it is easier to do at home, before the access stops. */
export function signInEndsSoon(access: RemoteAccess): boolean {
	return !!access.expiresAt && new Date(access.expiresAt).getTime() - Date.now() < WARN_BEFORE;
}

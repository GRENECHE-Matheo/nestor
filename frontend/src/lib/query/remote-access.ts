import { queryOptions } from '@tanstack/svelte-query';

import { queryKeys } from '#lib/query/query-keys.js';
import { remoteAccessService } from '#lib/services/remote-access-service.js';
import type { RemoteAccess } from '#lib/types/remote-access.js';

/** Follows closely while someone goes through the steps, or while a new sign-in is expected. */
function interval(access?: RemoteAccess) {
	if (!access || access.state === 'off') return false;
	return access.state === 'ready' && !access.actionUrl ? 10_000 : 2000;
}

export function remoteAccessQuery() {
	return queryOptions({
		queryKey: queryKeys.remoteAccess.all,
		queryFn: () => remoteAccessService.get(),
		refetchInterval: (query) => interval(query.state.data)
	});
}

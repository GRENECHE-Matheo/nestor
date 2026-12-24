import { queryOptions } from '@tanstack/svelte-query';

import { queryKeys } from '#lib/query/query-keys.js';
import { fileSharingService } from '#lib/services/file-sharing-service.js';

export function fileSharingQuery() {
	return queryOptions({
		queryKey: queryKeys.fileSharing.all,
		queryFn: () => fileSharingService.get(),
		refetchInterval: (query) => (query.state.data?.state === 'starting' ? 1500 : 20_000)
	});
}

/** The folders inside one of the server; without a path, where to start. */
export function serverFoldersQuery(path: string) {
	return queryOptions({
		queryKey: queryKeys.serverFolders.inside(path),
		queryFn: () => fileSharingService.folders(path),
		staleTime: 10_000,
		retry: false
	});
}

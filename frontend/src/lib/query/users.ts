import { queryOptions } from '@tanstack/svelte-query';

import { queryKeys } from '#lib/query/query-keys.js';
import { userService } from '#lib/services/user-service.js';
import type { SearchPaginationSortRequest } from '#lib/types/ui/pagination.js';

export function userListQuery(requestOptions: SearchPaginationSortRequest) {
	return queryOptions({
		queryKey: queryKeys.users.list(requestOptions),
		queryFn: () => userService.getUsers(requestOptions)
	});
}

/** Everyone who can sign in to this server. */
export function accountListQuery() {
	return userListQuery({ pagination: { page: 1, limit: -1 }, sort: { column: 'Username', direction: 'asc' } });
}

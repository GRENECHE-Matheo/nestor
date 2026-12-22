import { queryOptions } from '@tanstack/svelte-query';

import { queryKeys } from '#lib/query/query-keys.js';
import { hostingService } from '#lib/services/hosting-service.js';
import { hasPermission } from '#lib/utils/auth.js';

export function hostingOverviewQuery(environmentId: string) {
	return queryOptions({
		queryKey: queryKeys.hostingOverview(environmentId),
		queryFn: () => hostingService.overview(environmentId)
	});
}

export function hostingGroupsQuery(environmentId: string) {
	return queryOptions({
		queryKey: queryKeys.hostingGroups(environmentId),
		queryFn: () => hostingService.groups(environmentId),
		enabled: hasPermission('projects:list', environmentId),
		staleTime: 15_000
	});
}

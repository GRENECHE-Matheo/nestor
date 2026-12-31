import { queryOptions } from '@tanstack/svelte-query';

import { queryKeys } from '#lib/query/query-keys.js';
import { hostingService } from '#lib/services/hosting-service.js';
import type { UsagePeriod } from '#lib/types/usage.js';
import { hasPermission } from '#lib/utils/auth.js';

export function hostingOverviewQuery(environmentId: string) {
	return queryOptions({
		queryKey: queryKeys.hostingOverview(environmentId),
		queryFn: () => hostingService.overview(environmentId)
	});
}

/** What the server and its apps use; Nestor measures it every two minutes. */
export function usageQuery(environmentId: string, period: UsagePeriod) {
	return queryOptions({
		queryKey: queryKeys.hostingUsage(environmentId, period),
		queryFn: () => hostingService.usage(environmentId, period),
		refetchInterval: (query) => (query.state.data?.measuredAt ? 60_000 : 10_000),
		staleTime: 30_000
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

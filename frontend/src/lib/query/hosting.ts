import { queryOptions } from '@tanstack/svelte-query';

import { queryKeys } from '#lib/query/query-keys.js';
import { hostingService } from '#lib/services/hosting-service.js';

export function hostingOverviewQuery(environmentId: string) {
	return queryOptions({
		queryKey: queryKeys.hostingOverview(environmentId),
		queryFn: () => hostingService.overview(environmentId)
	});
}

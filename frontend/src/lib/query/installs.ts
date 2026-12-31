import { queryOptions } from '@tanstack/svelte-query';

import { installService } from '#lib/services/install-service.js';
import { LOCAL_DOCKER_ENVIRONMENT_ID } from '#lib/stores/environment.store.svelte.js';
import type { InstallJob } from '#lib/types/install.js';
import { hasPermission } from '#lib/utils/auth.js';

export const jobEnded = (job?: InstallJob) => job?.state === 'done' || job?.state === 'failed';

/** The installs to follow: those that go on, and those that ended while their window was closed. */
export const installsQuery = () =>
	queryOptions({
		queryKey: ['install', 'jobs'],
		queryFn: () => installService.jobs(),
		enabled: hasPermission('projects:read', LOCAL_DOCKER_ENVIRONMENT_ID),
		retry: false,
		staleTime: 0,
		refetchInterval: (query) => (query.state.data?.some((job) => !jobEnded(job)) ? 4000 : false)
	});

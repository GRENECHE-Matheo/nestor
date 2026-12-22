import { hostingOverviewQuery } from '#lib/query/hosting.js';
import { environmentStore, LOCAL_DOCKER_ENVIRONMENT_ID } from '#lib/stores/environment.store.svelte.js';

import type { PageLoad } from './$types';

// Spaces share the server Nestor runs on, so they always use its own engine.
export const load: PageLoad = async ({ parent }) => {
	const [{ queryClient }] = await Promise.all([parent(), environmentStore.ready]);
	void queryClient.prefetchQuery(hostingOverviewQuery(LOCAL_DOCKER_ENVIRONMENT_ID));
	return {};
};

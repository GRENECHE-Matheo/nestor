import { projectBackupsOverviewQuery } from '#lib/query/projects.js';
import { environmentStore, LOCAL_DOCKER_ENVIRONMENT_ID } from '#lib/stores/environment.store.svelte.js';

import type { PageLoad } from './$types';

// Like the home page, this one is about the server Nestor runs on.
export const load: PageLoad = async ({ parent }) => {
	const [{ queryClient }] = await Promise.all([parent(), environmentStore.ready]);
	void queryClient.prefetchQuery(projectBackupsOverviewQuery(LOCAL_DOCKER_ENVIRONMENT_ID));
	return {};
};

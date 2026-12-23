import { accountListQuery } from '#lib/query/users.js';
import { environmentStore } from '#lib/stores/environment.store.svelte.js';

import type { PageLoad } from './$types';

export const load: PageLoad = async ({ parent }) => {
	const [{ queryClient }] = await Promise.all([parent(), environmentStore.ready]);
	void queryClient.prefetchQuery(accountListQuery());
	return {};
};

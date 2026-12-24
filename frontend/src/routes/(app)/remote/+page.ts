import { remoteAccessQuery } from '#lib/query/remote-access.js';

import type { PageLoad } from './$types';

export const load: PageLoad = async ({ parent }) => {
	const { queryClient } = await parent();
	void queryClient.prefetchQuery(remoteAccessQuery());
	return {};
};

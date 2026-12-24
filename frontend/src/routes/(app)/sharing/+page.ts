import { fileSharingQuery } from '#lib/query/file-sharing.js';

import type { PageLoad } from './$types';

export const load: PageLoad = async ({ parent }) => {
	const { queryClient } = await parent();
	void queryClient.prefetchQuery(fileSharingQuery());
	return {};
};

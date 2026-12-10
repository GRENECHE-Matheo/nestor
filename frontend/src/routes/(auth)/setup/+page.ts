import { resolve } from '$app/paths';
import { redirect } from '@sveltejs/kit';

import { setupStatusQuery } from '#lib/query/auth.js';
import { getEffectiveLandingPage } from '#lib/utils/navigation.js';
import { tryCatch } from '#lib/utils/try-catch.js';

import type { PageLoad } from './$types';

export const load: PageLoad = async ({ parent }) => {
	const data = await parent();

	if (data.user) {
		throw redirect(302, getEffectiveLandingPage());
	}

	// Only a fresh install with no account shows this screen; everyone else signs in.
	const setupStatus = await tryCatch(data.queryClient.query({ ...setupStatusQuery(), staleTime: 0, retry: false })).then(
		(result) => (result.error ? null : result.data)
	);
	if (setupStatus?.required !== true) {
		throw redirect(302, resolve('/(auth)/login/[[mode]]', {}));
	}

	return {
		versionInformation: data.versionInformation,
		codeRequired: setupStatus.codeRequired
	};
};

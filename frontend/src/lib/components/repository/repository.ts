import { queryOptions } from '@tanstack/svelte-query';

import { m } from '#lib/paraglide/messages.js';
import { installService } from '#lib/services/install-service.js';
import { LOCAL_DOCKER_ENVIRONMENT_ID } from '#lib/stores/environment.store.svelte.js';
import type { GitCommit } from '#lib/types/install.js';
import { hasPermission } from '#lib/utils/auth.js';
import { formatDate } from '#lib/utils/formatting.js';

/** The address of a repository without what the person did not type, such as https:// and .git. */
export const shownAddress = ({ url, page }: { url: string; page?: string }) =>
	(page || url).replace(/^https?:\/\//, '').replace(/\.git$/, '');

/** Tells whether two addresses lead to the same repository: .git at the end is a matter of taste. */
export function sameRepository(one: string, other: string): boolean {
	const bare = (url: string) => url.replace(/\/+$/, '').replace(/\.git$/, '');
	return bare(one) === bare(other);
}

export function repositoryHost({ url, page }: { url: string; page?: string }): string {
	const host = shownAddress({ url, page }).split(/[/:]/)[0] ?? '';
	if (host === 'github.com') return 'GitHub';
	if (host === 'gitlab.com') return 'GitLab';
	return host.replace(/^[^@]*@/, '');
}

/** A version of an app from a repository, by its date and what its author wrote. */
export function versionName(commit: GitCommit): string {
	// The versions that ran before Nestor kept their dates are known by their commit alone.
	if (!commit.title || commit.date.startsWith('0001')) return m.repository_version_commit({ commit: commit.hash.slice(0, 7) });
	return m.repository_version({ date: formatDate(commit.date), title: commit.title });
}

/** Where an app comes from; looked at again while its version changes. */
export const originQuery = (projectId: string) =>
	queryOptions({
		queryKey: ['install', 'origin', projectId],
		queryFn: () => installService.origin(projectId),
		enabled: hasPermission('projects:read', LOCAL_DOCKER_ENVIRONMENT_ID),
		staleTime: 60_000,
		refetchInterval: (query) => (query.state.data?.job ? 3000 : false)
	});

/** Another version is built and started, and may ask for more than the one in use. */
export const canChangeVersion = () =>
	['projects:update', 'projects:deploy'].every((permission) => hasPermission(permission, LOCAL_DOCKER_ENVIRONMENT_ID));

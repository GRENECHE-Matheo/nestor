<script lang="ts">
	import { resolve } from '$app/paths';
	import { page } from '$app/state';
	import { createQuery } from '@tanstack/svelte-query';

	import { Button } from '#lib/components/ui/button/index.js';
	import { AlertIcon } from '#lib/icons/index.js';
	import { m } from '#lib/paraglide/messages.js';
	import { remoteAccessQuery } from '#lib/query/remote-access.js';
	import userStore from '#lib/stores/user-store.svelte.js';
	import { canReachAccessSurfaceUrl } from '#lib/utils/auth.js';
	import { formatRelativeTime } from '#lib/utils/formatting.js';
	import { signInEndsSoon } from '#lib/utils/remote-access.js';

	const remotePage = resolve('/(app)/remote');
	const query = createQuery(() => ({
		...remoteAccessQuery(),
		enabled: canReachAccessSurfaceUrl(page.data['permissionsManifest'], remotePage, userStore.current),
		staleTime: 5 * 60_000,
		refetchInterval: false as const
	}));
	const notice = $derived.by(() => {
		const access = query.data;
		if (access?.state === 'failed') return { text: m.remote_down(), action: m.common_view_details() };
		if (access?.state === 'signIn' && access.linked) return { text: m.remote_expired(), action: m.remote_renew() };
		if (access?.state === 'ready' && signInEndsSoon(access)) {
			return { text: m.remote_ends({ when: formatRelativeTime(access.expiresAt) }), action: m.remote_renew() };
		}
		return undefined;
	});
</script>

{#if notice}
	<div class="flex flex-wrap items-center gap-3 rounded-xl border border-warning/40 bg-warning/5 p-3 text-sm" role="status">
		<AlertIcon class="size-5 shrink-0 text-warning" />
		<span class="min-w-40 flex-1">{notice.text}</span>
		<Button size="sm" variant="outline" href={remotePage}>{notice.action}</Button>
	</div>
{/if}

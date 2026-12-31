<script lang="ts">
	import { resolve } from '$app/paths';
	import { page } from '$app/state';
	import { createQuery } from '@tanstack/svelte-query';
	import { PersistedState } from 'runed';

	import { alertText } from '#lib/components/hosting/usage-alerts.js';
	import { Button } from '#lib/components/ui/button/index.js';
	import { AlertIcon } from '#lib/icons/index.js';
	import { m } from '#lib/paraglide/messages.js';
	import { usageQuery } from '#lib/query/hosting.js';
	import { LOCAL_DOCKER_ENVIRONMENT_ID } from '#lib/stores/environment.store.svelte.js';
	import userStore from '#lib/stores/user-store.svelte.js';
	import type { UsageAlert } from '#lib/types/usage.js';
	import { canReachAccessSurfaceUrl } from '#lib/utils/auth.js';

	/** Names an app as its tiles do. */
	let { appName }: { appName: (projectId: string, name: string) => string } = $props();

	const WEEK = 7 * 24 * 60 * 60 * 1000;
	const usagePage = resolve('/(app)/projects/usage');
	const query = createQuery(() => ({
		...usageQuery(LOCAL_DOCKER_ENVIRONMENT_ID, 'now'),
		enabled: canReachAccessSurfaceUrl(page.data['permissionsManifest'], usagePage, userStore.current)
	}));
	// What someone chose not to hear about for a while, on this device.
	const later = new PersistedState<Record<string, number>>('nestor.usage.later', {});
	const key = (alert: UsageAlert) => `${alert.code}:${alert.projectId ?? ''}`;
	const alert = $derived((query.data?.alerts ?? []).find((item) => (later.current[key(item)] ?? 0) < query.dataUpdatedAt));

	function postpone(item: UsageAlert) {
		const now = Date.now();
		const kept = Object.entries(later.current).filter(([, until]) => until > now);
		later.current = { ...Object.fromEntries(kept), [key(item)]: now + WEEK };
	}
</script>

{#if alert}
	<div class="flex flex-wrap items-center gap-3 rounded-xl border border-warning/40 bg-warning/5 p-3 text-sm" role="status">
		<AlertIcon class="size-5 shrink-0 text-warning" />
		<span class="min-w-40 flex-1">{alertText(alert, appName(alert.projectId ?? '', alert.name ?? ''))}</span>
		<div class="flex gap-2">
			<Button size="sm" variant="ghost" onclick={() => postpone(alert)}>{m.usage_later()}</Button>
			<Button size="sm" variant="outline" href={usagePage}>{m.common_view_details()}</Button>
		</div>
	</div>
{/if}

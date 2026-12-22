<script lang="ts">
	import { createQuery } from '@tanstack/svelte-query';

	import TakeoverDialog from '#lib/components/takeover/takeover-dialog.svelte';
	import { Button } from '#lib/components/ui/button/index.js';
	import { m } from '#lib/paraglide/messages.js';
	import { queryKeys } from '#lib/query/query-keys.js';
	import { takeoverService } from '#lib/services/takeover-service.js';
	import { LOCAL_DOCKER_ENVIRONMENT_ID } from '#lib/stores/environment.store.svelte.js';
	import userStore from '#lib/stores/user-store.svelte.js';
	import type { TakeoverApp } from '#lib/types/takeover.js';
	import { hasPermission } from '#lib/utils/auth.js';
	import { prettyName } from '#lib/utils/home-board.svelte.js';

	// Nestor only backs up the apps it manages: the others are listed with the way to hand them over.
	let { onTaken }: { onTaken: () => void } = $props();

	const canTake = $derived(!!userStore.current?.isGlobalAdmin && hasPermission('projects:create', LOCAL_DOCKER_ENVIRONMENT_ID));
	const appsQuery = createQuery(() => ({
		queryKey: queryKeys.takeover.apps,
		queryFn: () => takeoverService.apps(),
		enabled: canTake
	}));
	const apps = $derived(appsQuery.data ?? []);
	let chosen = $state<TakeoverApp>();
	let taking = $state(false);
</script>

{#if canTake && apps.length > 0}
	<details
		class="rounded-2xl border p-4 mobile-layout:rounded-3xl mobile-layout:border-0 mobile-layout:bg-(--m3-surface-container)"
	>
		<summary class="cursor-pointer font-medium">{m.app_backups_outside_title()} ({apps.length})</summary>
		<p class="my-2 text-sm text-muted-foreground">{m.app_backups_outside_text()}</p>
		<ul class="divide-y">
			{#each apps as app (app.containerId)}
				<li class="flex items-center gap-3 py-2">
					<span class="min-w-0 flex-1 truncate text-sm">{prettyName(app.name)}</span>
					<Button
						size="sm"
						variant="outline"
						class="shrink-0"
						onclick={() => {
							chosen = app;
							taking = true;
						}}>{m.takeover_button()}</Button
					>
				</li>
			{/each}
		</ul>
	</details>
{/if}

{#if chosen}
	<TakeoverDialog containerId={chosen.containerId} bind:open={taking} onDone={onTaken} />
{/if}

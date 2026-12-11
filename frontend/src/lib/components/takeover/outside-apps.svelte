<script lang="ts">
	import { goto } from '$app/navigation';
	import { resolve } from '$app/paths';
	import { createQuery } from '@tanstack/svelte-query';

	import { Badge } from '#lib/components/ui/badge/index.js';
	import { Button } from '#lib/components/ui/button/index.js';
	import { ContainersIcon, ProjectsIcon } from '#lib/icons/index.js';
	import { m } from '#lib/paraglide/messages.js';
	import { queryKeys } from '#lib/query/query-keys.js';
	import { takeoverService } from '#lib/services/takeover-service.js';
	import { LOCAL_DOCKER_ENVIRONMENT_ID } from '#lib/stores/environment.store.svelte.js';
	import userStore from '#lib/stores/user-store.svelte.js';
	import type { TakeoverApp } from '#lib/types/takeover.js';
	import { hasPermission } from '#lib/utils/auth.js';
	import { environmentHref } from '#lib/utils/environments.js';
	import { saveUserPreferences } from '#lib/utils/user-preferences.js';

	import TakeoverDialog from './takeover-dialog.svelte';

	// The apps another tool (or someone, by hand) started on this server: one click hands each over to Nestor.
	let { onTaken }: { onTaken?: () => void } = $props();

	const board = $derived(userStore.current?.preferences?.homeBoard);
	const canMigrate = $derived(hasPermission('projects:create', LOCAL_DOCKER_ENVIRONMENT_ID));
	async function manageAll() {
		if (board?.showAll || (await saveUserPreferences({ homeBoard: { ...board, showAll: true } }))) {
			await goto(resolve('/(app)/home'));
		}
	}
	const appsQuery = createQuery(() => ({
		queryKey: queryKeys.takeover.apps,
		queryFn: () => takeoverService.apps(),
		enabled: hasPermission('containers:read', LOCAL_DOCKER_ENVIRONMENT_ID)
	}));
	const apps = $derived(appsQuery.data ?? []);
	let chosen = $state<TakeoverApp | null>(null);
	let open = $state(false);

	function choose(app: TakeoverApp) {
		chosen = app;
		open = true;
	}

	const managerLabel = (app: TakeoverApp) =>
		app.manager === 'portainer' ? 'Portainer' : app.manager === 'compose' ? 'Compose' : m.takeover_apps_manual();
</script>

{#if apps.length > 0}
	<section class="flex flex-col gap-3 rounded-2xl border border-primary/30 bg-primary/5 p-4">
		<div class="flex flex-wrap items-center gap-3">
			<div class="min-w-48 flex-1">
				<p class="font-medium">{m.takeover_apps_title()} ({apps.length})</p>
				<p class="text-sm text-muted-foreground">{board?.showAll ? m.apps_auto_active() : m.apps_auto_hint()}</p>
			</div>
			<Button size="sm" onclick={manageAll}>{board?.showAll ? m.apps_open_home() : m.apps_manage_all()}</Button>
		</div>
		{#if canMigrate}
			<details>
				<summary class="cursor-pointer text-sm font-medium">{m.apps_migrate_title()}</summary>
				<p class="my-2 text-sm text-muted-foreground">{m.apps_migrate_hint()}</p>
				<ul class="grid gap-2 sm:grid-cols-2 xl:grid-cols-3">
					{#each apps as app (app.containerId)}
						<li class="flex items-center gap-3 rounded-xl border bg-background/60 p-3">
							<span class="flex size-9 shrink-0 items-center justify-center rounded-xl bg-primary/15 text-primary">
								{#if app.containers.length > 1}<ProjectsIcon class="size-5" />{:else}<ContainersIcon class="size-5" />{/if}
							</span>
							<span class="flex min-w-0 flex-1 flex-col gap-1">
								<span class="truncate text-sm font-medium">{app.name}</span>
								<span><Badge variant="gray" size="sm">{managerLabel(app)}</Badge></span>
							</span>
							<Button variant="outline" size="sm" class="shrink-0" onclick={() => choose(app)}>{m.apps_migrate_plan()}</Button>
						</li>
					{/each}
				</ul>
			</details>
		{/if}
	</section>
{/if}

{#if chosen}
	<TakeoverDialog
		containerId={chosen.containerId}
		bind:open
		onDone={(result) => {
			onTaken?.();
			void goto(environmentHref(`/projects/${result.projectId}`, LOCAL_DOCKER_ENVIRONMENT_ID));
		}}
	/>
{/if}

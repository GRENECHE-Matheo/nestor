<script lang="ts">
	import { goto } from '$app/navigation';
	import { createQuery } from '@tanstack/svelte-query';

	import { Badge } from '#lib/components/ui/badge/index.js';
	import { Button } from '#lib/components/ui/button/index.js';
	import { ContainersIcon, ProjectsIcon } from '#lib/icons/index.js';
	import { m } from '#lib/paraglide/messages.js';
	import { queryKeys } from '#lib/query/query-keys.js';
	import { takeoverService } from '#lib/services/takeover-service.js';
	import { LOCAL_DOCKER_ENVIRONMENT_ID } from '#lib/stores/environment.store.svelte.js';
	import type { TakeoverApp } from '#lib/types/takeover.js';
	import { environmentHref } from '#lib/utils/environments.js';

	import TakeoverDialog from './takeover-dialog.svelte';

	// The apps another tool (or someone, by hand) started on this server: one click hands each over to Nestor.
	let { onTaken }: { onTaken?: () => void } = $props();

	const appsQuery = createQuery(() => ({
		queryKey: queryKeys.takeover.apps,
		queryFn: () => takeoverService.apps()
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
		<div class="flex flex-col gap-0.5">
			<p class="font-medium">{m.takeover_apps_title()}</p>
			<p class="text-sm text-muted-foreground">{m.takeover_apps_hint()}</p>
		</div>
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
					<Button size="sm" class="shrink-0" onclick={() => choose(app)}>{m.takeover_button()}</Button>
				</li>
			{/each}
		</ul>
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

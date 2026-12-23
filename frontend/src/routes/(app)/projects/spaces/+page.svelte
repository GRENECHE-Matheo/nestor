<script lang="ts">
	import { createMutation, createQuery, useQueryClient } from '@tanstack/svelte-query';
	import { toast } from 'svelte-sonner';

	import { openConfirmDialog } from '#lib/components/confirm-dialog/index.js';
	import {
		APP_DRAG_TYPE,
		type AppDrag,
		MIB,
		NANO_PER_CPU,
		memory,
		memoryNeeded,
		spaceColor
	} from '#lib/components/hosting/amounts.js';
	import { reasonText, refusalText } from '#lib/components/hosting/reasons.js';
	import ServerGauge from '#lib/components/hosting/server-gauge.svelte';
	import SpaceCard from '#lib/components/hosting/space-card.svelte';
	import Nestor from '#lib/components/nestor/nestor.svelte';
	import { Button } from '#lib/components/ui/button/index.js';
	import { Input } from '#lib/components/ui/input/index.js';
	import { Label } from '#lib/components/ui/label/index.js';
	import * as ResponsiveDialog from '#lib/components/ui/responsive-dialog/index.js';
	import { Skeleton } from '#lib/components/ui/skeleton/index.js';
	import { Spinner } from '#lib/components/ui/spinner/index.js';
	import { useAppFaces } from '#lib/hooks/use-app-faces.svelte.js';
	import { AddIcon } from '#lib/icons/index.js';
	import { m } from '#lib/paraglide/messages.js';
	import { hostingOverviewQuery } from '#lib/query/hosting.js';
	import { queryKeys } from '#lib/query/query-keys.js';
	import { hostingService } from '#lib/services/hosting-service.js';
	import { LOCAL_DOCKER_ENVIRONMENT_ID } from '#lib/stores/environment.store.svelte.js';
	import type { HostingOverview, HostingSpace } from '#lib/types/hosting.js';
	import { extractApiErrorMessage } from '#lib/utils/api.js';

	const env = LOCAL_DOCKER_ENVIRONMENT_ID;
	const queryClient = useQueryClient();
	const overviewQuery = createQuery(() => ({ ...hostingOverviewQuery(env), refetchInterval: 30_000 }));
	// The apps go by the name they have on the home page.
	const faces = useAppFaces(env);
	const named = <App extends { projectId: string; name: string }>(app: App): App => ({
		...app,
		name: faces.of({ projectId: app.projectId, projectName: app.name }).name
	});
	const overview = $derived.by(() => {
		const data = overviewQuery.data;
		if (!data) return undefined;
		return {
			...data,
			apps: data.apps.map(named),
			spaces: data.spaces.map((space) => ({ ...space, apps: space.apps.map(named) }))
		};
	});

	// Every change returns the new overview; one change at a time, so revisions stay current.
	const change = createMutation(() => ({
		mutationFn: (action: () => Promise<HostingOverview | void>) => action(),
		onSuccess: async (next: HostingOverview | void) => {
			if (next) queryClient.setQueryData(queryKeys.hostingOverview(env), next);
			else await queryClient.invalidateQueries({ queryKey: queryKeys.hostingOverview(env) });
		},
		onError: async (error: Error) => {
			toast.error(m.spaces_action_failed(), { description: refusalText(error) });
			await queryClient.invalidateQueries({ queryKey: queryKeys.hostingOverview(env) });
		},
		// The home page shows the same groups.
		onSettled: () => queryClient.invalidateQueries({ queryKey: queryKeys.hostingGroups(env) })
	}));
	const busy = $derived(change.isPending);

	function spaceOf(id: string | undefined): HostingSpace | undefined {
		return overview?.spaces.find((space) => space.id === id);
	}

	function place(target: HostingSpace, drag: AppDrag) {
		const source = spaceOf(drag.from);
		const joining = (source?.apps ?? overview?.apps ?? []).find((app) => app.projectId === drag.projectId);
		const needed = memoryNeeded([...target.apps, ...(joining ? [joining] : [])]);
		if (needed * MIB > target.memoryBytes) {
			toast.error(m.spaces_app_needs_more({ space: target.name }), {
				description: m.spaces_app_needs_more_hint({ memory: memory(needed * MIB) })
			});
			return;
		}
		change.mutate(async () => {
			const latest = source ? await hostingService.removeApp(env, source.id, source.revision, drag.projectId) : overview;
			const current = latest?.spaces.find((space) => space.id === target.id) ?? target;
			return hostingService.placeApp(env, current.id, current.revision, drag.projectId);
		});
	}

	function remove(space: HostingSpace, projectId: string) {
		change.mutate(() => hostingService.removeApp(env, space.id, space.revision, projectId));
	}

	function confirmDelete(space: HostingSpace) {
		openConfirmDialog({
			title: m.spaces_delete_title({ name: space.name }),
			message: m.spaces_delete_text(),
			confirm: {
				label: m.common_delete(),
				destructive: true,
				action: () => change.mutate(() => hostingService.deleteSpace(env, space.id, space.revision))
			}
		});
	}

	// A new space starts with a quarter of what is free, so it is ready for apps at once.
	function startingShare(current: HostingOverview): { memoryMiB: number; cpus: number } | null {
		const memoryMiB = Math.floor(current.freeMemoryBytes / MIB / 4 / 64) * 64;
		const cpus = Math.floor((current.freeCpuNano / NANO_PER_CPU / 4) * 20) / 20;
		return memoryMiB >= 64 && cpus >= 0.05 ? { memoryMiB, cpus } : null;
	}

	let createOpen = $state(false);
	let newName = $state('');

	function create(event: SubmitEvent) {
		event.preventDefault();
		const name = newName.trim();
		if (!name || !overview) return;
		const share = startingShare(overview);
		change.mutate(
			async () => {
				const created = await hostingService.createSpace(env, name);
				if (!share) {
					toast.info(m.spaces_server_full());
					return;
				}
				return hostingService.setShare(env, created.id, { revision: created.revision, ...share });
			},
			{
				onSuccess: () => {
					createOpen = false;
					newName = '';
				}
			}
		);
	}

	let trayOver = $state(false);

	function readDrag(event: DragEvent): AppDrag | null {
		const raw = event.dataTransfer?.getData(APP_DRAG_TYPE);
		if (!raw) return null;
		try {
			return JSON.parse(raw) as AppDrag;
		} catch {
			return null;
		}
	}
</script>

<div class="flex flex-col gap-6">
	<header class="flex flex-col gap-4 sm:flex-row sm:items-center sm:justify-between">
		<div class="flex flex-col gap-1">
			<h1 class="text-2xl font-semibold tracking-tight md:text-3xl mobile-layout:hidden">{m.spaces_title()}</h1>
			<p class="max-w-2xl text-sm text-muted-foreground">{m.spaces_subtitle()}</p>
		</div>
		<Button disabled={!overview || busy} onclick={() => (createOpen = true)}>
			<AddIcon class="size-4" />{m.home_add_group()}
		</Button>
	</header>

	{#if overviewQuery.isPending}
		<Skeleton class="h-40" />
		<div class="grid gap-4 sm:grid-cols-2 xl:grid-cols-3">
			<Skeleton class="h-72" />
			<Skeleton class="h-72" />
		</div>
	{:else if overviewQuery.isError || !overview}
		<div class="flex flex-col items-center gap-3 rounded-2xl border border-dashed p-8 text-center">
			<Nestor pose="oops" size={96} />
			<p class="font-medium">{m.spaces_unavailable()}</p>
			<p class="max-w-md text-sm text-muted-foreground">{extractApiErrorMessage(overviewQuery.error)}</p>
			<Button variant="outline" onclick={() => overviewQuery.refetch()}>{m.common_retry()}</Button>
		</div>
	{:else}
		<ServerGauge {overview} />

		{#if overview.spaces.length === 0}
			<div class="flex flex-col items-center gap-3 rounded-2xl border border-dashed p-8 text-center">
				<Nestor pose="idle" size={96} />
				<p class="font-medium">{m.spaces_empty_title()}</p>
				<p class="max-w-md text-sm text-muted-foreground">{m.spaces_empty_text()}</p>
				<Button disabled={busy} onclick={() => (createOpen = true)}>
					<AddIcon class="size-4" />{m.home_add_group()}
				</Button>
			</div>
		{:else}
			<div class="grid gap-4 sm:grid-cols-2 xl:grid-cols-3">
				{#each overview.spaces as space, index (space.id)}
					<SpaceCard
						{space}
						color={spaceColor(index)}
						maxCpuNano={space.cpuNano + overview.freeCpuNano}
						maxMemoryBytes={space.memoryBytes + overview.freeMemoryBytes}
						apps={overview.apps}
						{busy}
						onShare={(share) =>
							change.mutate(() => hostingService.setShare(env, space.id, { revision: space.revision, ...share }))}
						onParts={(parts) => change.mutate(() => hostingService.setParts(env, space.id, space.revision, parts))}
						onPlace={(drag) => place(space, drag)}
						onRemove={(projectId) => remove(space, projectId)}
						onRename={(name) => change.mutate(() => hostingService.renameSpace(env, space.id, space.revision, name))}
						onDelete={() => confirmDelete(space)}
					/>
				{/each}
			</div>
		{/if}

		{#if overview.apps.length > 0}
			<section
				class="flex flex-col gap-3 rounded-2xl border p-4 transition-colors {trayOver ? 'border-primary bg-primary/5' : ''}"
				aria-label={m.spaces_others()}
				ondragover={(event) => {
					const types = event.dataTransfer?.types ?? [];
					if (!types.includes(APP_DRAG_TYPE) || busy) return;
					event.preventDefault();
					trayOver = true;
				}}
				ondragleave={() => (trayOver = false)}
				ondrop={(event) => {
					trayOver = false;
					const drag = readDrag(event);
					const source = spaceOf(drag?.from);
					if (!drag || !source) return;
					event.preventDefault();
					remove(source, drag.projectId);
				}}
			>
				<h2 class="font-medium">{m.spaces_others()}</h2>
				<ul class="flex flex-wrap gap-2">
					{#each overview.apps as app (app.projectId)}
						{#if app.reason}
							<li
								class="flex flex-col rounded-xl border border-dashed px-3 py-1.5 text-sm opacity-60"
								title={reasonText(app.reason)}
							>
								<span class="font-medium">{app.name}</span>
								<span class="text-xs text-muted-foreground">{reasonText(app.reason)}</span>
							</li>
						{:else}
							<li
								class="cursor-grab rounded-xl border bg-card px-3 py-1.5 text-sm font-medium select-none active:cursor-grabbing"
								draggable={!busy}
								ondragstart={(event) => {
									event.dataTransfer?.setData(APP_DRAG_TYPE, JSON.stringify({ projectId: app.projectId } satisfies AppDrag));
									if (event.dataTransfer) event.dataTransfer.effectAllowed = 'move';
								}}
							>
								{app.name}
							</li>
						{/if}
					{/each}
				</ul>
			</section>
		{/if}
	{/if}
</div>

<ResponsiveDialog.Root bind:open={createOpen} title={m.home_add_group()} contentClass="sm:max-w-md">
	<form id="space-form" onsubmit={create} class="grid gap-2 py-4">
		<Label for="space-name">{m.common_name()}</Label>
		<Input id="space-name" bind:value={newName} placeholder={m.spaces_name_placeholder()} maxlength={63} required />
	</form>

	{#snippet footer()}
		<div class="flex justify-end gap-2">
			<Button variant="ghost" onclick={() => (createOpen = false)}>{m.common_cancel()}</Button>
			<Button type="submit" form="space-form" disabled={busy || !newName.trim()}>
				{#if busy}<Spinner />{/if}
				{m.common_create()}
			</Button>
		</div>
	{/snippet}
</ResponsiveDialog.Root>

<script lang="ts">
	import { page } from '$app/state';
	import { useQueryClient } from '@tanstack/svelte-query';

	import Nestor from '#lib/components/nestor/nestor.svelte';
	import { Button } from '#lib/components/ui/button/index.js';
	import { Skeleton } from '#lib/components/ui/skeleton/index.js';
	import { useAppBackups } from '#lib/hooks/use-app-backups.svelte.js';
	import { useAppFaces } from '#lib/hooks/use-app-faces.svelte.js';
	import { useBackupPlan } from '#lib/hooks/use-backup-plan.svelte.js';
	import { m } from '#lib/paraglide/messages.js';
	import { queryKeys } from '#lib/query/query-keys.js';
	import { LOCAL_DOCKER_ENVIRONMENT_ID } from '#lib/stores/environment.store.svelte.js';
	import { extractApiErrorMessage } from '#lib/utils/api.js';
	import { isWorking, urgency } from '#lib/utils/app-backups.js';
	import { bytes } from '#lib/utils/formatting.js';

	import AppBackupsSheet from './components/app-backups-sheet.svelte';
	import AppRow from './components/app-row.svelte';
	import AutomaticCard from './components/automatic-card.svelte';
	import GroupList from './components/group-list.svelte';
	import GroupSheet from './components/group-sheet.svelte';
	import KeyNotice from './components/key-notice.svelte';
	import OutsideList from './components/outside-list.svelte';
	import RecoveryCard from './components/recovery-card.svelte';
	import UpdateCopies from './components/update-copies.svelte';

	const queryClient = useQueryClient();
	const backups = useAppBackups();
	const faces = useAppFaces(LOCAL_DOCKER_ENVIRONMENT_ID);
	const overview = $derived(backups.query.data);
	const control = useBackupPlan(() => overview?.clockOffset);

	// What needs someone first, then by name.
	const apps = $derived(
		(overview?.apps ?? [])
			.map((app) => ({ app, face: faces.of(app) }))
			.toSorted(
				(one, other) =>
					urgency(other.app) - urgency(one.app) ||
					Number(!!other.app.fuller) - Number(!!one.app.fuller) ||
					one.face.name.localeCompare(other.face.name)
			)
	);

	// A link can open an app right away, as the home page does.
	let chosen = $state(page.url.searchParams.get('app'));
	let open = $state(!!page.url.searchParams.get('app'));
	const shown = $derived(apps.find(({ app }) => app.projectId === chosen));

	const groups = $derived(
		faces.groups
			.map(({ id, name, projectIds }) => ({
				id,
				name,
				members: projectIds.flatMap((projectId) => apps.find(({ app }) => app.projectId === projectId) ?? [])
			}))
			.filter((group) => group.members.length > 1)
	);
	let chosenGroup = $state(page.url.searchParams.get('group'));
	let groupOpen = $state(!!page.url.searchParams.get('group'));
	const shownGroup = $derived(groups.find((group) => group.id === chosenGroup));

	function openApp(projectId: string) {
		groupOpen = false;
		chosen = projectId;
		open = true;
	}

	const store = $derived(overview?.store);
	const size = (value: number) => bytes.format(value) ?? '';
</script>

<div class="mx-auto flex w-full max-w-4xl flex-col gap-6 mobile-layout:gap-4">
	<header>
		<h1 class="text-2xl font-semibold tracking-tight md:text-3xl mobile-layout:hidden">{m.backups()}</h1>
		<p class="mt-1 text-sm text-muted-foreground">{m.app_backups_subtitle()}</p>
	</header>

	{#if backups.query.isPending}
		<Skeleton class="h-28 w-full" />
		<Skeleton class="h-64 w-full" />
	{:else if !overview}
		<div class="flex flex-col items-center gap-3 rounded-2xl border p-8 text-center" role="alert">
			<Nestor pose="oops" size={96} />
			<p class="font-medium">{m.app_backups_unavailable()}</p>
			<p class="text-sm text-muted-foreground">{extractApiErrorMessage(backups.query.error)}</p>
			<Button variant="outline" onclick={() => backups.query.refetch()}>{m.common_retry()}</Button>
		</div>
	{:else if apps.length === 0 && !overview.keyUnsaved}
		<div class="flex flex-col items-center gap-3 rounded-2xl border border-dashed p-8 text-center">
			<Nestor pose="sleep" size={96} />
			<p class="font-medium">{m.app_backups_empty()}</p>
			<p class="text-sm text-muted-foreground">{m.app_backups_empty_text()}</p>
		</div>
	{:else}
		{#if overview.keyUnsaved}
			<KeyNotice {backups} />
		{/if}
		{#if apps.some(({ app }) => app.lost && (overview.searching || app.lastGood || isWorking(app)))}
			<RecoveryCard {apps} searching={overview.searching} {backups} />
		{:else}
			<AutomaticCard {control} apps={overview.apps} />
		{/if}
		<div class="grid gap-3">
			<ul
				class="divide-y overflow-hidden rounded-2xl border bg-card mobile-layout:rounded-3xl mobile-layout:border-0 mobile-layout:bg-(--m3-surface-container)"
			>
				{#each apps as { app, face } (app.projectId)}
					<li>
						<AppRow {app} {face} onOpen={() => openApp(app.projectId)} />
					</li>
				{/each}
			</ul>
			{#if store}
				<p class="px-1 text-xs text-muted-foreground">
					{m.app_backups_store({ used: size(store.used), free: size(store.free) })}
					{#if store.sameDisk}{m.app_backups_same_disk()}{/if}
				</p>
			{/if}
		</div>
		{#if groups.length > 0}
			<GroupList
				{groups}
				onOpen={(id) => {
					chosenGroup = id;
					groupOpen = true;
				}}
			/>
		{/if}
		<UpdateCopies />
	{/if}

	<OutsideList
		onTaken={() => queryClient.invalidateQueries({ queryKey: queryKeys.projects.backupsOverview(LOCAL_DOCKER_ENVIRONMENT_ID) })}
	/>
</div>

{#if shownGroup}
	<GroupSheet bind:open={groupOpen} name={shownGroup.name} members={shownGroup.members} {backups} onOpenApp={openApp} />
{/if}

{#if shown}
	<AppBackupsSheet bind:open app={shown.app} face={shown.face} {backups} {control} />
{/if}

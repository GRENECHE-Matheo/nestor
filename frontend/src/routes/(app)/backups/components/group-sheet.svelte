<script lang="ts" module>
	import type { AppFace } from '#lib/hooks/use-app-faces.svelte.js';
	import type { ProjectBackupStatus } from '#lib/types/project.js';

	export type GroupMember = { app: ProjectBackupStatus; face: AppFace };
</script>

<script lang="ts">
	import { createQueries, keepPreviousData } from '@tanstack/svelte-query';

	import { openConfirmDialog } from '#lib/components/confirm-dialog/index.js';
	import { Button } from '#lib/components/ui/button/index.js';
	import * as Sheet from '#lib/components/ui/sheet/index.js';
	import { Skeleton } from '#lib/components/ui/skeleton/index.js';
	import { Spinner } from '#lib/components/ui/spinner/index.js';
	import type { AppBackups } from '#lib/hooks/use-app-backups.svelte.js';
	import { BackupIcon, HistoryIcon } from '#lib/icons/index.js';
	import { m } from '#lib/paraglide/messages.js';
	import { projectBackupCopiesQuery } from '#lib/query/projects.js';
	import { LOCAL_DOCKER_ENVIRONMENT_ID } from '#lib/stores/environment.store.svelte.js';
	import userStore from '#lib/stores/user-store.svelte.js';
	import { extractApiErrorMessage } from '#lib/utils/api.js';
	import { isWorking } from '#lib/utils/app-backups.js';
	import { userHasPermission } from '#lib/utils/auth.js';
	import { formatDateTimeShort, formatRelativeTime } from '#lib/utils/formatting.js';
	import { groupMoments, type GroupMoment } from '#lib/utils/group-backups.js';

	import AppRow from './app-row.svelte';
	import GroupReturnDialog from './group-return-dialog.svelte';

	let {
		open = $bindable(false),
		name,
		members,
		backups,
		onOpenApp
	}: {
		open?: boolean;
		name: string;
		members: GroupMember[];
		backups: AppBackups;
		onOpenApp: (projectId: string) => void;
	} = $props();

	const FEW = 5;
	const may = (projectId: string, ...permissions: string[]) =>
		permissions.every((permission) =>
			userHasPermission(userStore.current, permission, LOCAL_DOCKER_ENVIRONMENT_ID, { type: 'project', id: projectId })
		);
	const copyable = $derived(
		members.filter(({ app }) => may(app.projectId, 'projects:backup', 'projects:down', 'projects:deploy'))
	);
	const returnable = $derived(
		members.filter(({ app }) => may(app.projectId, 'projects:restore', 'projects:update', 'projects:down', 'projects:deploy'))
	);
	const busy = $derived(backups.askingAll || members.some(({ app }) => isWorking(app)));

	const copies = createQueries(() => ({
		queries: returnable.map(({ app }) => ({
			...projectBackupCopiesQuery(LOCAL_DOCKER_ENVIRONMENT_ID, app),
			placeholderData: keepPreviousData
		})),
		combine: (results) => ({
			pending: results.some((result) => result.isPending),
			error: results.find((result) => result.isError && !result.data)?.error,
			found: results.flatMap((result) => result.data ?? [])
		})
	}));
	const moments = $derived(groupMoments(copies.found));
	let all = $state(false);
	const shown = $derived(all ? moments : moments.slice(0, FEW));

	let chosen = $state.raw<GroupMoment>();
	let choosing = $state(false);

	// Those that went back and can still be put as they were.
	const returned = $derived(
		returnable.filter(({ app }) => app.undo && app.lastRestore?.status === 'succeeded' && !app.lastRestore.undo)
	);
	const names = (some: GroupMember[]) => some.map(({ face }) => face.name).join(', ');

	function backUpAll() {
		openConfirmDialog({
			title: m.group_backups_all_now(),
			message: m.group_backups_all_now_text(),
			confirm: {
				label: m.group_backups_all_now(),
				action: () => backups.backUpAll(copyable.map(({ app, face }) => ({ projectId: app.projectId, name: face.name })))
			}
		});
	}

	function putBack() {
		openConfirmDialog({
			title: m.group_backups_undo_title(),
			message: m.group_backups_undo_text(),
			confirm: {
				label: m.app_backups_put_back(),
				action: () =>
					backups.goBackAll(
						returned.map(({ app, face }) => ({ projectId: app.projectId, name: face.name, backupId: app.undo!.id }))
					)
			}
		});
	}
</script>

<Sheet.Root bind:open>
	<Sheet.Content class="flex w-full flex-col overflow-y-auto sm:max-w-lg">
		<Sheet.Header>
			<div class="min-w-0 pr-6">
				<Sheet.Title><span class="block truncate">{name}</span></Sheet.Title>
				<Sheet.Description><span class="line-clamp-2">{names(members)}</span></Sheet.Description>
			</div>
		</Sheet.Header>

		<div class="flex flex-col gap-5 px-4 pb-6">
			{#if returned.length > 1 && !busy}
				<div class="grid gap-3 rounded-xl border border-primary/30 bg-primary/5 p-3 text-sm" role="status">
					<p class="wrap-anywhere">{m.group_backups_returned({ names: names(returned) })}</p>
					<Button size="sm" variant="outline" class="justify-self-start" onclick={putBack}>{m.app_backups_put_back()}</Button>
				</div>
			{/if}

			{#if copyable.length > 0}
				<Button class="mobile-layout:h-11" disabled={busy} onclick={backUpAll}>
					{#if busy}<Spinner />{:else}<BackupIcon class="size-4" />{/if}{busy
						? m.app_backups_one_moment()
						: m.group_backups_all_now()}
				</Button>
			{/if}

			<section class="grid gap-2" aria-labelledby="group-apps">
				<h3 id="group-apps" class="text-sm font-semibold">{m.group_backups_apps()}</h3>
				<ul class="divide-y overflow-hidden rounded-xl border">
					{#each members as { app, face } (app.projectId)}
						<li><AppRow {app} {face} onOpen={() => onOpenApp(app.projectId)} /></li>
					{/each}
				</ul>
			</section>

			{#if returnable.length > 1}
				<section class="grid gap-2" aria-labelledby="group-moments">
					<h3 id="group-moments" class="text-sm font-semibold">{m.group_backups_moments()}</h3>
					{#if copies.pending}
						<Skeleton class="h-14 w-full" />
					{:else if copies.error}
						<p class="text-sm text-destructive" role="alert">{extractApiErrorMessage(copies.error)}</p>
					{:else if moments.length === 0}
						<p class="text-sm text-muted-foreground">{m.group_backups_no_moment()}</p>
					{:else}
						<ul class="divide-y rounded-xl border">
							{#each shown as moment (moment.id)}
								<li class="flex flex-wrap items-center gap-x-3 gap-y-2 p-3">
									<div class="min-w-40 flex-1">
										<p class="text-sm font-medium">{formatDateTimeShort(moment.at)}</p>
										<p class="text-xs text-muted-foreground">
											{formatRelativeTime(moment.at)} · {m.group_backups_covered({
												count: moment.copies.size,
												total: members.length
											})}
										</p>
									</div>
									<Button
										size="sm"
										variant="outline"
										disabled={busy}
										onclick={() => {
											chosen = moment;
											choosing = true;
										}}
									>
										<HistoryIcon class="size-4" />{m.group_backups_go_back()}
									</Button>
								</li>
							{/each}
						</ul>
						{#if moments.length > FEW}
							<Button size="sm" variant="ghost" class="justify-self-start" onclick={() => (all = !all)}>
								{all ? m.show_less() : m.group_backups_all_moments({ count: moments.length })}
							</Button>
						{/if}
					{/if}
				</section>
			{/if}
		</div>
	</Sheet.Content>
</Sheet.Root>

{#if chosen}
	<GroupReturnDialog bind:open={choosing} moment={chosen} members={returnable} {backups} />
{/if}

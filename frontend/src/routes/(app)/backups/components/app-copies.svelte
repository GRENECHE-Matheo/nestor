<script lang="ts">
	import { createQuery, keepPreviousData } from '@tanstack/svelte-query';

	import { openConfirmDialog } from '#lib/components/confirm-dialog/index.js';
	import { Button } from '#lib/components/ui/button/index.js';
	import { Skeleton } from '#lib/components/ui/skeleton/index.js';
	import type { AppBackups } from '#lib/hooks/use-app-backups.svelte.js';
	import type { AppFace } from '#lib/hooks/use-app-faces.svelte.js';
	import { HistoryIcon, TrashIcon } from '#lib/icons/index.js';
	import { m } from '#lib/paraglide/messages.js';
	import { queryKeys } from '#lib/query/query-keys.js';
	import { projectService } from '#lib/services/project-service.js';
	import { LOCAL_DOCKER_ENVIRONMENT_ID } from '#lib/stores/environment.store.svelte.js';
	import type { ProjectBackup, ProjectBackupStatus } from '#lib/types/project.js';
	import { extractApiErrorMessage } from '#lib/utils/api.js';
	import { pathEnd } from '#lib/utils/app-backups.js';
	import { bytes, formatDateTimeShort, formatRelativeTime } from '#lib/utils/formatting.js';

	let {
		app,
		face,
		backups,
		canBackUp,
		canGoBack,
		busy
	}: {
		app: ProjectBackupStatus;
		face: AppFace;
		backups: AppBackups;
		canBackUp: boolean;
		canGoBack: boolean;
		busy: boolean;
	} = $props();

	const FEW = 5;
	// The list follows the overview, which knows first that a copy is done.
	const query = createQuery(() => ({
		queryKey: [
			...queryKeys.projects.backupListPrefix(LOCAL_DOCKER_ENVIRONMENT_ID, app.projectId),
			{ latest: app.lastGood?.id, undo: app.undo?.id, count: app.count }
		],
		queryFn: () =>
			projectService.listBackups(
				app.projectId,
				{ pagination: { page: 1, limit: 60 }, filters: { quick: true } },
				LOCAL_DOCKER_ENVIRONMENT_ID
			),
		placeholderData: keepPreviousData
	}));
	const copies = $derived((query.data?.data ?? []).filter((copy) => copy.status === 'succeeded'));
	let all = $state(false);
	const shown = $derived(all ? copies : copies.slice(0, FEW));

	const about = (copy: ProjectBackup) =>
		[
			formatRelativeTime(copy.createdAt),
			bytes.format(copy.size),
			copy.trigger === 'safety' ? m.app_backups_made_before() : undefined,
			copy.unread ? m.app_backups_copy_incomplete() : undefined
		]
			.filter(Boolean)
			.join(' · ');

	function goBack(copy: ProjectBackup) {
		const message = [
			m.app_backups_go_back_text({ name: face.name }),
			copy.unread ? m.app_backups_go_back_incomplete({ name: pathEnd(copy.unread, 2) }) : undefined,
			face.minecraft ? m.app_backups_players() : undefined
		];
		openConfirmDialog({
			title: m.app_backups_go_back_title({ date: formatDateTimeShort(copy.createdAt) }),
			message: message.filter(Boolean).join('\n\n'),
			confirm: { label: m.app_backups_go_back(), action: () => backups.goBack(app.projectId, copy) }
		});
	}

	function remove(copy: ProjectBackup) {
		openConfirmDialog({
			title: m.app_backups_delete_title({ date: formatDateTimeShort(copy.createdAt) }),
			message: m.app_backups_delete_text(),
			confirm: { label: m.common_delete(), destructive: true, action: () => backups.remove(app.projectId, copy) }
		});
	}
</script>

<section class="grid gap-2" aria-labelledby="app-copies">
	<h3 id="app-copies" class="text-sm font-semibold">{m.app_backups_copies()}</h3>
	{#if query.isPending}
		<Skeleton class="h-14 w-full" />
	{:else if query.isError && !query.data}
		<p class="text-sm text-destructive" role="alert">{extractApiErrorMessage(query.error)}</p>
	{:else if copies.length === 0}
		<p class="text-sm text-muted-foreground">{m.app_backups_no_copies()}</p>
	{:else}
		<ul class="divide-y rounded-xl border">
			{#each shown as copy (copy.id)}
				<li class="flex flex-wrap items-center gap-x-3 gap-y-2 p-3">
					<div class="min-w-40 flex-1">
						<p class="text-sm font-medium">{formatDateTimeShort(copy.createdAt)}</p>
						<p class="text-xs text-muted-foreground">{about(copy)}</p>
					</div>
					<div class="flex items-center gap-1">
						{#if canGoBack}
							<Button size="sm" variant="outline" disabled={busy} onclick={() => goBack(copy)}>
								<HistoryIcon class="size-4" />{m.app_backups_go_back()}
							</Button>
						{/if}
						{#if canBackUp}
							<Button
								size="icon"
								variant="ghost"
								disabled={busy}
								aria-label={m.app_backups_delete_title({ date: formatDateTimeShort(copy.createdAt) })}
								onclick={() => remove(copy)}
							>
								<TrashIcon class="size-4 text-muted-foreground" />
							</Button>
						{/if}
					</div>
				</li>
			{/each}
		</ul>
		{#if copies.length > FEW}
			<Button size="sm" variant="ghost" class="justify-self-start" onclick={() => (all = !all)}>
				{all ? m.show_less() : m.app_backups_all_copies({ count: copies.length })}
			</Button>
		{/if}
	{/if}
</section>

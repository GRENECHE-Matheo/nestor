<script lang="ts">
	import { createQuery, keepPreviousData } from '@tanstack/svelte-query';

	import { openConfirmDialog } from '#lib/components/confirm-dialog/index.js';
	import CopyDialog from '#lib/components/trial/copy-dialog.svelte';
	import { canCopyApps } from '#lib/components/trial/trial.js';
	import { Button } from '#lib/components/ui/button/index.js';
	import { Skeleton } from '#lib/components/ui/skeleton/index.js';
	import type { AppBackups } from '#lib/hooks/use-app-backups.svelte.js';
	import type { AppFace } from '#lib/hooks/use-app-faces.svelte.js';
	import { HistoryIcon, TrashIcon } from '#lib/icons/index.js';
	import { m } from '#lib/paraglide/messages.js';
	import { projectBackupCopiesQuery } from '#lib/query/projects.js';
	import { LOCAL_DOCKER_ENVIRONMENT_ID } from '#lib/stores/environment.store.svelte.js';
	import type { BackupTrigger } from '#lib/types/backup.js';
	import type { ProjectBackup, ProjectBackupStatus } from '#lib/types/project.js';
	import { extractApiErrorMessage } from '#lib/utils/api.js';
	import { appVersion, pathEnd } from '#lib/utils/app-backups.js';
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
	const query = createQuery(() => ({
		...projectBackupCopiesQuery(LOCAL_DOCKER_ENVIRONMENT_ID, app),
		placeholderData: keepPreviousData
	}));
	const copies = $derived(query.data ?? []);
	let all = $state(false);
	const shown = $derived(all ? copies : copies.slice(0, FEW));

	let tried = $state.raw<ProjectBackup>();
	let trying = $state(false);

	const REASONS: Partial<Record<BackupTrigger, () => string>> = {
		safety: m.app_backups_made_before,
		update: m.app_backups_made_update
	};

	function about(copy: ProjectBackup): string {
		const version = appVersion(copy.images, face.service);
		return [
			formatRelativeTime(copy.createdAt),
			version ? m.app_backups_version({ version }) : undefined,
			bytes.format(copy.size),
			REASONS[copy.trigger]?.(),
			copy.unread ? m.app_backups_copy_incomplete() : undefined
		]
			.filter(Boolean)
			.join(' · ');
	}

	/** What going back does of the version of the app. */
	function versionText(copy: ProjectBackup): string {
		if (!copy.images) return m.app_backups_go_back_unknown();
		const version = appVersion(copy.images, face.service);
		return version ? m.app_backups_go_back_version({ version }) : m.app_backups_go_back_former();
	}

	function goBack(copy: ProjectBackup) {
		const message = [
			app.lost ? m.app_backups_bring_back_text({ name: face.name }) : m.app_backups_go_back_text({ name: face.name }),
			copy.images || !app.lost ? versionText(copy) : undefined,
			copy.unread ? m.app_backups_go_back_incomplete({ name: pathEnd(copy.unread, 2) }) : undefined,
			face.minecraft && !app.lost ? m.app_backups_players() : undefined
		];
		openConfirmDialog({
			title: m.app_backups_go_back_title({ date: formatDateTimeShort(copy.createdAt) }),
			message: message.filter(Boolean).join('\n\n'),
			confirm: { label: m.app_backups_go_back(), action: () => backups.goBack(app.projectId, copy.id) }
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
						{#if canCopyApps()}
							<Button
								size="sm"
								variant="ghost"
								disabled={busy}
								aria-label={m.copy_try_moment_label({ date: formatDateTimeShort(copy.createdAt) })}
								onclick={() => {
									tried = { ...copy };
									trying = true;
								}}
							>
								{m.copy_try_moment()}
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

{#if tried}
	{#key tried}
		<CopyDialog
			bind:open={trying}
			app={{ projectId: app.projectId, projectName: app.projectName, name: face.name }}
			backup={tried}
		/>
	{/key}
{/if}

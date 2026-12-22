<script lang="ts">
	import type { Snippet } from 'svelte';

	import { openConfirmDialog } from '#lib/components/confirm-dialog/index.js';
	import { Button } from '#lib/components/ui/button/index.js';
	import type { AppBackups } from '#lib/hooks/use-app-backups.svelte.js';
	import { m } from '#lib/paraglide/messages.js';
	import type { ProjectBackup, ProjectBackupStatus } from '#lib/types/project.js';
	import { appBackupState, backupErrorText, restoreErrorText } from '#lib/utils/app-backups.js';
	import { formatDateTimeShort, instantEpochMilliseconds } from '#lib/utils/formatting.js';

	// What happened to the app's backups that someone should know, each with the way out.
	let {
		app,
		name,
		backups,
		canBackUp,
		canGoBack,
		canRestart,
		busy
	}: {
		app: ProjectBackupStatus;
		name: string;
		backups: AppBackups;
		canBackUp: boolean;
		canGoBack: boolean;
		canRestart: boolean;
		busy: boolean;
	} = $props();

	const state = $derived(appBackupState(app));
	const restore = $derived(app.lastRestore);
	// A copy made since the return closes the matter.
	const recent = $derived(
		!!restore?.endedAt &&
			(instantEpochMilliseconds(restore.endedAt) ?? 0) > (instantEpochMilliseconds(app.lastGood?.createdAt) ?? 0)
	);

	// Trying again is the button below; these two need an answer.
	const choosable = $derived(['tooBig', 'missing'].includes(app.lastRun?.errorCode ?? ''));
	const missingPath = $derived(/[\\/]/.test(app.lastRun?.errorAbout ?? '') ? app.lastRun?.errorAbout : undefined);

	function putBack(undo: ProjectBackup) {
		openConfirmDialog({
			title: m.app_backups_undo_title({ name }),
			message: m.app_backups_undo_text({ date: formatDateTimeShort(undo.createdAt) }),
			confirm: { label: m.app_backups_put_back(), action: () => backups.goBack(app.projectId, undo) }
		});
	}
</script>

{#snippet notice(look: string, text: string, detail?: string, actions?: Snippet)}
	<div class="grid gap-3 rounded-xl border p-3 text-sm {look}" role="status">
		<div class="grid gap-1">
			<p class="wrap-anywhere">{text}</p>
			{#if detail}<p class="text-xs wrap-anywhere text-muted-foreground">{detail}</p>{/if}
		</div>
		{#if actions}<div class="flex flex-wrap gap-2">{@render actions()}</div>{/if}
	</div>
{/snippet}

{#snippet putBackAction()}
	{#if app.undo && canGoBack}
		{@const undo = app.undo}
		<Button size="sm" variant={state === 'stuck' ? 'default' : 'outline'} disabled={busy} onclick={() => putBack(undo)}>
			{m.app_backups_put_back()}
		</Button>
	{/if}
{/snippet}

{#snippet restartAction()}
	{#if canRestart}
		<Button size="sm" disabled={busy} onclick={() => backups.restart(app.projectId)}>{m.app_backups_restart_app()}</Button>
	{/if}
{/snippet}

{#snippet copyActions()}
	{#if canBackUp && app.lastRun?.errorCode === 'tooBig'}
		<Button
			size="sm"
			variant="outline"
			disabled={busy}
			onclick={() => backups.backUp(app.projectId, { choices: { ...app.choices, files: true } })}
		>
			{m.app_backups_copy_anyway()}
		</Button>
	{:else if canBackUp && app.lastRun?.errorCode === 'missing'}
		<Button size="sm" variant="outline" disabled={busy} onclick={() => backups.backUp(app.projectId, { allowMissing: true })}>
			{m.app_backups_without_it()}
		</Button>
	{/if}
{/snippet}

{#if state === 'stuck' && restore}
	{@render notice('border-destructive/40 bg-destructive/5', m.app_backups_unsettled(), restoreErrorText(restore), putBackAction)}
{:else if state === 'asleep'}
	{@render notice(
		'border-destructive/40 bg-destructive/5',
		app.asleep === 'saving' ? m.app_backups_error_saving() : m.app_backups_error_restart(),
		undefined,
		restartAction
	)}
{:else if state === 'failed' && app.lastRun}
	{@render notice(
		'border-warning/40 bg-warning/5',
		backupErrorText(app.lastRun),
		missingPath,
		choosable ? copyActions : undefined
	)}
{/if}

{#if restore?.status === 'failed' && !restore.unsettled && recent}
	{@render notice('border-warning/40 bg-warning/5', m.app_backups_unchanged(), restoreErrorText(restore))}
{:else if restore?.status === 'succeeded' && restore.undo && recent}
	{@render notice('border-primary/30 bg-primary/5', m.app_backups_undone())}
{:else if restore?.status === 'succeeded' && !restore.undo && app.undo}
	{@render notice(
		'border-primary/30 bg-primary/5',
		m.app_backups_back_at({ date: formatDateTimeShort(restore.backedUpAt) }),
		m.app_backups_back_at_text(),
		putBackAction
	)}
{/if}

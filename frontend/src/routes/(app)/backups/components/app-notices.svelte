<script lang="ts">
	import type { Snippet } from 'svelte';

	import { openConfirmDialog } from '#lib/components/confirm-dialog/index.js';
	import { Button } from '#lib/components/ui/button/index.js';
	import type { AppBackups } from '#lib/hooks/use-app-backups.svelte.js';
	import { m } from '#lib/paraglide/messages.js';
	import type { ProjectBackup, ProjectBackupStatus } from '#lib/types/project.js';
	import {
		appBackupState,
		appVersion,
		backupErrorText,
		copyGapText,
		restoreErrorText,
		startErrorText
	} from '#lib/utils/app-backups.js';
	import { bytes, formatDateTimeShort, instantEpochMilliseconds } from '#lib/utils/formatting.js';

	// What happened to the app's backups that someone should know, each with the way out.
	let {
		app,
		name,
		service,
		backups,
		canBackUp,
		canGoBack,
		canRestart,
		busy
	}: {
		app: ProjectBackupStatus;
		name: string;
		/** The one of its services that people know the app by. */
		service?: string;
		backups: AppBackups;
		canBackUp: boolean;
		canGoBack: boolean;
		canRestart: boolean;
		busy: boolean;
	} = $props();

	const state = $derived(appBackupState(app));
	const restore = $derived(app.lastRestore);
	// A copy made since the return closes the matter, unless the app still bears the marks of it.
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
			confirm: { label: m.app_backups_put_back(), action: () => backups.goBack(app.projectId, undo.id) }
		});
	}

	function goBackWithout(backupId: string) {
		openConfirmDialog({
			title: m.app_backups_without_version_title(),
			message: m.app_backups_without_version_text({ name }),
			confirm: { label: m.app_backups_go_back(), action: () => backups.goBack(app.projectId, backupId, { versions: false }) }
		});
	}

	// Its data is there, and only the start did not work.
	const cameBack = $derived(restore?.obstacle === 'start');

	// The app can still go back to its data alone.
	const versionStuck = $derived(['version', 'named'].includes(restore?.obstacle ?? ''));

	// An update since the return leaves nothing to say about the version that came back.
	const updatedSince = $derived(
		!!app.lastGood &&
			!recent &&
			(app.lastGood.trigger === 'update' || appVersion(app.lastGood.images, service) !== appVersion(restore?.images, service))
	);

	/** What became of the versions of the app when it went back. */
	const versionNotes = $derived.by(() => {
		const notes: string[] = [];
		if (updatedSince) return notes;
		if (restore?.images?.length) {
			const version = appVersion(restore.images, service);
			notes.push(version ? m.app_backups_back_version({ version }) : m.app_backups_back_former());
		}
		if (restore?.shared?.length) notes.push(m.app_backups_version_shared({ names: restore.shared.join(', ') }));
		return notes;
	});
</script>

{#snippet notice(look: string, text: string, detail?: string, actions?: Snippet, technical?: string)}
	<div class="grid gap-3 rounded-xl border p-3 text-sm {look}" role="status">
		<div class="grid gap-1">
			<p class="wrap-anywhere">{text}</p>
			{#if detail}
				<p class="text-xs wrap-anywhere whitespace-pre-line text-muted-foreground">{detail}</p>
			{:else if technical}
				<details class="text-xs text-muted-foreground">
					<summary class="cursor-pointer select-none">{m.common_error_details()}</summary>
					<p class="mt-1 font-mono wrap-anywhere">{technical}</p>
				</details>
			{/if}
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

{#snippet failedAction()}
	{#if restore && versionStuck && canGoBack}
		<Button size="sm" variant="outline" disabled={busy} onclick={() => goBackWithout(restore.backupId)}>
			{m.app_backups_without_version()}
		</Button>
	{:else if restore?.undo}
		{@render putBackAction()}
	{/if}
{/snippet}

{#snippet restartAction()}
	{#if restore?.downSince && cameBack}
		{#if canGoBack}
			<Button size="sm" disabled={busy} onclick={() => backups.start(app.projectId)}>{m.app_backups_start_app()}</Button>
		{/if}
	{:else if canRestart}
		<Button size="sm" disabled={busy} onclick={() => backups.restart(app.projectId)}>{m.app_backups_restart_app()}</Button>
	{/if}
{/snippet}

{#snippet unsettledAction()}
	{#if app.undo}{@render putBackAction()}{:else}{@render restartAction()}{/if}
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
	{@render notice(
		'border-destructive/40 bg-destructive/5',
		m.app_backups_unsettled(),
		restoreErrorText(restore),
		unsettledAction,
		restore.error
	)}
{:else if state === 'asleep' && restore?.downSince}
	{@render notice(
		'border-destructive/40 bg-destructive/5',
		cameBack ? m.app_backups_came_back_off() : m.app_backups_left_off(),
		restoreErrorText(restore),
		restartAction,
		restore.error
	)}
{:else if state === 'asleep'}
	{@render notice(
		'border-destructive/40 bg-destructive/5',
		app.asleep === 'saving' ? m.app_backups_error_saving() : m.app_backups_error_restart(),
		startErrorText(app.lastGood?.error),
		restartAction,
		app.lastGood?.error
	)}
{:else if state === 'failed' && app.lastRun}
	{@render notice(
		'border-warning/40 bg-warning/5',
		backupErrorText(app.lastRun),
		missingPath,
		choosable ? copyActions : undefined
	)}
{:else if state === 'partial' && app.lastGood}
	{@render notice(
		'border-warning/40 bg-warning/5',
		copyGapText(app.lastGood),
		app.lastGood.unread,
		undefined,
		app.lastGood.error
	)}
{/if}

{#if restore?.status === 'failed' && !cameBack && !restore.unsettled && !restore.downSince && recent}
	{@render notice(
		'border-warning/40 bg-warning/5',
		app.lost ? m.app_backups_not_back() : m.app_backups_unchanged(),
		restoreErrorText(restore),
		restore.undo || versionStuck ? failedAction : undefined,
		restore.error
	)}
{:else if restore?.status === 'succeeded' && restore.undo && !restore.unsettled && recent}
	{@render notice('border-primary/30 bg-primary/5', m.app_backups_undone())}
{:else if restore?.status === 'succeeded' && !restore.undo && !restore.unsettled && app.undo}
	{@render notice(
		'border-primary/30 bg-primary/5',
		m.app_backups_back_at({ date: formatDateTimeShort(restore.backedUpAt) }),
		[...versionNotes, m.app_backups_back_at_text()].join('\n\n'),
		putBackAction
	)}
{/if}

{#if app.fuller && app.lastGood}
	{@render notice(
		'border-warning/40 bg-warning/5',
		m.app_backups_fuller({
			date: formatDateTimeShort(app.fuller.createdAt),
			before: bytes.format(app.fuller.size) ?? '',
			now: bytes.format(app.lastGood.size) ?? ''
		}),
		m.app_backups_fuller_kept()
	)}
{/if}

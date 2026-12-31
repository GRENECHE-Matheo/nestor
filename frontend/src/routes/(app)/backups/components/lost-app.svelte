<script lang="ts">
	import { openConfirmDialog } from '#lib/components/confirm-dialog/index.js';
	import { Button } from '#lib/components/ui/button/index.js';
	import type { AppBackups } from '#lib/hooks/use-app-backups.svelte.js';
	import { HistoryIcon } from '#lib/icons/index.js';
	import { m } from '#lib/paraglide/messages.js';
	import type { ProjectBackupStatus } from '#lib/types/project.js';

	// An app that the server lost with its disk.
	let {
		app,
		name,
		backups,
		canGoBack,
		canForget,
		busy
	}: {
		app: ProjectBackupStatus;
		name: string;
		backups: AppBackups;
		canGoBack: boolean;
		canForget: boolean;
		busy: boolean;
	} = $props();

	function forget() {
		openConfirmDialog({
			title: m.app_backups_forget_title({ name }),
			message: app.lastGood ? m.app_backups_forget_text() : m.app_backups_forget_lost(),
			confirm: { label: m.app_backups_forget(), destructive: true, action: () => backups.forget(app.projectId) }
		});
	}
</script>

<div class="grid gap-3">
	<p class="text-sm">{app.lastGood ? m.app_backups_bring_back_text({ name }) : m.app_backups_nothing_left()}</p>
	{#if app.lastGood && canGoBack}
		{@const latest = app.lastGood}
		<Button class="mobile-layout:h-11" disabled={busy} onclick={() => backups.goBack(app.projectId, latest.id)}>
			<HistoryIcon class="size-4" />{m.app_backups_bring_back()}
		</Button>
	{/if}
	{#if canForget}
		<Button variant="outline" class="mobile-layout:h-11" disabled={busy} onclick={forget}>{m.app_backups_forget()}</Button>
	{/if}
</div>

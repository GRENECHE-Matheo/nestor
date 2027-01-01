<script lang="ts">
	import { openConfirmDialog } from '#lib/components/confirm-dialog/index.js';
	import { Button } from '#lib/components/ui/button/index.js';
	import * as ResponsiveDialog from '#lib/components/ui/responsive-dialog/index.js';
	import { Spinner } from '#lib/components/ui/spinner/index.js';
	import type { AppFace } from '#lib/hooks/use-app-faces.svelte.js';
	import type { AwayCopies } from '#lib/hooks/use-away-copies.svelte.js';
	import { AlertIcon, CloudStorageIcon, SettingsIcon } from '#lib/icons/index.js';
	import { m } from '#lib/paraglide/messages.js';
	import type { ProjectBackupStatus } from '#lib/types/project.js';
	import { cn } from '#lib/utils.js';
	import { knownStorageError, placeOf } from '#lib/utils/away-copies.js';
	import { formatRelativeTime } from '#lib/utils/formatting.js';

	import AwayDialog from './away-dialog.svelte';

	// The copies on this server die with its disk: here they also leave for another place, and one learns how old they are.
	let { away, apps }: { away: AwayCopies; apps: { app: ProjectBackupStatus; face: AppFace }[] } = $props();

	let guiding = $state(false);
	let guides = $state(0);
	let keyOnly = $state(false);
	let adjusting = $state(false);

	const missing = $derived([
		...(away.withoutNestor ? [m.away_nestor()] : []),
		...apps.filter(({ app }) => away.without.includes(app.projectId)).map(({ face }) => face.name)
	]);
	const late = $derived(away.state === 'on' && !away.sending && (away.late || !!away.problem));
	const worrying = $derived(late || away.state === 'unfinished');
	const title = $derived.by(() => {
		if (away.state === 'off') return m.away_title_off();
		if (away.state === 'unfinished') return m.away_title_unfinished();
		return late ? m.away_title_late() : m.away_title_on();
	});
	const text = $derived.by(() => {
		if (away.state === 'off') return m.away_text_off();
		if (away.state === 'unfinished') return m.away_text_unfinished();
		if (away.sending) return m.away_sending();
		return away.oldest
			? m.away_last({ when: formatRelativeTime(away.oldest), name: away.destination?.name ?? '' })
			: m.away_none_yet();
	});

	function guide(onlyTheKey = false) {
		adjusting = false;
		keyOnly = onlyTheKey;
		guides += 1;
		guiding = true;
	}

	function stop() {
		adjusting = false;
		openConfirmDialog({
			title: m.away_stop(),
			message: m.away_stop_text(),
			confirm: { label: m.away_stop(), destructive: true, action: () => away.stop() }
		});
	}
</script>

<section
	class={cn(
		'flex flex-col gap-4 rounded-2xl border bg-card p-4 sm:flex-row sm:items-center mobile-layout:rounded-3xl mobile-layout:border-0 mobile-layout:bg-(--m3-surface-container)',
		worrying && 'border-warning/40 bg-warning/5 mobile-layout:border mobile-layout:bg-warning/10'
	)}
	aria-labelledby="away-copies"
>
	<div class="flex min-w-0 flex-1 items-start gap-4">
		<span class="grid size-10 shrink-0 place-items-center rounded-xl bg-primary/10 text-primary-text">
			{#if worrying}<AlertIcon class="size-5 text-warning" />{:else}<CloudStorageIcon class="size-5" />{/if}
		</span>
		<div class="grid min-w-0 gap-1">
			<h2 id="away-copies" class="font-semibold">{title}</h2>
			<p class="text-sm text-muted-foreground">{text}</p>
			{#if away.state === 'on' && !away.sending}
				{#if away.problem}<p class="text-sm">{knownStorageError(away.problem) ?? m.away_problem()}</p>{/if}
				{#if away.oldest && missing.length > 0}
					<p class="text-sm">{m.away_without({ names: missing.join(', ') })}</p>
				{/if}
			{/if}
		</div>
	</div>
	<div class="flex shrink-0 flex-wrap gap-2 sm:max-w-1/2 sm:justify-end">
		{#if away.state === 'on'}
			<Button
				variant="outline"
				class="mobile-layout:h-11 mobile-layout:flex-1"
				disabled={away.sending}
				onclick={() => away.now()}
			>
				{#if away.sending}<Spinner />{:else}<CloudStorageIcon class="size-4" />{/if}{m.away_now()}
			</Button>
			<Button variant="outline" class="mobile-layout:h-11" onclick={() => (adjusting = true)}>
				<SettingsIcon class="size-4" />{m.app_backups_adjust()}
			</Button>
		{:else}
			<Button class="mobile-layout:h-11 mobile-layout:w-full" onclick={() => guide()}>
				{away.state === 'off' ? m.away_begin() : m.away_finish()}
			</Button>
		{/if}
	</div>
</section>

<!-- Each opening starts over. -->
{#key guides}
	<AwayDialog bind:open={guiding} {away} {keyOnly} />
{/key}

<ResponsiveDialog.Root bind:open={adjusting} title={m.away_title_off()} contentClass="sm:max-w-md">
	<div class="grid gap-4 py-4 text-sm">
		<div class="flex items-center gap-3">
			<div class="min-w-0 flex-1">
				<p class="font-medium">{m.away_place()}</p>
				<p class="truncate text-muted-foreground">{away.destination ? placeOf(away.destination) : ''}</p>
			</div>
			<Button variant="outline" size="sm" onclick={() => guide()}>{m.away_change()}</Button>
		</div>
		<div class="flex items-center gap-3">
			<div class="min-w-0 flex-1">
				<p class="font-medium">{m.system_backups_recovery_key()}</p>
				<p class="text-muted-foreground">{m.away_key_reminder()}</p>
			</div>
			<Button variant="outline" size="sm" onclick={() => guide(true)}>{m.away_key_check()}</Button>
		</div>
	</div>
	{#snippet footer()}
		<Button variant="ghost" class="sm:mr-auto" disabled={away.saving} onclick={stop}>{m.away_stop()}</Button>
		<Button variant="outline" onclick={() => (adjusting = false)}>{m.common_close()}</Button>
	{/snippet}
</ResponsiveDialog.Root>

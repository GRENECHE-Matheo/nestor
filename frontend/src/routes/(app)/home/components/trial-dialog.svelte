<script lang="ts">
	import { openConfirmDialog } from '#lib/components/confirm-dialog/index.js';
	import { refusalText } from '#lib/components/hosting/reasons.js';
	import TrialDaysSelect from '#lib/components/trial/trial-days-select.svelte';
	import { trialCopies } from '#lib/components/trial/trial.js';
	import { Button } from '#lib/components/ui/button/index.js';
	import * as ResponsiveDialog from '#lib/components/ui/responsive-dialog/index.js';
	import { Spinner } from '#lib/components/ui/spinner/index.js';
	import { TrashIcon } from '#lib/icons/index.js';
	import { m } from '#lib/paraglide/messages.js';
	import { formatDateTimeShort } from '#lib/utils/formatting.js';
	import type { HomeGroup } from '#lib/utils/home-board.svelte.js';

	let {
		open = $bindable(false),
		group,
		original,
		onSetDays,
		onDelete
	}: {
		open?: boolean;
		group: HomeGroup;
		/** What the user calls the app that a copy was made of; nothing when it is gone. */
		original: (projectId: string) => string | undefined;
		/** Stops in some days from now, or never with none. */
		onSetDays: (days: number) => Promise<void>;
		/** Erases the copies, then the group. */
		onDelete: () => Promise<void>;
	} = $props();

	let days = $state(3);
	let working = $state<'extend' | 'keep' | 'delete'>();
	let problem = $state('');

	const space = $derived(group.space);
	const ended = $derived(!!space?.trialEndedAt);
	const copies = $derived(trialCopies(space));
	const originals = $derived([...new Set(copies.flatMap((app) => original(app.copyOf ?? '') ?? []))]);

	async function run(action: 'extend' | 'keep' | 'delete', change: () => Promise<void>) {
		working = action;
		problem = '';
		try {
			await change();
			open = false;
		} catch (error) {
			problem = refusalText(error);
		} finally {
			working = undefined;
		}
	}

	function remove() {
		openConfirmDialog({
			title: m.trial_delete_title({ name: group.name }),
			message: m.trial_delete_text(),
			confirm: { label: m.trial_delete(), destructive: true, action: () => run('delete', onDelete) }
		});
	}
</script>

<ResponsiveDialog.Root bind:open title={group.name} contentClass="sm:max-w-md" dismissible={!working}>
	<div class="flex flex-col gap-4 py-4 text-sm">
		<div class="flex flex-col gap-1.5">
			<p>
				{ended
					? m.trial_ended_on({ date: formatDateTimeShort(space?.trialEndedAt) })
					: m.trial_ends_on({ date: formatDateTimeShort(space?.trialEndsAt) })}
			</p>
			{#if originals.length > 0}
				<p class="text-muted-foreground">{m.trial_copy_of({ names: originals.join(', ') })}</p>
			{/if}
		</div>

		<section class="flex flex-col gap-3 rounded-2xl border p-4">
			<TrialDaysSelect id="trial-days" bind:value={days} disabled={!!working} />
			<Button disabled={!!working} onclick={() => run('extend', () => onSetDays(days))}>
				{#if working === 'extend'}<Spinner />{/if}
				{ended ? m.trial_resume() : m.trial_extend()}
			</Button>
		</section>

		<section class="flex flex-col gap-3 rounded-2xl border p-4">
			<p>{copies.length > 0 ? m.trial_keep_copy_text() : m.trial_keep_text()}</p>
			<Button variant="outline" disabled={!!working} onclick={() => run('keep', () => onSetDays(0))}>
				{#if working === 'keep'}<Spinner />{/if}{m.trial_keep()}
			</Button>
		</section>

		{#if copies.length > 0}
			<Button variant="outline" class="self-start" disabled={!!working} onclick={remove}>
				{#if working === 'delete'}<Spinner />{:else}<TrashIcon class="size-4 text-destructive" />{/if}{m.trial_delete()}
			</Button>
		{/if}
		{#if problem}
			<p class="wrap-anywhere text-destructive" role="alert">{problem}</p>
		{/if}
	</div>
</ResponsiveDialog.Root>

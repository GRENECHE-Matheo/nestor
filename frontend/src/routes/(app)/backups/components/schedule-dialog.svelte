<script lang="ts">
	import { toast } from 'svelte-sonner';

	import { Button } from '#lib/components/ui/button/index.js';
	import { Label } from '#lib/components/ui/label/index.js';
	import * as ResponsiveDialog from '#lib/components/ui/responsive-dialog/index.js';
	import { Spinner } from '#lib/components/ui/spinner/index.js';
	import type { BackupPlanControl } from '#lib/hooks/use-backup-plan.svelte.js';
	import { m } from '#lib/paraglide/messages.js';
	import { timeOfDay, type BackupPlan } from '#lib/utils/backup-plan.js';
	import { tryCatch } from '#lib/utils/try-catch.js';

	let { open = $bindable(false), control, plan }: { open?: boolean; control: BackupPlanControl; plan: BackupPlan } = $props();

	const HOURS = Array.from({ length: 24 }, (_, hour) => hour * 60);
	const COPIES = [3, 7, 14, 30];
	// What was set elsewhere stays in the lists, so saving never changes it unasked.
	const times = $derived([...new Set([...HOURS, plan.time])].toSorted((a, b) => a - b));
	const amounts = $derived([...new Set([...COPIES, plan.copies])].toSorted((a, b) => a - b));

	// Each opening starts again from what is saved.
	let time = $derived(open ? plan.time : 0);
	let copies = $derived(open ? plan.copies : 0);

	const field =
		'h-11 w-full rounded-md border border-input bg-background/60 px-3 text-sm shadow-xs outline-none focus-visible:ring-2 focus-visible:ring-ring';

	async function save(event: SubmitEvent) {
		event.preventDefault();
		const { error } = await tryCatch(control.change({ time, copies }));
		if (!error) open = false;
	}

	async function turnOff() {
		const { error } = await tryCatch(control.change({ on: false }));
		if (error) return;
		open = false;
		toast.success(m.app_backups_turned_off(), { description: m.app_backups_turned_off_text() });
	}
</script>

<ResponsiveDialog.Root bind:open title={m.app_backups_automatic()} contentClass="sm:max-w-md">
	<form id="backup-plan" class="grid gap-4 py-4" onsubmit={save}>
		<div class="grid gap-2">
			<Label for="backup-time">{m.app_backups_time()}</Label>
			<select id="backup-time" bind:value={time} disabled={control.saving} class={field}>
				{#each times as minutes (minutes)}
					<option value={minutes}>{timeOfDay(minutes)}</option>
				{/each}
			</select>
		</div>
		<div class="grid gap-2">
			<Label for="backup-copies">{m.app_backups_keep()}</Label>
			<select id="backup-copies" bind:value={copies} disabled={control.saving} class={field}>
				{#each amounts as amount (amount)}
					<option value={amount}>{amount || m.volume_backup_retention_all()}</option>
				{/each}
			</select>
		</div>
	</form>
	{#snippet footer()}
		<Button variant="ghost" class="sm:mr-auto" disabled={control.saving} onclick={turnOff}>{m.app_backups_turn_off()}</Button>
		<Button variant="outline" disabled={control.saving} onclick={() => (open = false)}>{m.common_cancel()}</Button>
		<Button type="submit" form="backup-plan" disabled={control.saving}>
			{#if control.saving}<Spinner />{/if}{m.common_save()}
		</Button>
	{/snippet}
</ResponsiveDialog.Root>

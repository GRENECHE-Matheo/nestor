<script lang="ts">
	import { resolve } from '$app/paths';
	import { page } from '$app/state';
	import { toast } from 'svelte-sonner';

	import { openConfirmDialog } from '#lib/components/confirm-dialog/index.js';
	import Nestor from '#lib/components/nestor/nestor.svelte';
	import { Button } from '#lib/components/ui/button/index.js';
	import { Skeleton } from '#lib/components/ui/skeleton/index.js';
	import { Spinner } from '#lib/components/ui/spinner/index.js';
	import type { BackupPlanControl } from '#lib/hooks/use-backup-plan.svelte.js';
	import { BackupIcon, SettingsIcon } from '#lib/icons/index.js';
	import { m } from '#lib/paraglide/messages.js';
	import userStore from '#lib/stores/user-store.svelte.js';
	import type { ProjectBackupStatus } from '#lib/types/project.js';
	import { appBackupState, isWorking, urgency } from '#lib/utils/app-backups.js';
	import { canReachAccessSurfaceUrl } from '#lib/utils/auth.js';
	import { timeOfDay, USUAL_COPIES } from '#lib/utils/backup-plan.js';
	import { formatRelativeTime } from '#lib/utils/formatting.js';
	import { interfaceMode } from '#lib/utils/interface-mode.svelte.js';
	import { tryCatch } from '#lib/utils/try-catch.js';

	import ScheduleDialog from './schedule-dialog.svelte';

	let { control, apps }: { control: BackupPlanControl; apps: ProjectBackupStatus[] } = $props();

	const plan = $derived(control.plan);
	const nextRun = $derived(
		apps
			.flatMap((app) => app.nextRun ?? [])
			.toSorted()
			.at(0)
	);
	const on = $derived(plan ? plan.on : !!nextRun);
	const working = $derived(control.running || apps.some(isWorking));
	const runLabel = $derived.by(() => {
		if (control.running || apps.some((app) => appBackupState(app) === 'copying')) return m.app_backups_copying();
		return working ? m.app_backups_going_back() : m.app_backups_all_now();
	});
	const pose = $derived.by(() => {
		if (working) return 'work';
		if (apps.some((app) => urgency(app) > 0)) return 'oops';
		return on ? 'happy' : 'wave';
	});
	const text = $derived.by(() => {
		if (plan?.custom) return m.app_backups_custom();
		if (plan?.on) {
			const kept = plan.copies ? m.app_backups_kept({ count: plan.copies }) : m.app_backups_kept_all();
			return `${m.app_backups_daily({ time: timeOfDay(plan.time) })} · ${kept}`;
		}
		if (plan) return m.app_backups_offer_text({ count: plan.copies || USUAL_COPIES });
		return on ? '' : m.app_backups_off_for_you();
	});

	const advanced = resolve('/(app)/system/backups');
	const showAdvanced = $derived(
		(!interfaceMode.simple || !!plan?.custom) &&
			canReachAccessSurfaceUrl(page.data['permissionsManifest'], advanced, userStore.current)
	);
	let adjusting = $state(false);

	async function turnOn() {
		const { error } = await tryCatch(control.change({ on: true }));
		if (!error) toast.success(m.app_backups_turned_on());
	}

	function backUpEverything(policyId: string) {
		openConfirmDialog({
			title: m.app_backups_all_now(),
			message: m.app_backups_all_now_text(),
			confirm: { label: m.app_backups_all_now(), action: () => control.run(policyId) }
		});
	}
</script>

<section
	class="flex flex-col gap-4 rounded-2xl border border-primary/20 bg-linear-to-r from-primary/10 to-card/60 p-4 sm:flex-row sm:items-center mobile-layout:rounded-3xl mobile-layout:border-0"
	aria-labelledby="automatic-backups"
>
	{#if control.allowed && !plan}
		<Skeleton class="h-20 w-full" />
	{:else}
		<div class="flex min-w-0 flex-1 items-center gap-4">
			<Nestor {pose} size={76} animate={working ? true : 'hover'} class="shrink-0" />
			<div class="grid min-w-0 gap-1">
				<h2 id="automatic-backups" class="font-semibold">
					{on || !plan ? m.app_backups_on_title() : m.app_backups_offer_title()}
				</h2>
				{#if text}<p class="text-sm text-muted-foreground">{text}</p>{/if}
				{#if on && nextRun && !working}
					<p class="text-sm text-muted-foreground">{m.app_backups_next_copy({ when: formatRelativeTime(nextRun) })}</p>
				{/if}
			</div>
		</div>
		<div class="flex shrink-0 flex-wrap gap-2 sm:max-w-1/2 sm:justify-end">
			{#if plan && !plan.on}
				<Button class="mobile-layout:h-11 mobile-layout:w-full" disabled={control.saving} onclick={turnOn}>
					{#if control.saving}<Spinner />{:else}<BackupIcon class="size-4" />{/if}{m.app_backups_turn_on()}
				</Button>
			{:else if plan && !plan.custom}
				{#if control.canRun && plan.policy}
					{@const policyId = plan.policy.id}
					<Button
						variant="outline"
						class="mobile-layout:h-11 mobile-layout:flex-1"
						disabled={working}
						onclick={() => backUpEverything(policyId)}
					>
						{#if working}<Spinner />{:else}<BackupIcon class="size-4" />{/if}{runLabel}
					</Button>
				{/if}
				<Button variant="outline" class="mobile-layout:h-11" onclick={() => (adjusting = true)}>
					<SettingsIcon class="size-4" />{m.app_backups_adjust()}
				</Button>
			{/if}
			{#if showAdvanced}
				<Button variant="ghost" class="mobile-layout:h-11" href={advanced}>{m.app_backups_advanced()}</Button>
			{/if}
		</div>
	{/if}
</section>

{#if plan}
	<ScheduleDialog bind:open={adjusting} {control} {plan} />
{/if}

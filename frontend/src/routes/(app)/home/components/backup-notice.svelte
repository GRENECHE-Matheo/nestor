<script lang="ts">
	import { resolve } from '$app/paths';
	import { page } from '$app/state';
	import { createQuery } from '@tanstack/svelte-query';
	import { PersistedState } from 'runed';
	import { toast } from 'svelte-sonner';

	import { Button } from '#lib/components/ui/button/index.js';
	import { Spinner } from '#lib/components/ui/spinner/index.js';
	import { useBackupPlan } from '#lib/hooks/use-backup-plan.svelte.js';
	import { AlertIcon, BackupIcon } from '#lib/icons/index.js';
	import { m } from '#lib/paraglide/messages.js';
	import { projectBackupsOverviewQuery } from '#lib/query/projects.js';
	import { LOCAL_DOCKER_ENVIRONMENT_ID } from '#lib/stores/environment.store.svelte.js';
	import userStore from '#lib/stores/user-store.svelte.js';
	import { canReachAccessSurfaceUrl } from '#lib/utils/auth.js';
	import { USUAL_COPIES } from '#lib/utils/backup-plan.js';
	import { tryCatch } from '#lib/utils/try-catch.js';

	const WEEK = 7 * 24 * 60 * 60 * 1000;
	const backupsPage = resolve('/(app)/backups');
	const query = createQuery(() => ({
		...projectBackupsOverviewQuery(LOCAL_DOCKER_ENVIRONMENT_ID),
		enabled: canReachAccessSurfaceUrl(page.data['permissionsManifest'], backupsPage, userStore.current)
	}));
	const control = useBackupPlan(() => query.data?.clockOffset);
	// Until when someone chose not to hear about it, on this device.
	const later = new PersistedState('nestor.backups.later', 0);

	// An app can have its own schedule; one still to bring back has nothing to copy yet.
	const bare = $derived((query.data?.apps ?? []).some((app) => !app.nextRun && !app.lost));
	const plan = $derived(
		control.plan && !control.plan.on && bare && later.current < query.dataUpdatedAt ? control.plan : undefined
	);

	async function turnOn() {
		const { error } = await tryCatch(control.change({ on: true }));
		if (!error) toast.success(m.app_backups_turned_on());
	}
</script>

{#if plan}
	<div class="flex flex-wrap items-center gap-3 rounded-xl border border-warning/40 bg-warning/5 p-3 text-sm" role="status">
		<AlertIcon class="size-5 shrink-0 text-warning" />
		<div class="grid min-w-40 flex-1 gap-0.5">
			<p class="font-medium">{m.backups_off_notice()}</p>
			<p class="text-muted-foreground">{m.app_backups_offer_text({ count: plan.copies || USUAL_COPIES })}</p>
		</div>
		<div class="flex flex-wrap gap-2">
			<Button size="sm" variant="ghost" onclick={() => (later.current = Date.now() + WEEK)}>{m.usage_later()}</Button>
			<Button size="sm" disabled={control.saving} onclick={turnOn}>
				{#if control.saving}<Spinner />{:else}<BackupIcon class="size-4" />{/if}{m.app_backups_turn_on()}
			</Button>
		</div>
	</div>
{/if}

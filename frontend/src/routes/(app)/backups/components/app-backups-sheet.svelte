<script lang="ts">
	import AppIcon from '#lib/components/app-icon.svelte';
	import { Button } from '#lib/components/ui/button/index.js';
	import { Label } from '#lib/components/ui/label/index.js';
	import * as Sheet from '#lib/components/ui/sheet/index.js';
	import { Spinner } from '#lib/components/ui/spinner/index.js';
	import { Switch } from '#lib/components/ui/switch/index.js';
	import type { AppBackups } from '#lib/hooks/use-app-backups.svelte.js';
	import type { AppFace } from '#lib/hooks/use-app-faces.svelte.js';
	import type { BackupPlanControl } from '#lib/hooks/use-backup-plan.svelte.js';
	import { BackupIcon } from '#lib/icons/index.js';
	import { m } from '#lib/paraglide/messages.js';
	import settingsStore from '#lib/stores/config-store.svelte.js';
	import { LOCAL_DOCKER_ENVIRONMENT_ID } from '#lib/stores/environment.store.svelte.js';
	import userStore from '#lib/stores/user-store.svelte.js';
	import type { ProjectBackupStatus } from '#lib/types/project.js';
	import { appBackupLabel, appBackupState, isWorking } from '#lib/utils/app-backups.js';
	import { userHasPermission } from '#lib/utils/auth.js';
	import { leftOut } from '#lib/utils/backup-plan.js';
	import { formatRelativeTime } from '#lib/utils/formatting.js';

	import AppCopies from './app-copies.svelte';
	import AppData from './app-data.svelte';
	import AppNotices from './app-notices.svelte';
	import LostApp from './lost-app.svelte';

	let {
		open = $bindable(false),
		app,
		face,
		backups,
		control
	}: {
		open?: boolean;
		app: ProjectBackupStatus;
		face: AppFace;
		backups: AppBackups;
		control: BackupPlanControl;
	} = $props();

	const can = (...permissions: string[]) =>
		permissions.every((permission) =>
			userHasPermission(userStore.current, permission, LOCAL_DOCKER_ENVIRONMENT_ID, { type: 'project', id: app.projectId })
		);
	// A copy stops the app and starts it again; going back also replaces its files.
	const canBackUp = $derived(can('projects:backup', 'projects:down', 'projects:deploy'));
	const canGoBack = $derived(can('projects:restore', 'projects:update', 'projects:down', 'projects:deploy'));
	const working = $derived(isWorking(app));
	const busy = $derived(working || backups.asking === app.projectId);
	const plan = $derived(control.plan);
	const included = $derived(!!plan && !leftOut(plan, app.projectId));
	const cleanedAfter = $derived(settingsStore.current?.unmanagedBackupRetentionDays ?? 0);
	// These have a way out above, which comes first.
	const broken = $derived(['stuck', 'asleep'].includes(appBackupState(app)));
</script>

<Sheet.Root bind:open>
	<Sheet.Content class="flex w-full flex-col overflow-y-auto sm:max-w-lg">
		<Sheet.Header>
			<div class="flex items-center gap-3 pr-6">
				<AppIcon name={face.name} icon={face.icon} class="size-11 shrink-0 text-xl" />
				<div class="min-w-0">
					<Sheet.Title><span class="block truncate">{face.name}</span></Sheet.Title>
					<Sheet.Description>
						<span class="flex items-center gap-1.5" role="status">
							{#if busy}<Spinner tone="primary" class="size-3.5 shrink-0" />{/if}
							{busy && !working ? m.app_backups_one_moment() : appBackupLabel(app)}
						</span>
					</Sheet.Description>
				</div>
			</div>
		</Sheet.Header>

		<div class="flex flex-col gap-5 px-4 pb-6">
			<AppNotices
				{app}
				name={face.name}
				service={face.service}
				{backups}
				{canBackUp}
				{canGoBack}
				canRestart={can('projects:restart')}
				{busy}
			/>

			{#if app.lost}
				<LostApp {app} name={face.name} {backups} {canGoBack} canForget={can('projects:delete')} {busy} />
			{:else if canBackUp}
				<div class="grid gap-1.5">
					<Button
						class="mobile-layout:h-11"
						variant={broken ? 'outline' : 'default'}
						disabled={busy}
						onclick={() => backups.backUp(app.projectId)}
					>
						<BackupIcon class="size-4" />{m.back_up_now()}
					</Button>
					<p class="text-xs text-muted-foreground">{face.minecraft ? m.app_backups_stays_on() : m.app_backups_stops()}</p>
				</div>
			{/if}

			<AppCopies {app} {face} {backups} {canBackUp} {canGoBack} {busy} />

			{#if app.lost}
				<!-- The rest is about an app that is here. -->
			{:else if app.ownSchedule}
				<p class="text-sm text-muted-foreground">{m.app_backups_own_schedule()}</p>
			{:else if plan?.on && !plan.custom}
				<div class="flex items-center gap-4 rounded-xl border p-3">
					<div class="min-w-0 flex-1">
						<Label for="app-automatic">{m.app_backups_this_app()}</Label>
						{#if app.nextRun}
							<p class="mt-1 text-xs text-muted-foreground">
								{m.app_backups_next_copy({ when: formatRelativeTime(app.nextRun) })}
							</p>
						{:else if !included && app.count > 0 && cleanedAfter > 0}
							<p class="mt-1 text-xs text-muted-foreground">{m.app_backups_left_out({ days: cleanedAfter })}</p>
						{/if}
					</div>
					<Switch
						id="app-automatic"
						disabled={control.saving}
						bind:checked={
							() => included,
							(wanted) => void control.change({ app: { projectId: app.projectId, included: wanted } }).catch(() => undefined)
						}
					/>
				</div>
			{/if}

			{#if !app.lost}
				<AppData
					{app}
					choices={backups.choosing(app.projectId) ?? app.choices}
					canChoose={canBackUp && backups.asking !== app.projectId}
					onChoose={(choices) => backups.choose(app.projectId, choices)}
				/>
			{/if}
		</div>
	</Sheet.Content>
</Sheet.Root>

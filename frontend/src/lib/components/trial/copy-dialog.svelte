<script lang="ts">
	import { goto } from '$app/navigation';
	import { resolve } from '$app/paths';
	import { createMutation, createQuery, useQueryClient } from '@tanstack/svelte-query';
	import { onDestroy, untrack } from 'svelte';
	import { toast } from 'svelte-sonner';

	import Nestor from '#lib/components/nestor/nestor.svelte';
	import SegmentToggle from '#lib/components/segment-toggle.svelte';
	import { Button } from '#lib/components/ui/button/index.js';
	import * as ResponsiveDialog from '#lib/components/ui/responsive-dialog/index.js';
	import { Spinner } from '#lib/components/ui/spinner/index.js';
	import { m } from '#lib/paraglide/messages.js';
	import { queryKeys } from '#lib/query/query-keys.js';
	import { projectService } from '#lib/services/project-service.js';
	import { LOCAL_DOCKER_ENVIRONMENT_ID } from '#lib/stores/environment.store.svelte.js';
	import type { ProjectBackup } from '#lib/types/project.js';
	import { extractApiErrorField, extractApiErrorMessage } from '#lib/utils/api.js';
	import { startErrorText } from '#lib/utils/app-backups.js';
	import { formatDateTimeShort } from '#lib/utils/formatting.js';
	import { spaceSectionId } from '#lib/utils/home-board.svelte.js';

	import TrialDaysSelect from './trial-days-select.svelte';
	import { CopyError, followCopy, obstacleText } from './trial.js';

	let {
		open = $bindable(false),
		app,
		backup,
		newest = false
	}: {
		open?: boolean;
		app: { projectId: string; projectName: string; name: string };
		/** The backup to copy; the app as it is now without one. */
		backup?: ProjectBackup;
		/** Starts on the newest version instead of the one the app runs. */
		newest?: boolean;
	} = $props();

	const env = LOCAL_DOCKER_ENVIRONMENT_ID;
	const queryClient = useQueryClient();
	// The same copy may be followed by a window that was closed and by a new one.
	const toastId = $derived(`copy-${app.projectId}`);
	let gone = false;
	onDestroy(() => (gone = true));

	// The version is only asked for when neither a backup nor the page that opened this window has settled it.
	const versionAsked = $derived(!backup && !newest);
	let version = $state('same');
	let days = $state(3);

	const copy = createMutation(() => ({
		mutationFn: async ({ begun }: { begun: boolean }) => {
			if (!begun) {
				await projectService.startTrial(
					app.projectId,
					{
						name: `${app.projectName}-${m.copy_name_end()}`.slice(0, 60),
						groupName: m.copy_group_name({ name: app.name }).slice(0, 60),
						backupId: backup?.id,
						days,
						newest: newest || version === 'newest'
					},
					env
				);
			}
			return followCopy(app.projectId, env);
		},
		onSuccess: async (made) => {
			await Promise.all([
				queryClient.invalidateQueries({ queryKey: queryKeys.hostingGroups(env) }),
				queryClient.invalidateQueries({ queryKey: queryKeys.containers.listPrefix(env) }),
				queryClient.invalidateQueries({ queryKey: ['projects', env, 'references'] })
			]);
			if (gone || !open) {
				toast.success(m.copy_ready_named({ name: app.name }), {
					id: toastId,
					duration: 15_000,
					action: { label: m.copy_see(), onClick: () => see(made.groupId) }
				});
			}
		},
		onError: (error) => {
			if (gone || !open) toast.error(m.copy_failed_named({ name: app.name }), { id: toastId, description: reason(error) });
		}
	}));

	const check = createQuery(() => ({
		queryKey: ['trial-check', env, app.projectId],
		queryFn: () => projectService.checkTrial(app.projectId, env),
		enabled: open && !copy.isPending && !copy.isSuccess,
		refetchOnWindowFocus: false,
		staleTime: 0,
		gcTime: 0
	}));
	const obstacle = $derived(check.data?.obstacle);

	// A copy asked for before this window opened is followed like one asked for here.
	$effect(() => {
		if (check.data?.copy?.state === 'running' && untrack(() => !copy.isPending)) copy.mutate({ begun: true });
	});

	const reason = (error: unknown) => {
		const said = error instanceof CopyError ? error.message : extractApiErrorMessage(error);
		const field = error instanceof CopyError ? error.trial?.obstacle : extractApiErrorField(error);
		return obstacleText(field) ?? startErrorText(said) ?? said;
	};
	const names = (paths: string[]) => paths.join(', ');

	function see(groupId: string | undefined) {
		open = false;
		if (!groupId) return;
		void goto(resolve(`/(app)/home?group=${encodeURIComponent(spaceSectionId(groupId))}`));
	}
</script>

<ResponsiveDialog.Root bind:open title={m.copy_title({ name: app.name })} contentClass="sm:max-w-lg">
	<div class="flex flex-col gap-5 py-4 text-sm">
		{#if copy.isSuccess}
			<div class="flex items-center gap-4" role="status">
				<Nestor pose="wave" size={64} />
				<div class="min-w-0 flex-1">
					<p class="text-base font-medium">{m.copy_ready()}</p>
					<p class="mt-1 text-muted-foreground">{m.copy_ready_text()}</p>
				</div>
			</div>
			{#if copy.data.readOnly.length > 0}
				<p class="wrap-anywhere">{m.copy_read_only({ names: names(copy.data.readOnly) })}</p>
			{/if}
			{#if copy.data.empty.length > 0}
				<p class="wrap-anywhere">{m.copy_empty({ names: names(copy.data.empty) })}</p>
			{/if}
		{:else if copy.isPending}
			<div class="flex items-center gap-4" role="status">
				<Spinner tone="primary" class="size-6 shrink-0" />
				<div class="min-w-0 flex-1">
					<p class="text-base font-medium">{m.copy_working()}</p>
					<p class="mt-1 text-muted-foreground">{m.copy_working_text()}</p>
				</div>
			</div>
		{:else if check.isPending}
			<p class="flex items-center gap-2 text-muted-foreground" role="status">
				<Spinner class="size-4" />{m.copy_checking()}
			</p>
		{:else if check.isError}
			<div class="flex flex-col items-start gap-3" role="alert">
				<p class="text-destructive">{extractApiErrorMessage(check.error)}</p>
				<Button size="sm" variant="outline" onclick={() => check.refetch()}>{m.common_retry()}</Button>
			</div>
		{:else if obstacle}
			<div role="status">
				<p class="text-base font-medium">{m.copy_impossible()}</p>
				<p class="mt-1 text-muted-foreground">{obstacleText(obstacle) ?? check.data?.reason}</p>
			</div>
		{:else}
			<p>{m.copy_intro({ name: app.name })}</p>
			<div class="flex flex-col gap-4 rounded-2xl border p-4">
				{#if backup}
					<div class="flex flex-col gap-1.5">
						<p>{m.copy_from_backup({ date: formatDateTimeShort(backup.createdAt) })}</p>
						{#if !backup.images?.length}
							<p class="text-muted-foreground">{m.copy_version_unknown()}</p>
						{/if}
					</div>
				{:else if newest}
					<p>{m.copy_newest()}</p>
				{:else if versionAsked}
					<div class="flex flex-wrap items-center justify-between gap-x-3 gap-y-2">
						<span class="font-medium">{m.common_version()}</span>
						<SegmentToggle
							label={m.common_version()}
							options={[
								{ value: 'same', label: m.copy_version_same() },
								{ value: 'newest', label: m.copy_version_newest() }
							]}
							current={version}
							onSelect={(next) => (version = next)}
						/>
					</div>
				{/if}
				<TrialDaysSelect id="copy-days" bind:value={days} />
			</div>
			<ul class="flex list-disc flex-col gap-1.5 pl-5 text-muted-foreground">
				{#if !backup}<li>{m.copy_pause({ name: app.name })}</li>{/if}
				<li>{m.copy_same_powers()}</li>
				<li>{m.copy_end()}</li>
			</ul>
			{#if copy.isError}
				<div role="alert">
					<p class="font-medium text-destructive">{m.copy_failed()}</p>
					<p class="mt-1 wrap-anywhere">{reason(copy.error)}</p>
					{#if copy.error instanceof CopyError && copy.error.trial}
						<p class="mt-1 text-muted-foreground">
							{copy.error.trial.left ? m.copy_failed_left() : m.copy_failed_text()}
						</p>
					{/if}
				</div>
			{/if}
		{/if}
	</div>

	{#snippet footer()}
		<div class="flex w-full justify-end gap-2">
			{#if copy.isSuccess}
				<Button variant="ghost" onclick={() => (open = false)}>{m.common_close()}</Button>
				<Button onclick={() => copy.data && see(copy.data.groupId)}>{m.copy_see()}</Button>
			{:else if copy.isPending || obstacle || !check.data}
				<Button variant="ghost" onclick={() => (open = false)}>{m.common_close()}</Button>
			{:else}
				<Button variant="ghost" onclick={() => (open = false)}>{m.common_cancel()}</Button>
				<Button onclick={() => copy.mutate({ begun: false })}>{m.copy_create()}</Button>
			{/if}
		</div>
	{/snippet}
</ResponsiveDialog.Root>

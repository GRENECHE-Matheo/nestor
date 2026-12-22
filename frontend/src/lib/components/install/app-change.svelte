<script lang="ts">
	import { resolve } from '$app/paths';
	import { createQuery, useQueryClient } from '@tanstack/svelte-query';
	import { toast } from 'svelte-sonner';

	import Nestor from '#lib/components/nestor/nestor.svelte';
	import { Button } from '#lib/components/ui/button/index.js';
	import { Input } from '#lib/components/ui/input/index.js';
	import * as ResponsiveDialog from '#lib/components/ui/responsive-dialog/index.js';
	import { BackupIcon, TrashIcon } from '#lib/icons/index.js';
	import { m } from '#lib/paraglide/messages.js';
	import { queryKeys } from '#lib/query/query-keys.js';
	import { projectService } from '#lib/services/project-service.js';
	import { LOCAL_DOCKER_ENVIRONMENT_ID as env } from '#lib/stores/environment.store.svelte.js';
	import type { AppChange, AppReference } from '#lib/types/install.js';
	import { extractApiErrorMessage } from '#lib/utils/api.js';
	import { interfaceMode } from '#lib/utils/interface-mode.svelte.js';

	let {
		app,
		open = $bindable(false),
		onDone,
		container
	}: {
		app: AppReference;
		open?: boolean;
		onDone: () => void;
		container?: string;
	} = $props();
	const client = useQueryClient();
	const preview = createQuery(() => ({
		queryKey: ['app-change', env, app.id],
		queryFn: () => projectService.previewAppChange(env, app.id),
		enabled: open,
		refetchOnWindowFocus: false,
		retry: false,
		staleTime: 0,
		gcTime: 0
	}));
	const plan = $derived(preview.data);
	const changed = $derived(
		!!plan &&
			(plan.archived !== app.isArchived || plan.name !== app.name || (!!container && !plan.containers.includes(container)))
	);
	let erase = $state(false);
	let confirm = $state('');
	let working = $state(false);
	let failure = $state('');
	const action = $derived.by((): AppChange['action'] => {
		if (erase) return 'erase';
		return app.isArchived ? 'restore' : 'keep';
	});
	const blocked = $derived(action === 'restore' && !!plan?.busyPorts?.length);
	const submit = $derived.by(() => {
		if (erase) return m.erase_installation();
		if (app.isArchived) return m.reinstall();
		return plan?.retainContainers ? m.set_aside() : m.uninstall();
	});
	const keepHint = $derived.by(() => {
		if (app.isArchived) return m.restore_exact();
		return plan?.retainContainers ? m.keep_container() : m.keep_storage();
	});
	const pose = $derived.by(() => {
		if (working) return 'work';
		return erase ? 'oops' : 'idle';
	});
	async function apply() {
		if (
			!plan ||
			working ||
			preview.isFetching ||
			preview.isError ||
			changed ||
			blocked ||
			failure ||
			(erase && (!plan.canErase || confirm !== app.name))
		)
			return;
		working = true;
		const { id, name } = app;
		const current = action;
		try {
			await projectService.changeApp(env, id, {
				action: current,
				revision: plan.revision,
				confirmation: erase ? confirm : undefined
			});
			if (current === 'restore') toast.success(m.app_restored({ name }));
			else if (current === 'keep') toast.success(m.app_saved({ name }));
			else toast.success(m.app_removed({ name }));
			open = false;
			onDone();
		} catch (e) {
			const reason = extractApiErrorMessage(e);
			if (/installation changed, please review it again/i.test(reason)) failure = m.installation_changed();
			else if (current === 'restore' && /port is already allocated|address already in use|only one usage/i.test(reason))
				failure = m.restore_failed_port();
			else failure = reason;
			toast.error(m.manage_action_failed(), { description: failure });
		} finally {
			working = false;
			await Promise.all([
				client.invalidateQueries({ queryKey: queryKeys.containers.listPrefix(env) }),
				client.invalidateQueries({ queryKey: queryKeys.projects.listPrefix(env) }),
				client.invalidateQueries({ queryKey: queryKeys.takeover.apps })
			]);
		}
	}
</script>

<ResponsiveDialog.Root
	bind:open
	title={app.isArchived ? m.saved_installation() : m.uninstall()}
	dismissible={!working}
	contentClass="sm:max-w-lg"
>
	<div class="grid min-w-0 gap-4 py-2">
		<div class="flex items-center gap-3">
			<Nestor size={60} {pose} class="shrink-0" />
			<div class="min-w-0">
				<p class="font-semibold break-words">{app.name}</p>
				<p class="text-sm text-muted-foreground">{app.isArchived ? m.restore_summary() : m.review_affected()}</p>
			</div>
		</div>
		{#if preview.isFetching}
			<p role="status">{m.common_loading()}</p>
		{:else if failure || preview.isError || changed}
			<p role="alert" class="text-sm break-words text-destructive">
				{failure || (changed ? m.installation_changed() : extractApiErrorMessage(preview.error))}
			</p>
			<div class="flex flex-wrap gap-2">
				<Button
					variant="outline"
					onclick={() => {
						erase = false;
						confirm = '';
						failure = '';
						void preview.refetch();
					}}>{m.common_retry()}</Button
				>
				<Button variant="link" href={resolve(`/(app)/projects/[projectId]?env=${env}&tab=services`, { projectId: app.id })}
					>{m.install_view_project()}</Button
				>
			</div>
		{:else if plan}
			<div class="grid gap-2 rounded-xl border bg-muted/30 p-3">
				<p class="text-xs font-medium text-muted-foreground">{m.affected_services()}</p>
				<div class="flex flex-wrap gap-1">
					{#each plan.services as service (service)}<span class="max-w-full rounded-lg border bg-card px-2 py-1 text-sm break-all"
							>{service}</span
						>{/each}
				</div>
				{#if !interfaceMode.simple}
					{#if plan.containers.length}<p class="font-mono text-xs break-all">{plan.containers.join(', ')}</p>{/if}
					{#if plan.volumes.length}<p class="font-mono text-xs break-all">
							{m.storage_list({ names: plan.volumes.join(', ') })}
						</p>{/if}
				{/if}
			</div>
			{#if blocked}
				<div role="alert" class="grid gap-2 rounded-xl border border-warning/40 bg-warning/5 p-3 text-sm">
					{#each plan.busyPorts ?? [] as conflict}
						<p class="font-medium break-words">{m.restore_busy_port({ app: conflict.app, port: String(conflict.port) })}</p>
					{/each}
					<p class="text-xs text-muted-foreground">{m.restore_busy_help()}</p>
					<Button size="sm" variant="outline" onclick={() => void preview.refetch()}>{m.common_retry()}</Button>
				</div>
			{/if}
			<fieldset class="grid gap-2" disabled={working}>
				<label
					class="flex cursor-pointer items-start gap-3 rounded-xl border p-3 {erase ? '' : 'border-primary/50 bg-primary/5'}"
				>
					<input
						type="radio"
						name="app-change"
						class="mt-1 accent-primary"
						checked={!erase}
						onchange={() => {
							erase = false;
							confirm = '';
						}}
					/>
					<span class="grid gap-1 text-sm">
						<strong class="flex items-center gap-2"
							><BackupIcon class="size-4 text-primary" />{app.isArchived ? m.reinstall() : m.keep_settings()}</strong
						>
						<span class="text-xs text-muted-foreground">{keepHint}</span>
					</span>
				</label>
				{#if plan.canErase}
					<label
						class="flex cursor-pointer items-start gap-3 rounded-xl border p-3 {erase
							? 'border-destructive/50 bg-destructive/5'
							: ''}"
					>
						<input
							type="radio"
							name="app-change"
							class="mt-1 accent-destructive"
							checked={erase}
							onchange={() => (erase = true)}
						/>
						<span class="grid gap-1 text-sm">
							<strong class="flex items-center gap-2"
								><TrashIcon class="size-4 text-destructive" />{m.erase_installation()}</strong
							>
							<span class="text-xs text-muted-foreground">{m.erase_warning()}</span>
						</span>
					</label>
				{:else}
					<p class="text-xs text-muted-foreground">{m.shared_storage_protected()}</p>
				{/if}
				{#if plan.external}<p class="text-xs text-muted-foreground">{m.external_untouched()}</p>{/if}
				{#if erase}
					<label class="grid gap-2 text-sm"
						>{m.enter_app_name({ name: app.name })}
						<Input bind:value={confirm} autocomplete="off" spellcheck={false} placeholder={app.name} />
					</label>
				{/if}
			</fieldset>
		{/if}
	</div>
	{#snippet footer()}
		<Button variant="ghost" disabled={working} onclick={() => (open = false)}>{m.common_cancel()}</Button>
		<Button
			variant={erase ? 'destructive' : 'default'}
			disabled={working ||
				!plan ||
				preview.isFetching ||
				preview.isError ||
				changed ||
				blocked ||
				!!failure ||
				(erase && (!plan?.canErase || confirm !== app.name))}
			onclick={apply}>{working ? m.common_loading() : submit}</Button
		>
	{/snippet}
</ResponsiveDialog.Root>

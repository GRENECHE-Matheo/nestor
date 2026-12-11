<script lang="ts">
	import { createMutation, createQuery, useQueryClient } from '@tanstack/svelte-query';
	import { toast } from 'svelte-sonner';

	import { Button } from '#lib/components/ui/button/index.js';
	import * as ResponsiveDialog from '#lib/components/ui/responsive-dialog/index.js';
	import { Skeleton } from '#lib/components/ui/skeleton/index.js';
	import { Spinner } from '#lib/components/ui/spinner/index.js';
	import { Switch } from '#lib/components/ui/switch/index.js';
	import {
		AlertIcon,
		BackupIcon,
		CodeIcon,
		InfoIcon,
		LayersIcon,
		RestartIcon,
		ShieldCheckIcon,
		UploadIcon
	} from '#lib/icons/index.js';
	import { m } from '#lib/paraglide/messages.js';
	import { queryKeys } from '#lib/query/query-keys.js';
	import { takeoverService } from '#lib/services/takeover-service.js';
	import type { TakeoverResult } from '#lib/types/takeover.js';
	import { extractApiErrorMessage } from '#lib/utils/api.js';

	// « Confier à Nestor »: says plainly what taking an app over does, then does it in one click.
	let {
		containerId,
		open = $bindable(false),
		onDone
	}: { containerId: string; open?: boolean; onDone?: (result: TakeoverResult) => void } = $props();

	const queryClient = useQueryClient();
	const planQuery = createQuery(() => ({
		queryKey: queryKeys.takeover.plan(containerId),
		queryFn: () => takeoverService.plan(containerId),
		enabled: open,
		staleTime: 0
	}));
	const plan = $derived(planQuery.data);
	const players = $derived(plan?.players ?? []);
	let sharePacks = $state(true);
	let showCompose = $state(false);

	const takeMutation = createMutation(() => ({
		mutationFn: () => takeoverService.take(containerId, { confirm: players.length > 0, sharePacks }),
		onSuccess: async (result) => {
			const details = [result.backup ? m.takeover_done_backup() : '', result.packTaken ? m.takeover_done_pack() : '']
				.filter(Boolean)
				.join(' ');
			toast.success(m.takeover_done({ name: result.projectName }), { description: details || undefined });
			if (result.packError) toast.warning(m.takeover_pack_failed(), { description: result.packError });
			open = false;
			// The old containers are gone: their plan is of no use any more.
			queryClient.removeQueries({ queryKey: ['takeover', 'plan'] });
			await queryClient.invalidateQueries({ queryKey: queryKeys.takeover.apps });
			onDone?.(result);
		},
		onError: (error) => toast.error(m.takeover_failed(), { description: extractApiErrorMessage(error) })
	}));

	const blockedText = (reason: string) =>
		reason === 'self'
			? m.takeover_blocked_self()
			: reason === 'managed'
				? m.takeover_blocked_managed()
				: reason === 'swarm'
					? m.takeover_blocked_swarm()
					: m.takeover_blocked_internal();
</script>

<ResponsiveDialog.Root
	bind:open
	title={plan ? m.takeover_title({ name: plan.project || plan.containers[0] || plan.name }) : m.takeover_button()}
	contentClass="sm:max-w-130"
	dismissible={!takeMutation.isPending}
>
	<div class="flex flex-col gap-4 py-2">
		{#if planQuery.isPending}
			<Skeleton class="h-40" />
		{:else if planQuery.isError || !plan}
			<p class="text-sm text-destructive">{planQuery.error ? extractApiErrorMessage(planQuery.error) : ''}</p>
		{:else if plan.blocked}
			<p class="flex items-start gap-2 text-sm text-muted-foreground">
				<InfoIcon class="mt-0.5 size-4 shrink-0" />{blockedText(plan.blocked)}
			</p>
		{:else if takeMutation.isPending}
			<div class="flex flex-col items-center gap-3 rounded-2xl border border-primary/30 bg-primary/5 p-6 text-center">
				<Spinner class="size-6" />
				<p class="font-medium">{m.takeover_working()}</p>
				<p class="text-xs text-muted-foreground">{m.takeover_working_hint()}</p>
			</div>
		{:else}
			<p class="text-sm text-muted-foreground">
				{plan.manager === 'portainer' ? m.takeover_lead_portainer() : m.takeover_lead()}
			</p>
			<ul class="flex flex-col gap-2.5">
				{#if plan.minecraft}
					<li class="flex items-start gap-3 text-sm">
						<span class="flex size-7 shrink-0 items-center justify-center rounded-lg bg-primary/15 text-primary"
							><BackupIcon class="size-4" /></span
						>
						<span class="pt-1">{m.takeover_step_backup()}</span>
					</li>
				{/if}
				<li class="flex items-start gap-3 text-sm">
					<span class="flex size-7 shrink-0 items-center justify-center rounded-lg bg-primary/15 text-primary"
						><LayersIcon class="size-4" /></span
					>
					<span class="pt-1">{m.takeover_step_same()}</span>
				</li>
				{#if plan.running}
					<li class="flex items-start gap-3 text-sm">
						<span class="flex size-7 shrink-0 items-center justify-center rounded-lg bg-primary/15 text-primary"
							><RestartIcon class="size-4" /></span
						>
						<span class="pt-1">{m.takeover_step_restart()}</span>
					</li>
				{/if}
				{#if plan.pack}
					<li class="flex items-start gap-3 text-sm">
						<span class="flex size-7 shrink-0 items-center justify-center rounded-lg bg-primary/15 text-primary"
							><UploadIcon class="size-4" /></span
						>
						<span class="pt-1">{m.takeover_step_pack()}</span>
					</li>
				{/if}
				<li class="flex items-start gap-3 text-sm">
					<span class="flex size-7 shrink-0 items-center justify-center rounded-lg bg-primary/15 text-primary"
						><ShieldCheckIcon class="size-4" /></span
					>
					<span class="pt-1">{m.takeover_step_safe()}</span>
				</li>
			</ul>

			{#if plan.pack?.shareAddress}
				<label class="flex items-center justify-between gap-4 rounded-xl border p-3">
					<span class="flex flex-col gap-0.5">
						<span class="text-sm font-medium">{m.takeover_share_packs()}</span>
						<span class="text-xs text-muted-foreground">
							{m.takeover_share_packs_hint({
								address: `${plan.pack.shareAddress}:${plan.pack.sharePort}`,
								container: plan.pack.portTakenBy ?? ''
							})}
						</span>
					</span>
					<Switch bind:checked={sharePacks} />
				</label>
			{/if}

			{#if players.length > 0}
				<p class="flex items-start gap-2 rounded-xl bg-warning/10 p-3 text-sm text-warning">
					<AlertIcon class="mt-0.5 size-4 shrink-0" />
					{m.takeover_players({ names: players.join(', ') })}
				</p>
			{/if}

			{#if plan.notes?.length}
				<div class="flex flex-col gap-1 text-xs text-muted-foreground">
					<p class="font-medium text-foreground">{m.takeover_notes()}</p>
					{#each plan.notes as note (note)}<p>{note}</p>{/each}
				</div>
			{/if}

			{#if plan.manager === 'portainer'}
				<p class="flex items-start gap-2 text-xs text-muted-foreground">
					<InfoIcon class="mt-0.5 size-3.5 shrink-0" />{m.takeover_portainer_after({ project: plan.project ?? '' })}
				</p>
			{/if}

			{#if plan.compose}
				<div class="flex flex-col gap-2">
					<Button variant="ghost" size="sm" class="w-fit" onclick={() => (showCompose = !showCompose)}>
						<CodeIcon class="size-4" />{showCompose ? m.takeover_hide_compose() : m.takeover_show_compose()}
					</Button>
					{#if showCompose}
						<pre class="max-h-64 overflow-auto rounded-xl bg-muted/40 p-3 font-mono text-xs">{plan.compose}</pre>
					{/if}
				</div>
			{/if}
		{/if}
	</div>

	{#snippet footer()}
		<div class="flex justify-end gap-2">
			<Button variant="ghost" disabled={takeMutation.isPending} onclick={() => (open = false)}>
				{plan?.blocked ? m.common_close() : m.common_cancel()}
			</Button>
			{#if plan && !plan.blocked}
				<Button disabled={takeMutation.isPending} onclick={() => takeMutation.mutate()}>
					{#if takeMutation.isPending}<Spinner />{/if}
					{players.length > 0 ? m.takeover_confirm_players() : m.takeover_confirm()}
				</Button>
			{/if}
		</div>
	{/snippet}
</ResponsiveDialog.Root>

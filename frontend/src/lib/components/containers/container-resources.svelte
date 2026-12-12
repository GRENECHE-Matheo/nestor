<script lang="ts">
	import { createMutation, createQuery, useQueryClient } from '@tanstack/svelte-query';
	import { toast } from 'svelte-sonner';

	import { Button } from '#lib/components/ui/button/index.js';
	import { Skeleton } from '#lib/components/ui/skeleton/index.js';
	import { Slider } from '#lib/components/ui/slider/index.js';
	import { Spinner } from '#lib/components/ui/spinner/index.js';
	import { m } from '#lib/paraglide/messages.js';
	import { queryKeys } from '#lib/query/query-keys.js';
	import { containerService } from '#lib/services/container-service.js';
	import type { ContainerResourceLimits } from '#lib/types/container.js';
	import { extractApiErrorMessage } from '#lib/utils/api.js';
	import { bytes } from '#lib/utils/formatting.js';

	import ResourceGuide from './resource-guide.svelte';

	let {
		environmentId,
		guided = false,
		running = false,
		simple = false,
		containerId,
		appName,
		containerName,
		image = '',
		environment = []
	}: {
		environmentId: string;
		guided?: boolean;
		running?: boolean;
		simple?: boolean;
		containerId: string;
		appName: string;
		containerName: string;
		image?: string;
		environment?: string[];
	} = $props();

	const MEMORY_STEP_MB = 256;
	const MEMORY_PRESETS_MB = [512, 1024, 2048, 4096, 8192, 16384];
	const CPU_PRESETS = [0.5, 1, 2, 4, 8];

	const queryClient = useQueryClient();
	const resourcesQuery = createQuery(() => ({
		queryKey: queryKeys.containers.resources(environmentId, containerId),
		queryFn: () => containerService.getContainerResources(containerId, environmentId)
	}));
	const current = $derived(resourcesQuery.data);

	// The server's values until the user moves a control.
	let analyzing = $state(false);
	let manual = $state(false);
	let draft = $state<ContainerResourceLimits | null>(null);
	const shown = $derived(draft ?? { memoryMb: current?.memoryMb ?? 0, cpus: current?.cpus ?? 0 });
	const changed = $derived(!!current && (shown.memoryMb !== current.memoryMb || shown.cpus !== current.cpus));

	const memoryMax = $derived(
		Math.max(MEMORY_STEP_MB, Math.floor((current?.hostMemoryMb ?? 0) / MEMORY_STEP_MB) * MEMORY_STEP_MB)
	);
	const memoryPresets = $derived(MEMORY_PRESETS_MB.filter((mb) => mb < (current?.hostMemoryMb ?? 0)));
	const cpuPresets = $derived(CPU_PRESETS.filter((count) => count < (current?.hostCpus ?? 0)));

	function size(mb: number): string {
		return mb === 0 ? m.resources_no_limit() : (bytes.format(mb * 1024 * 1024, { decimalPlaces: 1 }) ?? `${mb} MB`);
	}

	function cores(count: number): string {
		if (simple && !manual && current?.hostCpus && count > 0) {
			return (count / current.hostCpus).toLocaleString(undefined, { style: 'percent', maximumFractionDigits: 2 });
		}
		return count === 0 ? m.resources_no_limit() : m.resources_cores({ count: count.toLocaleString() });
	}

	type Snapshot = { env: string; id: string; before: ContainerResourceLimits; after: ContainerResourceLimits };
	let undo = $state<Snapshot | null>(null);
	function equal(a: ContainerResourceLimits, b: ContainerResourceLimits) {
		return a.cpus === b.cpus && a.memoryMb === b.memoryMb;
	}
	const previous = $derived(
		undo && undo.env === environmentId && undo.id === containerId && current && equal(current, undo.after) ? undo.before : null
	);
	function setDraft(change: Partial<ContainerResourceLimits>) {
		draft = { ...shown, ...change };
	}

	// itzg/minecraft-server gives Java the MEMORY (or MAX_MEMORY) amount, 1 GB when unset; the limit must leave room above it.
	const javaHeapMb = $derived.by(() => {
		if (!/minecraft/i.test(image)) return null;
		for (const key of ['MAX_MEMORY', 'MEMORY']) {
			const raw = environment.find((line) => line.startsWith(`${key}=`))?.slice(key.length + 1);
			const match = raw ? /^(\d+(?:\.\d+)?)\s*([gm])$/i.exec(raw.trim()) : null;
			if (match) return Number(match[1]) * (match[2]!.toLowerCase() === 'g' ? 1024 : 1);
		}
		return /itzg\//i.test(image) ? 1024 : null;
	});
	const javaRoomMb = $derived(javaHeapMb ? Math.ceil((javaHeapMb * 1.25) / MEMORY_STEP_MB) * MEMORY_STEP_MB : null);
	const javaTooTight = $derived(!!javaRoomMb && shown.memoryMb > 0 && shown.memoryMb < javaRoomMb);

	const ownerNote = $derived.by(() => {
		switch (current?.owner) {
			case 'project':
				return !simple && current.projectId ? m.resources_compose({ project: current.projectId }) : m.resources_owner_project();
			case 'external':
				return m.resources_owner_external({ name: current.composeProject ?? '' });
			default:
				return m.resources_owner_container();
		}
	});

	const saveMutation = createMutation(() => ({
		mutationFn: async ({ env, id, before, after }: Snapshot) => {
			const latest = await containerService.getContainerResources(id, env);
			if (
				latest.containerId !== id ||
				!equal(latest, before) ||
				latest.owner !== current?.owner ||
				latest.projectId !== current?.projectId
			) {
				draft = null;
				undo = null;
				await queryClient.invalidateQueries({ queryKey: queryKeys.containers.resources(env, id) });
				throw new Error(m.resources_outdated());
			}
			return containerService.updateContainerResources(id, after, env);
		},
		onSuccess: async (result, { env, id, before }) => {
			undo = { env, id, before, after: { cpus: result.cpus, memoryMb: result.memoryMb } };
			// Every change, removing a limit included, applies to the running app without a restart.
			toast.success(m.resources_applied_to({ name: appName }), { description: m.resources_saved_live() });
			draft = null;
			queryClient.setQueryData(queryKeys.containers.resources(env, result.containerId), result);
			await Promise.all([
				queryClient.invalidateQueries({ queryKey: queryKeys.containers.listPrefix(env) }),
				queryClient.invalidateQueries({ queryKey: queryKeys.containers.detail(env, id), exact: true })
			]);
		},
		onError: (error) => toast.error(m.resources_failed(), { description: extractApiErrorMessage(error) })
	}));

	function apply() {
		if (!current || !changed || analyzing || saveMutation.isPending) return;
		saveMutation.mutate({
			env: environmentId,
			id: containerId,
			before: { memoryMb: current.memoryMb, cpus: current.cpus },
			after: { ...shown }
		});
	}
</script>

<div class="flex flex-col gap-5">
	{#if resourcesQuery.isError}
		<p class="text-sm text-destructive">{extractApiErrorMessage(resourcesQuery.error)}</p>
	{:else if !current}
		<Skeleton class="h-40 w-full" />
	{:else}
		{#if guided}
			<fieldset disabled={saveMutation.isPending} class="min-w-0">
				<ResourceGuide
					{environmentId}
					{current}
					{simple}
					{running}
					{javaRoomMb}
					{changed}
					{shown}
					bind:analyzing
					onChoose={(limits) => {
						draft = limits;
						manual = false;
					}}
				/>
			</fieldset>
			{#if previous && !changed}
				<Button
					size="sm"
					variant="outline"
					disabled={analyzing || saveMutation.isPending}
					onclick={() => {
						if (previous) draft = { ...previous };
					}}>{m.resources_restore_preview()}</Button
				>
			{/if}
			{#if simple}
				<button
					type="button"
					class="self-start text-sm font-medium hover:underline"
					aria-expanded={manual}
					disabled={analyzing}
					onclick={() => (manual = !manual)}
				>
					{manual ? m.hide_manual_controls() : m.adjust_manually()}
				</button>
			{/if}
		{/if}
		{#if !simple || manual}
			<fieldset class="flex min-w-0 flex-col gap-5" disabled={saveMutation.isPending || analyzing}>
				<div class="flex flex-col gap-3">
					<div class="flex items-baseline justify-between gap-2">
						<span class="text-sm font-medium">{m.resources_memory()}</span>
						<span class="text-sm text-muted-foreground tabular-nums">
							{shown.memoryMb === 0
								? size(0)
								: m.resources_of_host({ value: size(shown.memoryMb), total: size(current.hostMemoryMb) })}
						</span>
					</div>
					<Slider
						type="single"
						disabled={saveMutation.isPending || analyzing}
						value={shown.memoryMb}
						min={0}
						max={memoryMax}
						step={MEMORY_STEP_MB}
						aria-label={m.resources_memory()}
						onValueChange={(value: number) => setDraft({ memoryMb: value })}
					/>
					<div class="flex flex-wrap gap-1.5">
						{#each [0, ...memoryPresets] as mb (mb)}
							<Button
								size="sm"
								variant={shown.memoryMb === mb ? 'default' : 'outline'}
								aria-pressed={shown.memoryMb === mb}
								onclick={() => setDraft({ memoryMb: mb })}
							>
								{size(mb)}
							</Button>
						{/each}
					</div>
				</div>

				<div class="flex flex-col gap-3">
					<div class="flex items-baseline justify-between gap-2">
						<span class="text-sm font-medium">{m.resources_cpu()}</span>
						<span class="text-sm text-muted-foreground tabular-nums">
							{shown.cpus === 0 ? cores(0) : m.resources_of_host({ value: cores(shown.cpus), total: cores(current.hostCpus) })}
						</span>
					</div>
					<Slider
						type="single"
						disabled={saveMutation.isPending || analyzing}
						value={shown.cpus}
						min={0}
						max={Math.max(1, current.hostCpus)}
						step={0.25}
						aria-label={m.resources_cpu()}
						onValueChange={(value: number) => setDraft({ cpus: value })}
					/>
					<div class="flex flex-wrap gap-1.5">
						{#each [0, ...cpuPresets] as count (count)}
							<Button
								size="sm"
								variant={shown.cpus === count ? 'default' : 'outline'}
								aria-pressed={shown.cpus === count}
								onclick={() => setDraft({ cpus: count })}
							>
								{cores(count)}
							</Button>
						{/each}
					</div>
				</div>
			</fieldset>
		{/if}
		{#if javaTooTight && javaHeapMb && javaRoomMb}
			<p class="text-xs text-warning">{m.resources_java_hint({ heap: size(javaHeapMb), recommended: size(javaRoomMb) })}</p>
			{#if guided && javaRoomMb < current.hostMemoryMb}
				<Button
					size="sm"
					variant="outline"
					disabled={analyzing || saveMutation.isPending}
					onclick={() => {
						if (javaRoomMb) setDraft({ memoryMb: javaRoomMb });
					}}>{m.resources_java_preview({ memory: size(javaRoomMb) })}</Button
				>
			{/if}
		{/if}
		{#if guided || changed}
			<div class="rounded-xl border bg-muted/30 p-3 text-sm">
				<h4 class="mb-1 font-semibold wrap-anywhere">{changed ? m.resources_target({ name: appName }) : m.current_limits()}</h4>
				{#if changed}
					<p class="mb-2 text-xs wrap-anywhere text-muted-foreground">
						{simple ? m.resources_here() : m.resources_technical({ name: containerName, id: containerId.slice(0, 12) })}
					</p>
				{/if}
				{#each [{ label: m.home_cpu(), before: cores(current.cpus), after: cores(shown.cpus) }, { label: m.home_memory(), before: size(current.memoryMb), after: size(shown.memoryMb) }] as row (row.label)}
					<div class="flex flex-wrap items-baseline justify-between gap-x-2 py-0.5">
						<span class="text-muted-foreground">{row.label}</span>
						<span class="text-right font-medium tabular-nums">
							{#if row.before !== row.after}<span class="text-muted-foreground">{row.before} →&nbsp;</span
								>{row.after}{:else if changed}{m.resources_unchanged({ value: row.after })}{:else}{row.after}{/if}
						</span>
					</div>
				{/each}
				{#if changed}
					<p class="mt-2 text-xs wrap-anywhere text-muted-foreground">
						{ownerNote}
						{#if !simple}{m.resources_live_hint()}{/if}
					</p>
					{#if shown.memoryMb > 0 && (!current.memoryMb || shown.memoryMb < current.memoryMb)}
						<p class="mt-1 text-xs text-warning">{m.resources_lower()}</p>
					{/if}
				{/if}
			</div>
		{/if}
		{#if !simple || changed}
			{#if !changed}<p class="text-xs text-muted-foreground">{ownerNote}</p>{/if}

			<div class="flex justify-end gap-2">
				{#if changed}
					<Button variant="ghost" onclick={() => (draft = null)} disabled={saveMutation.isPending}>{m.common_cancel()}</Button>
				{/if}
				<Button
					onclick={apply}
					disabled={!changed ||
						analyzing ||
						saveMutation.isPending ||
						(simple && javaTooTight && shown.memoryMb !== current.memoryMb)}
				>
					{#if saveMutation.isPending}<Spinner />{/if}
					{m.apply()}
				</Button>
			</div>
		{/if}
	{/if}
</div>

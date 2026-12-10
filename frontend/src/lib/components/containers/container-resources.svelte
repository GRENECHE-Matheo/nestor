<script lang="ts">
	import { createMutation, createQuery, useQueryClient } from '@tanstack/svelte-query';
	import { toast } from 'svelte-sonner';

	import { openConfirmDialog } from '#lib/components/confirm-dialog/index.js';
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

	let {
		environmentId,
		containerId,
		name,
		image = '',
		environment = [],
		onRecreated
	}: {
		environmentId: string;
		containerId: string;
		name: string;
		image?: string;
		environment?: string[];
		/** Called with the new ID when lifting a limit recreated the container. */
		onRecreated?: (containerId: string) => void;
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
	let draft = $state<ContainerResourceLimits | null>(null);
	const shown = $derived(draft ?? { memoryMb: current?.memoryMb ?? 0, cpus: current?.cpus ?? 0 });
	const changed = $derived(!!current && (shown.memoryMb !== current.memoryMb || shown.cpus !== current.cpus));
	// Docker can change a limit on a running container but not remove one.
	const lifting = $derived(
		!!current && ((shown.memoryMb === 0 && current.memoryMb > 0) || (shown.cpus === 0 && current.cpus > 0))
	);
	const blocked = $derived(lifting && current?.owner === 'external');

	const memoryMax = $derived(
		Math.max(MEMORY_STEP_MB, Math.floor((current?.hostMemoryMb ?? 0) / MEMORY_STEP_MB) * MEMORY_STEP_MB)
	);
	const memoryPresets = $derived(MEMORY_PRESETS_MB.filter((mb) => mb < (current?.hostMemoryMb ?? 0)));
	const cpuPresets = $derived(CPU_PRESETS.filter((count) => count <= (current?.hostCpus ?? 0)));

	function size(mb: number): string {
		return mb === 0 ? m.resources_no_limit() : (bytes.format(mb * 1024 * 1024, { decimalPlaces: 1 }) ?? `${mb} MB`);
	}

	function cores(count: number): string {
		return count === 0 ? m.resources_no_limit() : m.resources_cores({ count: count.toLocaleString() });
	}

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
				return m.resources_owner_project();
			case 'external':
				return m.resources_owner_external({ name: current.composeProject ?? '' });
			default:
				return m.resources_owner_container();
		}
	});

	const saveMutation = createMutation(() => ({
		mutationFn: (limits: ContainerResourceLimits) =>
			containerService.updateContainerResources(containerId, limits, environmentId),
		onSuccess: async (result) => {
			toast.success(m.resources_saved(), { description: result.recreated ? undefined : m.resources_saved_live() });
			draft = null;
			queryClient.setQueryData(queryKeys.containers.resources(environmentId, result.containerId), result);
			await queryClient.invalidateQueries({ queryKey: queryKeys.containers.all });
			await queryClient.invalidateQueries({ queryKey: queryKeys.containers.detail(environmentId, containerId) });
			if (result.containerId !== containerId) onRecreated?.(result.containerId);
		},
		onError: (error) => toast.error(m.resources_failed(), { description: extractApiErrorMessage(error) })
	}));

	function apply() {
		const limits = { ...shown };
		if (!lifting) {
			saveMutation.mutate(limits);
			return;
		}
		openConfirmDialog({
			title: m.resources_restart_title(),
			message: m.resources_restart_message({ name }),
			confirm: { label: m.apply(), destructive: false, action: () => saveMutation.mutate(limits) }
		});
	}
</script>

<div class="flex flex-col gap-5">
	{#if resourcesQuery.isError}
		<p class="text-sm text-destructive">{extractApiErrorMessage(resourcesQuery.error)}</p>
	{:else if !current}
		<Skeleton class="h-40 w-full" />
	{:else}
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
			{#if javaTooTight && javaHeapMb && javaRoomMb}
				<p class="text-xs text-warning">{m.resources_java_hint({ heap: size(javaHeapMb), recommended: size(javaRoomMb) })}</p>
			{/if}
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

		<p class="text-xs text-muted-foreground">
			{ownerNote}
			{#if changed && !lifting}{m.resources_live_hint()}{/if}
		</p>
		{#if blocked}
			<p class="text-xs text-warning">{m.resources_external_lift()}</p>
		{/if}

		<div class="flex justify-end gap-2">
			{#if changed}
				<Button variant="ghost" onclick={() => (draft = null)} disabled={saveMutation.isPending}>{m.common_cancel()}</Button>
			{/if}
			<Button onclick={apply} disabled={!changed || blocked || saveMutation.isPending}>
				{#if saveMutation.isPending}<Spinner />{/if}
				{m.apply()}
			</Button>
		</div>
	{/if}
</div>

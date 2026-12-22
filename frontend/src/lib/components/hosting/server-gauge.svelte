<script lang="ts">
	import { m } from '#lib/paraglide/messages.js';
	import type { HostingOverview } from '#lib/types/hosting.js';

	import { NANO_PER_CPU, cpu, memory, spaceColor } from './amounts.js';

	let { overview }: { overview: HostingOverview } = $props();

	type Part = { key: string; label: string; color: string; cpuNano: number; memoryBytes: number };

	const parts = $derived<Part[]>([
		{
			key: 'system',
			label: m.spaces_system(),
			color: 'bg-muted-foreground/45',
			cpuNano: overview.systemCpuNano,
			memoryBytes: overview.systemMemoryBytes
		},
		{
			key: 'others',
			label: m.spaces_others(),
			color: 'bg-muted-foreground/20',
			cpuNano: overview.othersCpuNano,
			memoryBytes: overview.othersMemoryBytes
		},
		...overview.spaces.map((space, index) => ({
			key: space.id,
			label: space.name,
			color: spaceColor(index),
			cpuNano: space.cpuNano,
			memoryBytes: space.memoryBytes
		}))
	]);
	const totalCpu = $derived(overview.cpuCount * NANO_PER_CPU);

	const rows = $derived([
		{
			key: 'memory',
			label: m.resources_memory(),
			total: overview.memoryTotalBytes,
			free: memory(overview.freeMemoryBytes),
			value: (part: Part) => part.memoryBytes
		},
		{
			key: 'cpu',
			label: m.resources_cpu(),
			total: totalCpu,
			free: cpu(overview.freeCpuNano),
			value: (part: Part) => part.cpuNano
		}
	]);

	const percent = (value: number, total: number) => (total > 0 ? Math.min(100, (value / total) * 100) : 0);
</script>

<section class="flex flex-col gap-4 rounded-2xl border bg-card p-4 sm:p-5" aria-label={m.spaces_server()}>
	<div class="flex flex-wrap items-baseline justify-between gap-x-4 gap-y-1">
		<h2 class="font-medium">{m.spaces_server()}</h2>
		<span class="text-sm text-muted-foreground tabular-nums">
			{memory(overview.memoryTotalBytes)} · {cpu(totalCpu)}
		</span>
	</div>

	{#each rows as row (row.key)}
		<div class="flex flex-col gap-1.5">
			<div class="flex items-baseline justify-between gap-2 text-sm">
				<span class="font-medium">{row.label}</span>
				<span class="text-muted-foreground tabular-nums">{m.spaces_free_left({ value: row.free })}</span>
			</div>
			<div class="flex h-3 w-full gap-px overflow-hidden rounded-full bg-muted" role="presentation">
				{#each parts as part (part.key)}
					{#if row.value(part) > 0}
						<span
							class="h-full w-(--part) min-w-1 transition-all duration-500 {part.color}"
							style:--part="{percent(row.value(part), row.total)}%"
							title="{part.label} · {row.key === 'memory' ? memory(part.memoryBytes) : cpu(part.cpuNano)}"
						></span>
					{/if}
				{/each}
			</div>
		</div>
	{/each}

	<ul class="flex flex-wrap gap-x-5 gap-y-2 text-xs text-muted-foreground">
		{#each parts.filter((part) => part.cpuNano > 0 || part.memoryBytes > 0) as part (part.key)}
			<li class="flex items-center gap-1.5">
				<span class="size-2.5 shrink-0 rounded-full {part.color}"></span>
				<span class="font-medium text-foreground">{part.label}</span>
				<span class="tabular-nums">{m.spaces_app_part({ memory: memory(part.memoryBytes), cpu: cpu(part.cpuNano) })}</span>
			</li>
		{/each}
		<li class="flex items-center gap-1.5">
			<span class="size-2.5 shrink-0 rounded-full border bg-muted"></span>
			<span class="font-medium text-foreground">{m.spaces_free()}</span>
			<span class="tabular-nums">
				{m.spaces_app_part({ memory: memory(overview.freeMemoryBytes), cpu: cpu(overview.freeCpuNano) })}
			</span>
		</li>
	</ul>

	{#if overview.estimatedMemoryBytes > 0 || overview.estimatedCpuNano > 0}
		<p class="text-xs text-muted-foreground">{m.spaces_estimated_note()}</p>
	{/if}
</section>

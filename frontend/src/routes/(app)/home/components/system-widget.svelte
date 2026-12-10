<script lang="ts">
	import { onMount } from 'svelte';

	import { Progress } from '#lib/components/ui/progress/index.js';
	import { CpuIcon, DiskIcon, MemoryIcon } from '#lib/icons/index.js';
	import { m } from '#lib/paraglide/messages.js';
	import { LOCAL_DOCKER_ENVIRONMENT_ID } from '#lib/stores/environment.store.svelte.js';
	import type { SystemStats } from '#lib/types/system.js';
	import { bytes } from '#lib/utils/formatting.js';
	import { createStatsWebSocket } from '#lib/utils/ws.js';

	let stats = $state<SystemStats | null>(null);
	let failed = $state(false);

	onMount(() => {
		const socket = createStatsWebSocket({
			getEnvId: () => LOCAL_DOCKER_ENVIRONMENT_ID,
			onMessage: (data) => {
				stats = data;
				failed = false;
			},
			onError: () => (failed = stats === null)
		});
		void socket.connect();
		const deadline = setTimeout(() => (failed = stats === null), 10_000);
		return () => {
			clearTimeout(deadline);
			socket.close();
		};
	});

	const percent = (used?: number, total?: number) => (used && total ? Math.min(100, (used / total) * 100) : 0);
	const size = (value?: number) => (value ? bytes.format(value, { decimalPlaces: 1 }) : '—');

	const rows = $derived(
		stats
			? [
					{ icon: CpuIcon, label: m.home_cpu(), value: stats.cpuUsage, detail: `${Math.round(stats.cpuUsage)} %` },
					{
						icon: MemoryIcon,
						label: m.home_memory(),
						value: percent(stats.memoryUsage, stats.memoryTotal),
						detail: `${size(stats.memoryUsage)} / ${size(stats.memoryTotal)}`
					},
					...(stats.diskTotal
						? [
								{
									icon: DiskIcon,
									label: m.home_disk(),
									value: percent(stats.diskUsage, stats.diskTotal),
									detail: `${size(stats.diskUsage)} / ${size(stats.diskTotal)}`
								}
							]
						: [])
				]
			: []
	);
</script>

{#if stats}
	<div class="flex h-full flex-col justify-center gap-3">
		{#each rows as row (row.label)}
			<div class="flex flex-col gap-1">
				<div class="flex items-center justify-between gap-2 text-xs">
					<span class="flex items-center gap-1.5 font-medium"><row.icon class="size-3.5 text-primary" />{row.label}</span>
					<span class="text-muted-foreground tabular-nums">{row.detail}</span>
				</div>
				<Progress
					value={row.value}
					max={100}
					class="h-1.5"
					tone={row.value > 90 ? 'destructive' : row.value > 75 ? 'warning' : 'default'}
				/>
			</div>
		{/each}
	</div>
{:else if failed}
	<div class="flex h-full items-center text-sm text-muted-foreground">{m.home_system_unavailable()}</div>
{:else}
	<div class="h-full animate-pulse rounded-lg bg-muted/30"></div>
{/if}

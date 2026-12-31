<script lang="ts">
	import { resolve } from '$app/paths';
	import { page } from '$app/state';
	import { onMount } from 'svelte';

	import { Progress } from '#lib/components/ui/progress/index.js';
	import { CpuIcon, DiskIcon, GpuIcon, MemoryIcon } from '#lib/icons/index.js';
	import { m } from '#lib/paraglide/messages.js';
	import { LOCAL_DOCKER_ENVIRONMENT_ID } from '#lib/stores/environment.store.svelte.js';
	import userStore from '#lib/stores/user-store.svelte.js';
	import type { SystemStats } from '#lib/types/system.js';
	import { canReachAccessSurfaceUrl } from '#lib/utils/auth.js';
	import { bytes } from '#lib/utils/formatting.js';
	import { createStatsWebSocket } from '#lib/utils/ws.js';

	const usagePage = resolve('/(app)/projects/usage');
	const canSeeUsage = $derived(canReachAccessSurfaceUrl(page.data['permissionsManifest'], usagePage, userStore.current));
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

	// Temperatures sit next to what they measure: hot from 80 °C, too hot from 90 °C.
	const heat = (celsius: number) =>
		celsius >= 90 ? 'text-destructive' : celsius >= 80 ? 'text-warning' : 'text-muted-foreground';

	type Row = { icon: typeof CpuIcon; label: string; value: number; detail: string; temperature?: number };

	const gpuRows = $derived(
		(stats?.gpus ?? [])
			.filter((gpu) => gpu.memoryTotal > 0 || gpu.temperature !== undefined)
			.map((gpu): Row => ({
				icon: GpuIcon,
				label: stats && stats.gpus && stats.gpus.length > 1 ? `${m.home_gpu()} ${gpu.index + 1}` : m.home_gpu(),
				value: gpu.memoryTotal > 0 ? percent(gpu.memoryUsed, gpu.memoryTotal) : (gpu.temperature ?? 0),
				detail: gpu.memoryTotal > 0 ? `${size(gpu.memoryUsed)} / ${size(gpu.memoryTotal)}` : '',
				temperature: gpu.temperature
			}))
	);

	const rows = $derived<Row[]>(
		stats
			? [
					{
						icon: CpuIcon,
						label: m.home_cpu(),
						value: stats.cpuUsage,
						detail: `${Math.round(stats.cpuUsage)} %`,
						temperature: stats.cpuTemperature
					},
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
						: []),
					...gpuRows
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
					<span class="text-muted-foreground tabular-nums">
						{row.detail}{#if row.temperature !== undefined}
							{row.detail ? ' · ' : ''}<span class={heat(row.temperature)} title={m.home_temperature()}
								>{Math.round(row.temperature)} °C</span
							>
						{/if}
					</span>
				</div>
				<Progress
					value={row.value}
					max={100}
					class="h-1.5"
					tone={row.value > 90 ? 'destructive' : row.value > 75 ? 'warning' : 'default'}
				/>
			</div>
		{/each}
		{#if canSeeUsage}
			<a href={usagePage} class="self-start text-xs font-medium text-primary-text hover:underline">{m.usage_see()}</a>
		{/if}
	</div>
{:else if failed}
	<div class="flex h-full items-center text-sm text-muted-foreground">{m.home_system_unavailable()}</div>
{:else}
	<div class="h-full animate-pulse rounded-lg bg-muted/30"></div>
{/if}

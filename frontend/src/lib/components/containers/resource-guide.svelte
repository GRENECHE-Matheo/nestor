<script lang="ts">
	import Nestor from '#lib/components/nestor/nestor.svelte';
	import { Button } from '#lib/components/ui/button/index.js';
	import { ZapIcon } from '#lib/icons/index.js';
	import { m } from '#lib/paraglide/messages.js';
	import type { ContainerResourceLimits, ContainerResources, ContainerStatsHistorySample } from '#lib/types/container.js';
	import { bytes } from '#lib/utils/formatting.js';
	import { createContainerStatsWebSocket } from '#lib/utils/ws.js';

	import { SAMPLE_COUNT, suggestLimits } from './resource-advice.js';

	let {
		environmentId,
		current,
		running,
		javaRoomMb,
		simple,
		onChoose,
		shown,
		analyzing = $bindable(false),
		changed
	}: {
		environmentId: string;
		current: ContainerResources;
		running: boolean;
		javaRoomMb: number | null;
		simple: boolean;
		onChoose: (limits: ContainerResourceLimits) => void;
		changed: boolean;
		shown: ContainerResourceLimits;
		analyzing?: boolean;
	} = $props();

	let failed = $state(false);
	let count = $state(0);
	let suggestion = $state<(ContainerResourceLimits & { peakCpu: number; peakMemory: number }) | null>(null);
	const showingAdvice = $derived(suggestion && suggestion.cpus === shown.cpus && suggestion.memoryMb === shown.memoryMb);
	const profiles = $derived([
		{ label: m.background_task(), cpus: current.hostCpus / 4 },
		{ label: m.shared_use(), cpus: current.hostCpus / 2 },
		{ label: m.full_speed(), cpus: 0 }
	]);

	$effect(() => {
		if (!analyzing) return;
		const host = current;
		const room = javaRoomMb;
		const env = environmentId;
		if (!running) {
			analyzing = false;
			failed = true;
			return;
		}
		const samples: ContainerStatsHistorySample[] = [];
		let active = true;
		let lastRead = '';
		count = 0;
		function fail() {
			if (!active) return;
			failed = true;
			analyzing = false;
		}
		const stream = createContainerStatsWebSocket({
			getEnvId: () => env,
			containerId: host.containerId,
			shouldReconnect: () => false,
			onClose: fail,
			onError: fail,
			onMessage(data) {
				if (!active) return;
				if (data.removed) return fail();
				if (!data.currentHistorySample || !data.read || data.read === lastRead) return;
				lastRead = data.read;
				samples.push(data.currentHistorySample);
				count = samples.length;
				if (samples.length < SAMPLE_COUNT) return;
				const limits = suggestLimits(host, samples, room);
				if (!limits) return fail();
				analyzing = false;
				suggestion = {
					...limits,
					peakCpu: Math.max(...samples.map((sample) => sample.cpuTenths)) / 1000,
					peakMemory: Math.max(...samples.map((sample) => sample.memoryUsageBytes))
				};
				if (limits.cpus !== host.cpus || limits.memoryMb !== host.memoryMb) onChoose(limits);
			}
		});
		const timeout = setTimeout(fail, 40_000);
		void stream.connect();
		return () => {
			active = false;
			clearTimeout(timeout);
			stream.close();
		};
	});
</script>

<div class="flex flex-col gap-3">
	{#if simple && current.hostCpus > 0}
		<p class="text-sm">{m.processor_share()}</p>
		<div class="grid grid-cols-3 gap-1.5">
			{#each profiles as profile (profile.cpus)}
				<button
					type="button"
					class="rounded-xl border bg-card px-1 py-2 text-xs font-medium hover:border-primary/60 disabled:opacity-50 aria-pressed:border-primary aria-pressed:bg-primary/10"
					disabled={analyzing}
					aria-pressed={shown.cpus === profile.cpus}
					onclick={() => {
						suggestion = null;
						failed = false;
						onChoose({ memoryMb: current.memoryMb, cpus: profile.cpus });
					}}
				>
					{profile.label}
					<span class="mt-1 block text-muted-foreground"
						>{Math.round(((profile.cpus || current.hostCpus) / current.hostCpus) * 100)} %</span
					>
				</button>
			{/each}
		</div>
	{/if}
	{#if running}
		<div class="flex items-start gap-3 rounded-xl border border-primary/20 bg-primary/5 p-3">
			<Nestor size={50} pose={analyzing ? 'work' : 'idle'} class="shrink-0" />
			<div class="flex min-w-0 flex-col items-start gap-2 text-xs leading-relaxed">
				{#if analyzing}
					<p role="status">{m.observing_load({ count, total: SAMPLE_COUNT })}</p>
					<progress class="w-full accent-primary" value={count} max={SAMPLE_COUNT}></progress>
					<Button size="sm" variant="outline" onclick={() => (analyzing = false)}>{m.common_cancel()}</Button>
				{:else}
					{#if failed}
						<p role="alert">{m.cannot_analyze()}</p>
					{:else if showingAdvice && suggestion}
						<p class="font-medium">
							{m.measured_peaks({
								cpu: suggestion.peakCpu.toLocaleString(undefined, { style: 'percent', maximumFractionDigits: 1 }),
								memory: bytes.format(suggestion.peakMemory) ?? m.common_unknown()
							})}
						</p>
						<p role="status">{changed ? m.short_forecast() : m.keep_limits()}</p>
					{:else}
						<p>{changed ? m.confirm_profile() : m.local_advice()}</p>
					{/if}
					{#if !changed}
						<Button
							size="sm"
							variant="outline"
							onclick={() => {
								suggestion = null;
								failed = false;
								analyzing = true;
							}}
						>
							<ZapIcon class="size-4 text-primary" />{m.optimize_with_nestor()}
						</Button>
					{/if}
				{/if}
			</div>
		</div>
	{/if}
</div>

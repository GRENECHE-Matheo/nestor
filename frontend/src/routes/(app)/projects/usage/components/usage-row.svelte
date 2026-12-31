<script lang="ts">
	import { resolve } from '$app/paths';

	import AppIcon from '#lib/components/app-icon.svelte';
	import UsageChart from '#lib/components/hosting/usage-chart.svelte';
	import { Button } from '#lib/components/ui/button/index.js';
	import { ArrowDownIcon } from '#lib/icons/index.js';
	import { m } from '#lib/paraglide/messages.js';

	interface Props {
		name: string;
		icon?: string;
		group?: string;
		now: number;
		/** What the longest bar stands for. */
		largest: number;
		running: boolean;
		points: { at: number; value: number }[];
		stepSeconds: number;
		days: number;
		format: (value: number) => string;
		open: boolean;
		onToggle: () => void;
	}

	let { name, icon, group, now, largest, running, points, stepSeconds, days, format, open, onToggle }: Props = $props();

	const id = $props.id();
	const peak = $derived(Math.max(0, ...points.map((point) => point.value)));
	const average = $derived(points.reduce((total, point) => total + point.value, 0) / Math.max(points.length, 1));
</script>

{#snippet bar(size: string)}
	<span class={size}>
		<span class="block h-full w-(--part) min-w-1 rounded-r-sm bg-primary" style:--part="{(now / largest) * 100}%"></span>
	</span>
{/snippet}

<button
	type="button"
	class="flex w-full items-center gap-3 p-3 text-left transition-colors hover:bg-accent/40 focus-visible:bg-accent/40 focus-visible:outline-none sm:px-4 {running
		? ''
		: 'text-muted-foreground'}"
	aria-expanded={open}
	aria-controls="{id}-history"
	onclick={onToggle}
>
	<AppIcon {name} {icon} class="size-10 shrink-0 text-lg {running ? '' : 'opacity-50'}" />
	<span class="flex min-w-0 flex-1 flex-col">
		<span class="truncate font-medium">{name}</span>
		{#if group}<span class="truncate text-xs text-muted-foreground">{group}</span>{/if}
		{#if running}{@render bar('mt-1.5 h-1.5 sm:hidden')}{/if}
	</span>
	{#if running}{@render bar('hidden h-2 w-2/5 sm:block')}{/if}
	<span class="shrink-0 text-right tabular-nums {running ? 'w-20 font-semibold' : 'text-sm'}">
		{running ? format(now) : m.home_status_stopped()}
	</span>
	<ArrowDownIcon class="size-4 shrink-0 text-muted-foreground transition-transform {open ? 'rotate-180' : ''}" />
</button>

{#if open}
	<div id="{id}-history" class="flex flex-col gap-4 px-3 pt-2 pb-4 sm:px-4">
		{#if points.length > 1}
			<UsageChart {points} {stepSeconds} {days} max={peak * 1.15} {format} label={name} />
			<div class="flex flex-wrap items-center justify-between gap-3 text-sm text-muted-foreground">
				<span class="tabular-nums">{m.usage_average_peak({ average: format(average), peak: format(peak) })}</span>
				{#if group}
					<Button size="sm" variant="outline" href={resolve('/(app)/projects/spaces')}>{m.usage_change_share()}</Button>
				{/if}
			</div>
		{:else}
			<p class="py-4 text-center text-sm text-muted-foreground">{m.usage_filling()}</p>
		{/if}
	</div>
{/if}

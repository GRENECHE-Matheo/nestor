<script lang="ts">
	import { formatDate, formatDateTimeShort, formatTime } from '#lib/utils/formatting.js';

	interface Props {
		/** Averages over consecutive steps; a missing one breaks the line. */
		points: { at: number; value: number }[];
		stepSeconds: number;
		days: number;
		/** What the top of the chart stands for. */
		max: number;
		format: (value: number) => string;
		label: string;
		height?: number;
	}

	let { points, stepSeconds, days, max, format, label, height = 140 }: Props = $props();

	const PAD_TOP = 8;
	const PAD_BOTTOM = 22;
	const HOUR = 3600;

	let width = $state(0);
	let chosen = $state<number | null>(null);
	let tooltipWidth = $state(0);

	const last = $derived((points.at(-1)?.at ?? 0) + stepSeconds);
	const first = $derived(last - days * 24 * HOUR);
	const top = $derived(Math.max(max, 1));
	// A step is drawn at its middle.
	const x = (at: number) => ((at + stepSeconds / 2 - first) / (last - first)) * width;
	const y = (value: number) => PAD_TOP + (1 - Math.min(value / top, 1)) * (height - PAD_TOP - PAD_BOTTOM);

	const segments = $derived.by(() => {
		const result: (typeof points)[] = [];
		for (const point of points) {
			const segment = result.at(-1);
			if (segment && point.at - segment.at(-1)!.at <= stepSeconds) segment.push(point);
			else result.push([point]);
		}
		return result;
	});
	const line = (segment: typeof points) => `M${segment.map((point) => `${x(point.at)},${y(point.value)}`).join('L')}`;
	const area = (segment: typeof points) => `${line(segment)}L${x(segment.at(-1)!.at)},${y(0)}L${x(segment[0]!.at)},${y(0)}Z`;

	// Round hours of the day, or each midnight of the week, in the reader's own time.
	const ticks = $derived.by(() => {
		if (width === 0 || points.length === 0) return [];
		const zone = Temporal.Now.timeZoneId();
		const every = width < 360 ? 2 : 1;
		const result: { at: number; text: string }[] = [];
		let moment = Temporal.Instant.fromEpochMilliseconds(first * 1000)
			.toZonedDateTimeISO(zone)
			.startOfDay();
		for (let index = 0; moment.epochMilliseconds / 1000 < last; index++) {
			const at = moment.epochMilliseconds / 1000;
			const position = ((at - first) / (last - first)) * width;
			const instant = moment.toInstant().toString();
			if (position > 20 && position < width - 20 && (days === 1 || index % every === 0)) {
				result.push({
					at,
					text: days === 1 ? formatTime(instant, { includeSeconds: false }) : formatDate(instant, { dateStyle: 'month-day' })
				});
			}
			moment = days === 1 ? moment.add({ hours: 6 }) : moment.add({ days: 1 });
		}
		return result;
	});

	const latest = $derived(points.at(-1));
	const hovered = $derived(chosen === null ? undefined : points.at(chosen));
	const marked = $derived(hovered ?? latest);

	function onPointerMove(event: PointerEvent) {
		if (points.length === 0 || width === 0) return;
		const left = (event.currentTarget as Element).getBoundingClientRect().left;
		const at = first + ((event.clientX - left) / width) * (last - first) - stepSeconds / 2;
		let nearest = 0;
		points.forEach((point, index) => {
			if (Math.abs(point.at - at) < Math.abs(points[nearest]!.at - at)) nearest = index;
		});
		chosen = nearest;
	}

	function onKeyDown(event: KeyboardEvent) {
		const moves: Record<string, number> = { ArrowLeft: -1, ArrowRight: 1, Home: -points.length, End: points.length };
		const move = moves[event.key];
		if (move === undefined || points.length === 0) return;
		event.preventDefault();
		chosen = Math.min(points.length - 1, Math.max(0, (chosen ?? points.length - 1) + move));
	}
</script>

<div class="relative h-(--chart-height) w-full" bind:clientWidth={width} style:--chart-height="{height}px">
	{#if width > 0}
		<svg {width} {height} aria-hidden="true" class="overflow-visible">
			{#each [1, 0.5, 0] as part (part)}
				<line
					x1="0"
					x2={width}
					y1={y(top * part)}
					y2={y(top * part)}
					stroke="currentColor"
					stroke-width="1"
					class="text-border/70"
				/>
				{#if part > 0}
					<text x="0" y={y(top * part)} dy="1.2em" class="fill-muted-foreground text-3xs tabular-nums">{format(top * part)}</text>
				{/if}
			{/each}
			{#each ticks as tick (tick.at)}
				<text
					x={((tick.at - first) / (last - first)) * width}
					y={height - 6}
					text-anchor="middle"
					class="fill-muted-foreground text-3xs"
				>
					{tick.text}
				</text>
			{/each}
			{#each segments as segment (segment[0]!.at)}
				{#if segment.length > 1}
					<path d={area(segment)} fill="currentColor" class="text-primary/10" />
					<path
						d={line(segment)}
						fill="none"
						stroke="currentColor"
						stroke-width="2"
						stroke-linecap="round"
						stroke-linejoin="round"
						class="text-primary"
					/>
				{:else}
					<circle cx={x(segment[0]!.at)} cy={y(segment[0]!.value)} r="2.5" class="fill-primary" />
				{/if}
			{/each}
			{#if hovered}
				<line
					x1={x(hovered.at)}
					x2={x(hovered.at)}
					y1={PAD_TOP}
					y2={y(0)}
					stroke="currentColor"
					stroke-width="1"
					class="text-muted-foreground/50"
				/>
			{/if}
			{#if marked}
				<circle cx={x(marked.at)} cy={y(marked.value)} r="4" class="fill-primary stroke-card" stroke-width="2" />
			{/if}
		</svg>
		<div
			class="absolute inset-0 touch-pan-y rounded-md outline-none focus-visible:ring-2 focus-visible:ring-ring"
			role="slider"
			tabindex="0"
			aria-label={label}
			aria-valuemin={0}
			aria-valuemax={Math.max(points.length - 1, 0)}
			aria-valuenow={chosen ?? Math.max(points.length - 1, 0)}
			aria-valuetext={marked
				? `${formatDateTimeShort(new Date(marked.at * 1000).toISOString())} : ${format(marked.value)}`
				: undefined}
			onpointermove={onPointerMove}
			onpointerdown={onPointerMove}
			onpointerleave={() => (chosen = null)}
			onkeydown={onKeyDown}
			onblur={() => (chosen = null)}
		></div>
		{#if hovered}
			<div
				class="pointer-events-none absolute top-0 left-(--tooltip-x) -translate-x-1/2 -translate-y-full rounded-md border border-border/60 bg-popover px-2 py-1 text-xs whitespace-nowrap shadow-sm"
				bind:offsetWidth={tooltipWidth}
				style:--tooltip-x="{Math.min(Math.max(x(hovered.at), tooltipWidth / 2), width - tooltipWidth / 2)}px"
			>
				<span class="font-semibold tabular-nums">{format(hovered.value)}</span>
				<span class="ml-1.5 text-muted-foreground">{formatDateTimeShort(new Date(hovered.at * 1000).toISOString())}</span>
			</div>
		{/if}
	{/if}
</div>

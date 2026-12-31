<script lang="ts">
	import { resolve } from '$app/paths';
	import { createQuery, keepPreviousData } from '@tanstack/svelte-query';

	import { memory } from '#lib/components/hosting/amounts.js';
	import { alertHint, alertText } from '#lib/components/hosting/usage-alerts.js';
	import UsageChart from '#lib/components/hosting/usage-chart.svelte';
	import Nestor from '#lib/components/nestor/nestor.svelte';
	import SegmentToggle from '#lib/components/segment-toggle.svelte';
	import { Button } from '#lib/components/ui/button/index.js';
	import { Progress } from '#lib/components/ui/progress/index.js';
	import { Skeleton } from '#lib/components/ui/skeleton/index.js';
	import { useAppFaces } from '#lib/hooks/use-app-faces.svelte.js';
	import { AlertIcon } from '#lib/icons/index.js';
	import { m } from '#lib/paraglide/messages.js';
	import { usageQuery } from '#lib/query/hosting.js';
	import { LOCAL_DOCKER_ENVIRONMENT_ID } from '#lib/stores/environment.store.svelte.js';
	import type { Usage, UsageAlert, UsagePoint } from '#lib/types/usage.js';
	import { extractApiErrorMessage } from '#lib/utils/api.js';
	import { formatRelativeTime, instantEpochMilliseconds } from '#lib/utils/formatting.js';

	import UsageRow from './components/usage-row.svelte';

	type Measure = 'memory' | 'cpu';

	/** Nestor measures every two minutes: past this, something keeps it from doing so. */
	const STALE_AFTER = 10 * 60_000;

	let period = $state<'day' | 'week'>('day');
	let measure = $state<Measure>('memory');
	let opened = $state<string>();

	const query = createQuery(() => ({
		...usageQuery(LOCAL_DOCKER_ENVIRONMENT_ID, period),
		placeholderData: keepPreviousData
	}));
	const usage = $derived(query.data);
	const faces = useAppFaces(LOCAL_DOCKER_ENVIRONMENT_ID);
	const face = (app: { projectId?: string; name?: string }) =>
		faces.of({ projectId: app.projectId ?? '', projectName: app.name ?? '' });

	const days = $derived(period === 'week' && !query.isPlaceholderData ? 7 : 1);
	const stale = $derived(
		!!usage?.measuredAt && query.dataUpdatedAt - (instantEpochMilliseconds(usage.measuredAt) ?? 0) > STALE_AFTER
	);

	const share = (value: number, total: number) =>
		new Intl.NumberFormat(undefined, { style: 'percent', maximumFractionDigits: value * 10 < total ? 1 : 0 }).format(
			total > 0 ? value / total : 0
		);
	function formatter(current: Usage, kind: Measure) {
		return kind === 'memory' ? memory : (value: number) => share(value, current.cpuTotalNano);
	}
	const amount = (point: Pick<UsagePoint, 'cpuNano' | 'memoryBytes'>, kind: Measure) =>
		kind === 'memory' ? point.memoryBytes : point.cpuNano;
	const plotted = (points: UsagePoint[], kind: Measure) => points.map((point) => ({ at: point.at, value: amount(point, kind) }));

	const server = $derived(
		usage && [
			{
				kind: 'memory' as const,
				title: m.home_memory(),
				now: m.usage_of({ used: memory(usage.memoryBytes), total: memory(usage.memoryTotalBytes) }),
				max: usage.memoryTotalBytes
			},
			{ kind: 'cpu' as const, title: m.home_cpu(), now: share(usage.cpuNano, usage.cpuTotalNano), max: usage.cpuTotalNano }
		]
	);
	const apps = $derived(
		(usage?.apps ?? [])
			.map((app) => ({ app, face: face(app), now: amount(app, measure) }))
			.toSorted((one, other) => Number(other.app.running) - Number(one.app.running) || other.now - one.now)
	);
	const rest = $derived(usage ? Math.max(0, amount(usage, measure) - apps.reduce((total, app) => total + app.now, 0)) : 0);
	const largest = $derived(Math.max(rest, ...apps.map((app) => app.now), 1));

	// The app's share can be changed when it is in a group; room can be made on the disk by removing images.
	function action(alert: UsageAlert) {
		if (alert.code === 'disk-full') return { href: resolve('/(app)/images'), text: m.usage_make_room() };
		const grouped = usage?.apps.some((app) => app.projectId === alert.projectId && app.space);
		if (grouped && (alert.code === 'app-memory' || alert.code === 'app-cpu')) {
			return { href: resolve('/(app)/projects/spaces'), text: m.usage_give_more() };
		}
		return undefined;
	}
</script>

<div class="mx-auto flex w-full max-w-5xl flex-col gap-6 mobile-layout:gap-4">
	<header class="flex flex-wrap items-end justify-between gap-3">
		<div>
			<h1 class="text-2xl font-semibold tracking-tight md:text-3xl mobile-layout:hidden">{m.usage_title()}</h1>
			<p class="mt-1 max-w-2xl text-sm text-muted-foreground">{m.usage_subtitle()}</p>
		</div>
		<SegmentToggle
			label={m.usage_period()}
			options={[
				{ value: 'day', label: m.usage_day() },
				{ value: 'week', label: m.usage_week() }
			]}
			current={period}
			onSelect={(value) => (period = value === 'week' ? 'week' : 'day')}
		/>
	</header>

	{#if query.isPending}
		<Skeleton class="h-72 w-full" />
		<Skeleton class="h-64 w-full" />
	{:else if !usage}
		<div class="flex flex-col items-center gap-3 rounded-2xl border p-8 text-center" role="alert">
			<Nestor pose="oops" size={96} />
			<p class="font-medium">{m.usage_unavailable()}</p>
			<p class="text-sm text-muted-foreground">{extractApiErrorMessage(query.error)}</p>
			<Button variant="outline" onclick={() => query.refetch()}>{m.common_retry()}</Button>
		</div>
	{:else if !usage.measuredAt}
		<div class="flex flex-col items-center gap-3 rounded-2xl border border-dashed p-8 text-center">
			<Nestor pose="work" size={96} />
			<p class="font-medium">{m.usage_first()}</p>
		</div>
	{:else}
		{#if usage.alerts.length > 0}
			<ul class="grid gap-3">
				{#each usage.alerts as alert (`${alert.code}-${alert.projectId ?? ''}`)}
					{@const next = action(alert)}
					{@const name = alert.name ? face(alert).name : ''}
					<li class="flex flex-wrap items-center gap-3 rounded-xl border border-warning/40 bg-warning/5 p-3 text-sm">
						<AlertIcon class="size-5 shrink-0 text-warning" />
						<div class="min-w-48 flex-1">
							<p class="font-medium">{alertText(alert, name)}</p>
							<p class="text-muted-foreground">{alertHint(alert, name)}</p>
						</div>
						{#if next}<Button size="sm" variant="outline" href={next.href}>{next.text}</Button>{/if}
					</li>
				{/each}
			</ul>
		{/if}

		<section
			class="flex flex-col gap-5 rounded-2xl border bg-card p-4 transition-opacity sm:p-5 {query.isPlaceholderData
				? 'opacity-60'
				: ''}"
			aria-labelledby="usage-server"
		>
			<div class="flex flex-wrap items-baseline justify-between gap-x-4 gap-y-1">
				<h2 id="usage-server" class="font-medium">{m.spaces_server()}</h2>
				{#if usage.measuredAt}
					<span class="text-xs {stale ? 'text-warning' : 'text-muted-foreground'}">
						{stale
							? m.usage_stale({ when: formatRelativeTime(usage.measuredAt) })
							: m.usage_measured({ when: formatRelativeTime(usage.measuredAt) })}
					</span>
				{/if}
			</div>
			<div class="grid gap-6 md:grid-cols-2">
				{#each server ?? [] as part (part.kind)}
					<div class="flex min-w-0 flex-col gap-7">
						<div class="flex items-baseline justify-between gap-2">
							<h3 class="text-sm text-muted-foreground">{part.title}</h3>
							{#if usage.measuredAt}<span class="font-semibold tabular-nums">{part.now}</span>{/if}
						</div>
						{#if usage.server.length > 1}
							<UsageChart
								points={plotted(usage.server, part.kind)}
								stepSeconds={usage.stepSeconds}
								{days}
								max={part.max}
								format={formatter(usage, part.kind)}
								label={part.title}
							/>
						{:else}
							<p
								class="flex h-35 items-center justify-center rounded-xl border border-dashed px-4 text-center text-sm text-muted-foreground"
							>
								{m.usage_filling()}
							</p>
						{/if}
					</div>
				{/each}
			</div>
			{#if usage.diskTotalBytes > 0}
				{@const full = ((usage.diskTotalBytes - usage.diskFreeBytes) / usage.diskTotalBytes) * 100}
				<div class="flex flex-col gap-2">
					<div class="flex items-baseline justify-between gap-2">
						<h3 class="text-sm text-muted-foreground">{m.home_disk()}</h3>
						<span class="font-semibold tabular-nums">
							{m.usage_free({ free: memory(usage.diskFreeBytes), total: memory(usage.diskTotalBytes) })}
						</span>
					</div>
					<Progress
						value={full}
						max={100}
						class="h-2"
						tone={usage.alerts.some((alert) => alert.code === 'disk-full') ? 'warning' : 'default'}
					/>
				</div>
			{/if}
		</section>

		<section class="flex flex-col gap-3" aria-labelledby="usage-apps">
			<div class="flex flex-wrap items-center justify-between gap-3">
				<h2 id="usage-apps" class="text-lg font-semibold">{m.usage_apps()}</h2>
				<SegmentToggle
					label={m.usage_apps()}
					options={[
						{ value: 'memory', label: m.home_memory() },
						{ value: 'cpu', label: m.home_cpu() }
					]}
					current={measure}
					onSelect={(value) => (measure = value === 'cpu' ? 'cpu' : 'memory')}
				/>
			</div>
			<ul
				class="divide-y overflow-hidden rounded-2xl border bg-card transition-opacity mobile-layout:rounded-3xl {query.isPlaceholderData
					? 'opacity-60'
					: ''}"
			>
				{#each apps as { app, face, now } (app.projectId)}
					<li>
						<UsageRow
							name={face.name}
							icon={face.icon}
							group={app.space}
							{now}
							{largest}
							running={app.running}
							points={plotted(app.points, measure)}
							stepSeconds={usage.stepSeconds}
							{days}
							format={formatter(usage, measure)}
							open={opened === app.projectId}
							onToggle={() => (opened = opened === app.projectId ? undefined : app.projectId)}
						/>
					</li>
				{/each}
				<li class="flex items-center gap-3 p-3 text-sm text-muted-foreground sm:px-4">
					<span class="w-10 shrink-0"></span>
					<span class="min-w-0 flex-1">{m.usage_rest()}</span>
					<span class="hidden h-2 w-2/5 sm:block">
						<span
							class="block h-full w-(--part) min-w-1 rounded-r-sm bg-muted-foreground/40"
							style:--part="{(rest / largest) * 100}%"
						></span>
					</span>
					<span class="w-20 shrink-0 text-right tabular-nums">{formatter(usage, measure)(rest)}</span>
					<span class="w-4 shrink-0"></span>
				</li>
			</ul>
		</section>
	{/if}
</div>

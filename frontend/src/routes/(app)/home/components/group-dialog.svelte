<script lang="ts">
	import { createQuery } from '@tanstack/svelte-query';
	import { untrack } from 'svelte';
	import { SvelteSet } from 'svelte/reactivity';

	import AppIcon from '#lib/components/app-icon.svelte';
	import {
		MIB,
		NANO_PER_CPU_HUNDREDTH as HUNDREDTH,
		cpu,
		memory,
		memoryNeeded,
		roomFor
	} from '#lib/components/hosting/amounts.js';
	import { refusalText } from '#lib/components/hosting/reasons.js';
	import TrialDaysSelect from '#lib/components/trial/trial-days-select.svelte';
	import { Button } from '#lib/components/ui/button/index.js';
	import { Input } from '#lib/components/ui/input/index.js';
	import { Label } from '#lib/components/ui/label/index.js';
	import * as ResponsiveDialog from '#lib/components/ui/responsive-dialog/index.js';
	import { Slider } from '#lib/components/ui/slider/index.js';
	import { Spinner } from '#lib/components/ui/spinner/index.js';
	import { Switch } from '#lib/components/ui/switch/index.js';
	import type { GroupDraft } from '#lib/hooks/use-home-groups.svelte.js';
	import { CheckIcon } from '#lib/icons/index.js';
	import { m } from '#lib/paraglide/messages.js';
	import { hostingOverviewQuery } from '#lib/query/hosting.js';
	import { LOCAL_DOCKER_ENVIRONMENT_ID } from '#lib/stores/environment.store.svelte.js';
	import { extractApiErrorMessage } from '#lib/utils/api.js';
	import { formatDateTimeShort } from '#lib/utils/formatting.js';
	import { DEFAULT_SECTION_ID, type HomeGroup, type HomeLayout } from '#lib/utils/home-board.svelte.js';

	let {
		open = $bindable(false),
		group,
		layout,
		preset,
		notice,
		canShare,
		onSave
	}: {
		open?: boolean;
		/** The group being changed; none for a new one. */
		group: HomeGroup | null;
		layout: HomeLayout;
		/** Tiles picked from the start, besides the group's own. */
		preset: string[];
		/** Why the window opened by itself. */
		notice?: string;
		canShare: boolean;
		onSave: (draft: GroupDraft) => Promise<void>;
	} = $props();

	/** An app that can be picked: a tile, or an app of the group that has none, such as a lone database. */
	type Entry = { key: string; name: string; icon?: string; project?: string; container: boolean; elsewhere?: string };

	const MEMORY_STEP = 64;
	const CPU_STEP = 5;

	const nearest = (value: number, step: number) => Math.round(value / step) * step;
	/** The slider starts on a whole step, unless there is just enough room left. */
	const lowest = (needed: number, step: number, room: number) =>
		Math.max(needed, Math.min(room, Math.ceil(needed / step) * step));

	// Filled once: the page mounts this window again each time it opens.
	const own = untrack(() => new Set(group?.tiles.map((tile) => tile.id)));
	const picked = new SvelteSet(untrack(() => [...own, ...preset, ...(group?.space?.apps ?? []).map((app) => app.projectId)]));
	let name = $state(untrack(() => group?.name ?? ''));
	let sharing = $state(untrack(() => !!group?.space));
	// In MiB and hundredths of a core; nothing until the user moves a slider, or the group's present share.
	let amount = $state(
		untrack(() =>
			group?.space?.cpuNano
				? { memory: Math.round(group.space.memoryBytes / MIB), cpu: Math.round(group.space.cpuNano / HUNDREDTH) }
				: null
		)
	);
	// The end it has already stays until another one is chosen.
	const KEEP = -1;
	const NEVER = 0;
	const trialEnd = untrack(() => (group?.space?.trialEndedAt ? undefined : group?.space?.trialEndsAt));
	const trialOver = untrack(() => !!group?.space?.trialEndedAt);
	const trialNow = trialEnd || trialOver ? KEEP : NEVER;
	let trialDays = $state(trialNow);
	let saving = $state(false);
	let problem = $state('');

	const isDefault = $derived(group?.id === DEFAULT_SECTION_ID);

	const entries = $derived.by(() => {
		const tiles = layout.tiles.filter((tile) => !tile.hidden);
		const list = tiles.map<Entry>((tile) => ({
			key: tile.id,
			name: tile.name,
			icon: tile.icon,
			project: tile.detected?.project,
			container: !!tile.detected,
			elsewhere: layout.groups.find((item) => item.id === tile.section && item.id !== group?.id && item.id !== DEFAULT_SECTION_ID)
				?.name
		}));
		for (const app of group?.space?.apps ?? []) {
			if (list.some((entry) => entry.project === app.composeProject)) continue;
			list.push({ key: app.projectId, name: app.name, project: app.composeProject, container: true });
		}
		const starts = (entry: Entry) => own.has(entry.key) || !layout.tiles.some((tile) => tile.id === entry.key);
		return list.toSorted((a, b) => Number(starts(b)) - Number(starts(a)) || a.name.localeCompare(b.name));
	});
	// A share holds whole apps: with one, the tiles of an app are picked together.
	const pickedProjects = $derived(
		new Set(sharing ? entries.filter((entry) => entry.project && picked.has(entry.key)).map((entry) => entry.project) : [])
	);
	const chosen = $derived(entries.filter((entry) => picked.has(entry.key) || pickedProjects.has(entry.project)));

	function toggle(entry: Entry) {
		const together = sharing && entry.project ? entries.filter((item) => item.project === entry.project) : [entry];
		const add = !chosen.includes(entry);
		for (const item of together) {
			if (add) picked.add(item.key);
			else picked.delete(item.key);
		}
	}

	// --- Share of the server --------------------------------------------------------------------------

	const overviewQuery = createQuery(() => ({
		...hostingOverviewQuery(LOCAL_DOCKER_ENVIRONMENT_ID),
		enabled: open && canShare && !isDefault,
		staleTime: 10_000
	}));
	const overview = $derived(overviewQuery.data);
	const held = $derived.by(() => {
		const projects = new Set(chosen.map((entry) => entry.project));
		return [
			...(overview?.apps ?? []).filter((app) => !app.reason),
			...(overview?.spaces ?? []).flatMap((space) => space.apps)
		].filter((app) => projects.has(app.composeProject));
	});
	const unlimited = $derived(
		chosen.filter((entry) => entry.container && !held.some((app) => app.composeProject === entry.project))
	);

	const range = $derived.by(() => {
		if (!overview) return undefined;
		const max = roomFor(overview, group?.space?.id, held);
		const min = {
			memory: lowest(Math.max(MEMORY_STEP, memoryNeeded(held)), MEMORY_STEP, max.memory),
			cpu: lowest(
				Math.max(CPU_STEP, Math.ceil(held.reduce((total, app) => total + app.minCpuNano, 0) / HUNDREDTH)),
				CPU_STEP,
				max.cpu
			)
		};
		return { min, max, fits: min.memory <= max.memory && min.cpu <= max.cpu };
	});

	/** What the user chose, or a good start: room to grow in memory, and half the processor time that is left. */
	const shown = $derived.by(() => {
		if (!range?.fits) return { memory: 0, cpu: 0 };
		const { min, max } = range;
		const roomy = { memory: Math.max(min.memory * 1.25, max.memory / 4), cpu: max.cpu / 2 };
		const start = amount ?? {
			memory: nearest(roomy.memory, roomy.memory < 1024 ? MEMORY_STEP : 512),
			cpu: nearest(roomy.cpu, roomy.cpu < 100 ? CPU_STEP : 50)
		};
		// Apps that have outgrown the share get some room too, not just what they use now.
		const wanted = start.memory < min.memory ? nearest(min.memory * 1.25, MEMORY_STEP) : start.memory;
		return {
			memory: Math.min(max.memory, Math.max(min.memory, wanted)),
			cpu: Math.min(max.cpu, Math.max(min.cpu, start.cpu))
		};
	});

	const amounts = (value: { memory: number; cpu: number }) =>
		m.spaces_app_part({ memory: memory(value.memory * MIB), cpu: cpu(value.cpu * HUNDREDTH) });

	// --- Saving -------------------------------------------------------------------------------------------

	const ready = $derived(!!name.trim() && !saving && (!sharing || !!range?.fits));

	async function submit(event: SubmitEvent) {
		event.preventDefault();
		if (!ready) return;
		saving = true;
		problem = '';
		try {
			await onSave({
				name: name.trim(),
				tileIds: chosen.map((entry) => entry.key),
				share: sharing
					? {
							cpus: shown.cpu / 100,
							memoryMiB: shown.memory,
							projectIds: held.map((app) => app.projectId),
							trialDays: trialDays === trialNow ? undefined : trialDays
						}
					: undefined
			});
			open = false;
		} catch (error) {
			problem = refusalText(error);
			void overviewQuery.refetch();
		} finally {
			saving = false;
		}
	}
</script>

{#snippet slider(kind: 'memory' | 'cpu', label: string, value: string, step: number)}
	<div class="flex flex-col gap-2.5" data-vaul-no-drag>
		<div class="flex items-baseline justify-between gap-2 text-sm">
			<span class="font-medium">{label}</span>
			<span class="font-medium text-primary-text tabular-nums">{value}</span>
		</div>
		<Slider
			type="single"
			disabled={saving}
			value={shown[kind]}
			min={range?.min[kind]}
			max={range?.max[kind]}
			{step}
			aria-label={label}
			onValueChange={(next: number) => (amount = { ...shown, [kind]: next })}
		/>
	</div>
{/snippet}

<ResponsiveDialog.Root
	bind:open
	title={group ? m.edit_group() : m.home_add_group()}
	contentClass="sm:max-w-xl"
	dismissible={!saving}
>
	<form id="group-form" onsubmit={submit} class="flex flex-col gap-5 py-4">
		{#if notice}
			<p class="rounded-xl border border-warning/40 bg-warning/5 p-3 text-sm" role="status">{notice}</p>
		{/if}
		<div class="flex flex-col gap-1.5">
			<Label for="group-name">{m.common_name()}</Label>
			<Input
				id="group-name"
				bind:value={name}
				placeholder={m.spaces_name_placeholder()}
				maxlength={63}
				required
				autocomplete="off"
				disabled={saving}
			/>
		</div>

		{#if isDefault}
			<p class="text-sm text-muted-foreground">{m.home_group_default_hint()}</p>
		{:else}
			<div class="flex flex-col gap-2" role="group" aria-labelledby="group-apps">
				<h3 id="group-apps" class="text-sm font-medium">{m.home_group_pick_apps()}</h3>
				<div class="grid grid-cols-3 gap-2 min-[26rem]:grid-cols-4 sm:grid-cols-5">
					{#each entries as entry (entry.key)}
						{@const on = chosen.includes(entry)}
						<button
							type="button"
							role="checkbox"
							aria-checked={on}
							disabled={saving}
							class="relative flex min-w-0 flex-col items-center gap-1.5 rounded-xl border border-border/60 px-1.5 py-2.5 text-center text-xs transition-colors hover:border-primary/40 aria-checked:border-primary aria-checked:bg-primary/10"
							onclick={() => toggle(entry)}
						>
							<AppIcon name={entry.name} icon={entry.icon} class="size-9 text-base" />
							<span class="line-clamp-2 w-full leading-tight font-medium wrap-anywhere">{entry.name}</span>
							{#if entry.elsewhere && !on}
								<span class="line-clamp-1 w-full text-xs text-muted-foreground"
									>{m.home_group_in({ group: entry.elsewhere })}</span
								>
							{/if}
							{#if on}
								<span
									class="absolute top-1.5 right-1.5 flex size-4 items-center justify-center rounded-full bg-primary text-primary-foreground"
								>
									<CheckIcon class="size-3" aria-hidden="true" />
								</span>
							{/if}
						</button>
					{/each}
				</div>
			</div>

			{#if canShare}
				<section class="flex flex-col gap-4 rounded-2xl border p-4 {sharing ? 'border-primary/30 bg-primary/5' : ''}">
					<div class="flex items-start gap-4">
						<div class="min-w-0 flex-1">
							<Label for="group-share">{m.spaces_share()}</Label>
							<p class="mt-1 text-xs text-muted-foreground">{m.home_group_share_hint()}</p>
						</div>
						<Switch id="group-share" bind:checked={sharing} disabled={saving} />
					</div>
					{#if sharing}
						{#if overviewQuery.isPending}
							<p class="flex items-center gap-2 text-sm text-muted-foreground" role="status">
								<Spinner class="size-4" />{m.home_group_measuring()}
							</p>
						{:else if !range}
							<div class="flex flex-col items-start gap-2 text-sm" role="alert">
								<p class="font-medium">{m.spaces_unavailable()}</p>
								<p class="text-muted-foreground">{extractApiErrorMessage(overviewQuery.error)}</p>
								<Button type="button" size="sm" variant="outline" onclick={() => overviewQuery.refetch()}>
									{m.common_retry()}
								</Button>
							</div>
						{:else if !range.fits}
							<p class="text-sm" role="alert">
								{m.home_group_no_room({ needed: amounts(range.min), free: amounts(range.max) })}
							</p>
						{:else}
							{@render slider('memory', m.resources_memory(), memory(shown.memory * MIB), MEMORY_STEP)}
							{@render slider('cpu', m.resources_cpu(), cpu(shown.cpu * HUNDREDTH), CPU_STEP)}
							{#if held.length > 0 && shown.memory <= range.min.memory}
								<p class="text-xs text-muted-foreground">{m.spaces_memory_floor()}</p>
							{/if}
							{#if unlimited.length > 0}
								<p class="text-xs text-muted-foreground">
									{m.home_group_unlimited({ names: unlimited.map((entry) => entry.name).join(', ') })}
								</p>
							{/if}
							<div class="flex flex-col gap-1 border-t pt-4">
								<TrialDaysSelect id="group-trial" bind:value={trialDays} disabled={saving}>
									{#snippet before()}
										{#if trialEnd}<option value={KEEP}>{m.trial_on_date({ date: formatDateTimeShort(trialEnd) })}</option>{/if}
										{#if trialOver}<option value={KEEP}>{m.trial_ended()}</option>{/if}
										<option value={NEVER}>{m.trial_never()}</option>
									{/snippet}
								</TrialDaysSelect>
								{#if trialDays !== NEVER}<p class="text-xs text-muted-foreground">{m.trial_group_text()}</p>{/if}
							</div>
						{/if}
					{/if}
				</section>
			{/if}
		{/if}
	</form>

	{#snippet footer()}
		<div class="flex w-full flex-col gap-3">
			{#if problem}
				<p class="text-sm text-destructive" role="alert">{problem}</p>
			{/if}
			<div class="flex justify-end gap-2">
				<Button variant="ghost" disabled={saving} onclick={() => (open = false)}>{m.common_cancel()}</Button>
				<Button type="submit" form="group-form" disabled={!ready}>
					{#if saving}<Spinner />{/if}
					{group ? m.common_save() : m.common_create()}
				</Button>
			</div>
		</div>
	{/snippet}
</ResponsiveDialog.Root>

<script lang="ts">
	import { Button } from '#lib/components/ui/button/index.js';
	import * as DropdownMenu from '#lib/components/ui/dropdown-menu/index.js';
	import { Input } from '#lib/components/ui/input/index.js';
	import { Slider } from '#lib/components/ui/slider/index.js';
	import { AddIcon, AlertIcon, CheckIcon, CloseIcon, EditIcon, EllipsisIcon, TrashIcon } from '#lib/icons/index.js';
	import { m } from '#lib/paraglide/messages.js';
	import type { HostingOverviewApp, HostingSpace } from '#lib/types/hosting.js';

	import { APP_DRAG_TYPE, type AppDrag, MIB, NANO_PER_CPU, cpu, memory, memoryNeeded } from './amounts.js';
	import { reasonText } from './reasons.js';

	type Props = {
		space: HostingSpace;
		color: string;
		/** What the space can grow to: its share plus what the server has free. */
		maxCpuNano: number;
		maxMemoryBytes: number;
		/** Apps in no space. */
		apps: HostingOverviewApp[];
		busy: boolean;
		onShare: (share: { cpus: number; memoryMiB: number }) => void;
		onPlace: (drag: AppDrag) => void;
		onRemove: (projectId: string) => void;
		onRename: (name: string) => void;
		onDelete: () => void;
	};

	let { space, color, maxCpuNano, maxMemoryBytes, apps, busy, onShare, onPlace, onRemove, onRename, onDelete }: Props = $props();

	// Steps of the sliders: 64 MiB and 5 hundredths of a core.
	const MEMORY_STEP = 64;
	const CPU_STEP = 5;
	const HUNDREDTH = NANO_PER_CPU / 100;

	// The smallest share that still gives each app 0.01 CPU and the memory it uses now, but never more than the
	// space already has.
	const count = $derived(Math.max(1, space.apps.length));
	const memoryNow = $derived(Math.round(space.memoryBytes / MIB));
	const cpuNow = $derived(Math.round(space.cpuNano / HUNDREDTH));
	const memoryMin = $derived(Math.min(Math.ceil(memoryNeeded(space.apps) / MEMORY_STEP) * MEMORY_STEP, memoryNow || Infinity));
	const cpuMin = $derived(Math.min(Math.ceil(count / CPU_STEP) * CPU_STEP, cpuNow || Infinity));
	const memoryMax = $derived(Math.max(memoryMin, Math.floor(maxMemoryBytes / MIB)));
	const cpuMax = $derived(Math.max(cpuMin, Math.floor(maxCpuNano / HUNDREDTH)));

	let draft = $state<{ revision: number; memoryMiB: number; cpu: number } | null>(null);
	const shown = $derived(
		draft && draft.revision === space.revision ? draft : { revision: space.revision, memoryMiB: memoryNow, cpu: cpuNow }
	);
	const hasShare = $derived(space.cpuNano > 0);

	function setDraft(change: Partial<{ memoryMiB: number; cpu: number }>) {
		draft = { ...shown, ...change };
	}

	function commit() {
		if (!draft || draft.revision !== space.revision) return;
		const memoryMiB = Math.min(memoryMax, Math.max(memoryMin, draft.memoryMiB));
		const hundredths = Math.min(cpuMax, Math.max(cpuMin, draft.cpu));
		if (memoryMiB !== memoryNow || hundredths !== cpuNow) onShare({ cpus: hundredths / 100, memoryMiB });
	}

	const addable = $derived(apps.filter((app) => !app.reason));
	const blocked = $derived(apps.filter((app) => app.reason));
	const eachMemory = $derived(space.apps[0]?.memoryBytes ?? 0);
	const eachCpu = $derived(space.apps[0]?.cpuNano ?? 0);

	let dragOver = $state(false);

	function readDrag(event: DragEvent): AppDrag | null {
		const raw = event.dataTransfer?.getData(APP_DRAG_TYPE);
		if (!raw) return null;
		try {
			return JSON.parse(raw) as AppDrag;
		} catch {
			return null;
		}
	}

	function dragStart(event: DragEvent, projectId: string) {
		event.dataTransfer?.setData(APP_DRAG_TYPE, JSON.stringify({ projectId, from: space.id } satisfies AppDrag));
		if (event.dataTransfer) event.dataTransfer.effectAllowed = 'move';
	}

	let renaming = $state(false);
	let nameDraft = $state('');

	function startRename() {
		nameDraft = space.name;
		renaming = true;
	}

	// Enter and Escape take the field away, which blurs it: only the first one counts.
	function finishRename() {
		if (!renaming) return;
		const name = nameDraft.trim();
		renaming = false;
		if (name && name !== space.name) onRename(name);
	}
</script>

<article
	class="flex flex-col gap-4 rounded-2xl border bg-card p-4 transition-colors {dragOver ? 'border-primary bg-primary/5' : ''}"
	aria-label={space.name}
	ondragover={(event) => {
		if (!event.dataTransfer?.types.includes(APP_DRAG_TYPE) || busy || !hasShare) return;
		event.preventDefault();
		dragOver = true;
	}}
	ondragleave={() => (dragOver = false)}
	ondrop={(event) => {
		dragOver = false;
		const drag = readDrag(event);
		if (!drag || drag.from === space.id) return;
		event.preventDefault();
		onPlace(drag);
	}}
>
	<header class="flex items-center gap-3">
		<span class="size-3 shrink-0 rounded-full {color}"></span>
		{#if renaming}
			<Input
				class="h-8 flex-1"
				maxlength={63}
				bind:value={nameDraft}
				aria-label={m.common_name()}
				autofocus
				onblur={finishRename}
				onkeydown={(event) => {
					if (event.key === 'Enter') finishRename();
					if (event.key === 'Escape') renaming = false;
				}}
			/>
		{:else}
			<h2 class="min-w-0 flex-1 truncate font-medium">{space.name}</h2>
		{/if}
		<DropdownMenu.Root>
			<DropdownMenu.Trigger>
				{#snippet child({ props })}
					<Button
						{...props}
						variant="ghost"
						size="icon"
						class="size-8 shrink-0 mobile-layout:size-10"
						disabled={busy}
						aria-label={space.name}
					>
						<EllipsisIcon class="size-4" />
					</Button>
				{/snippet}
			</DropdownMenu.Trigger>
			<DropdownMenu.Content align="end">
				<DropdownMenu.Item onclick={startRename}>
					<EditIcon class="size-4" />{m.rename()}
				</DropdownMenu.Item>
				<DropdownMenu.Item variant="destructive" onclick={onDelete}>
					<TrashIcon class="size-4" />{m.spaces_delete()}
				</DropdownMenu.Item>
			</DropdownMenu.Content>
		</DropdownMenu.Root>
	</header>

	<fieldset class="flex flex-col gap-4" disabled={busy}>
		<legend class="sr-only">{m.spaces_share()}</legend>
		<div class="flex flex-col gap-2.5">
			<div class="flex items-baseline justify-between gap-2 text-sm">
				<span class="font-medium">{m.resources_memory()}</span>
				<span class="text-muted-foreground tabular-nums">{memory(shown.memoryMiB * MIB)}</span>
			</div>
			<Slider
				type="single"
				disabled={busy}
				value={Math.max(memoryMin, shown.memoryMiB)}
				min={memoryMin}
				max={memoryMax}
				step={MEMORY_STEP}
				aria-label={m.resources_memory()}
				onValueChange={(value: number) => setDraft({ memoryMiB: value })}
				onValueCommit={commit}
			/>
			{#if space.apps.length > 0 && shown.memoryMiB <= memoryMin}
				<p class="text-xs text-muted-foreground">{m.spaces_memory_floor()}</p>
			{/if}
		</div>
		<div class="flex flex-col gap-2.5">
			<div class="flex items-baseline justify-between gap-2 text-sm">
				<span class="font-medium">{m.resources_cpu()}</span>
				<span class="text-muted-foreground tabular-nums">{cpu(shown.cpu * HUNDREDTH)}</span>
			</div>
			<Slider
				type="single"
				disabled={busy}
				value={Math.max(cpuMin, shown.cpu)}
				min={cpuMin}
				max={cpuMax}
				step={CPU_STEP}
				aria-label={m.resources_cpu()}
				onValueChange={(value: number) => setDraft({ cpu: value })}
				onValueCommit={commit}
			/>
		</div>
		{#if !hasShare}
			<p class="text-sm text-muted-foreground">{m.spaces_no_share()}</p>
		{:else if space.apps.length > 1}
			<p class="text-xs text-muted-foreground">{m.spaces_each_app({ memory: memory(eachMemory), cpu: cpu(eachCpu) })}</p>
		{/if}
	</fieldset>

	<div class="flex flex-col gap-2">
		{#if space.apps.length === 0}
			<p
				class="rounded-xl border border-dashed px-3 py-4 text-center text-sm text-muted-foreground {dragOver
					? 'border-primary text-primary'
					: ''}"
			>
				<span class="pointer-coarse:hidden">{dragOver ? m.spaces_drop_here() : m.spaces_apps_empty()}</span>
				<span class="hidden pointer-coarse:inline">{m.spaces_apps_empty_touch()}</span>
			</p>
		{:else}
			<ul class="flex flex-col gap-1.5">
				{#each space.apps as app (app.projectId)}
					<li
						class="flex cursor-grab items-center gap-2 rounded-xl bg-muted/50 px-3 py-2 active:cursor-grabbing"
						draggable={!busy}
						ondragstart={(event) => dragStart(event, app.projectId)}
					>
						<span class="min-w-0 flex-1">
							<span class="block truncate text-sm font-medium">{app.name}</span>
							<span class="block text-xs text-muted-foreground tabular-nums">
								{m.spaces_app_part({ memory: memory(app.memoryBytes), cpu: cpu(app.cpuNano) })}
							</span>
						</span>
						{#if app.limited}
							<span class="text-primary" title={m.spaces_limited()}>
								<CheckIcon class="size-4" aria-label={m.spaces_limited()} />
							</span>
						{:else}
							<span class="text-warning" title={m.spaces_not_limited()}>
								<AlertIcon class="size-4" aria-label={m.spaces_not_limited()} />
							</span>
						{/if}
						<Button
							variant="ghost"
							size="icon"
							class="size-7 shrink-0 mobile-layout:size-10"
							disabled={busy}
							aria-label={m.spaces_remove_app()}
							title={m.spaces_remove_app()}
							onclick={() => onRemove(app.projectId)}
						>
							<CloseIcon class="size-3.5" />
						</Button>
					</li>
				{/each}
			</ul>
		{/if}

		<DropdownMenu.Root>
			<DropdownMenu.Trigger>
				{#snippet child({ props })}
					<Button {...props} variant="outline" size="sm" class="self-start mobile-layout:h-10" disabled={busy || !hasShare}>
						<AddIcon class="size-4" />{m.spaces_add_app()}
					</Button>
				{/snippet}
			</DropdownMenu.Trigger>
			<DropdownMenu.Content align="start" class="max-w-72">
				{#each addable as app (app.projectId)}
					<DropdownMenu.Item onclick={() => onPlace({ projectId: app.projectId })}>{app.name}</DropdownMenu.Item>
				{:else}
					<p class="px-2 py-1.5 text-sm text-muted-foreground">{m.spaces_no_app_to_add()}</p>
				{/each}
				{#if blocked.length > 0}
					<DropdownMenu.Separator />
					{#each blocked as app (app.projectId)}
						<DropdownMenu.Item disabled>
							<div class="flex flex-col">
								<span>{app.name}</span>
								<span class="text-xs text-muted-foreground">{reasonText(app.reason)}</span>
							</div>
						</DropdownMenu.Item>
					{/each}
				{/if}
			</DropdownMenu.Content>
		</DropdownMenu.Root>
	</div>
</article>

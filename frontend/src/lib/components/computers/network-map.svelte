<script lang="ts" module>
	import type { DeviceKind } from '#lib/types/computer.js';

	/** A device drawn on the map of the home network. */
	export interface MapNode {
		id: string;
		label: string;
		/** Second line: what it is, its maker or its address. */
		detail?: string;
		kind?: DeviceKind;
		/** The home router, drawn in the middle. */
		router?: boolean;
		/** The server Nestor runs on. */
		self?: boolean;
		/** Already in « Mes PC ». */
		saved?: boolean;
		status?: 'online' | 'offline' | 'waking';
		/** Drawn but not picked. */
		disabled?: boolean;
	}
</script>

<script lang="ts">
	import { onMount, type Snippet } from 'svelte';
	import { prefersReducedMotion } from 'svelte/motion';
	import { slide } from 'svelte/transition';

	import Nestor from '#lib/components/nestor/nestor.svelte';
	import { Button } from '#lib/components/ui/button/index.js';
	import { RefreshIcon, RouterIcon } from '#lib/icons/index.js';
	import { m } from '#lib/paraglide/messages.js';
	import userStore from '#lib/stores/user-store.svelte.js';

	import { kindInfo } from './device-kinds.js';

	let {
		nodes,
		scanning = false,
		error,
		selected = $bindable(null),
		title,
		hint,
		onrescan,
		selection,
		class: className = ''
	}: {
		nodes: MapNode[];
		scanning?: boolean;
		error?: string;
		selected?: string | null;
		title?: string;
		/** What to do, under the title. */
		hint?: string;
		onrescan?: () => void;
		/** What is shown under the map for the device picked. */
		selection?: Snippet<[MapNode]>;
		class?: string;
	} = $props();

	interface Placed {
		node: MapNode;
		x: number;
		y: number;
		size: number;
		ring: number;
		/** Whether its name is written under it. */
		labelled: boolean;
	}

	// Past this many devices, the less useful ones go on an outer ring, when the map is wide enough.
	const ONE_RING = 8;
	// Width of the name under a device, as w-28.
	const LABEL_WIDTH = 112;

	let width = $state(0);
	let height = $state(0);
	let pageHidden = $state(false);

	onMount(() => {
		pageHidden = document.hidden;
		const onVisibility = () => {
			pageHidden = document.hidden;
		};
		document.addEventListener('visibilitychange', onVisibility);
		return () => document.removeEventListener('visibilitychange', onVisibility);
	});

	const animated = $derived(
		!pageHidden && !prefersReducedMotion.current && userStore.current?.preferences?.animationsEnabled !== false
	);
	const hub = $derived(nodes.find((node) => node.router));
	const cx = $derived(width / 2);
	// A little above the middle: the names are written under the devices.
	const cy = $derived(height / 2 - 14);

	const isPC = (node: MapNode) => kindInfo(node.kind).pc;
	const prominence = (node: MapNode) => (node.self ? 0 : node.saved ? 1 : isPC(node) ? 2 : node.kind ? 3 : 4);
	const sizeOf = (node: MapNode) => (node.self ? 52 : node.saved ? 50 : isPC(node) ? 46 : 40);

	// The devices around the box: the server first, at the top, then the PCs, then the rest. The outer ring turns until
	// the names that matter most have room.
	const layout = $derived.by((): Placed[] => {
		if (!width || !height) return [];
		let best: Placed[] = [];
		let highest = -1;
		for (const turn of [0.5, 0.4, 0.6, 0.3, 0.7, 0.2, 0.8, 0.1, 0.9, 0]) {
			const items = arrange(turn);
			const score = labelWhereRoom(items, null).reduce((sum, item) => sum + (item.labelled ? 5 - prominence(item.node) : 0), 0);
			if (score > highest) [best, highest] = [items, score];
		}
		return best;
	});
	const placed = $derived(labelWhereRoom(layout, selected));

	/** Places the devices, the outer ring turned by a part of the space between two of its devices. */
	function arrange(turn: number): Placed[] {
		const around = nodes.filter((node) => !node.router).sort((a, b) => prominence(a) - prominence(b));
		const ry = Math.max(height / 2 - 48, 70);
		const rx = Math.min(Math.max(width / 2 - 60, 70), ry * 1.7);
		// Two rings when there is room: the computers inside, the other devices outside.
		const twoRings = around.length > ONE_RING && Math.min(rx, ry) >= 150;
		const computers = around.filter((node) => prominence(node) <= 2).length;
		const inner = twoRings ? Math.min(7, Math.max(3, computers)) : around.length;
		return around.map((node, index) => {
			const ring = index < inner ? 0 : 1;
			const count = ring === 0 ? inner : around.length - inner;
			const position = ring === 0 ? index : index - inner;
			const scale = twoRings && ring === 0 ? 0.6 : 1;
			const angle = -Math.PI / 2 + ((position + (ring === 1 ? turn : 0)) * 2 * Math.PI) / count;
			return {
				node,
				x: cx + Math.cos(angle) * rx * scale,
				y: cy + Math.sin(angle) * ry * scale,
				size: sizeOf(node),
				ring,
				labelled: false
			};
		});
	}

	interface Box {
		left: number;
		right: number;
		top: number;
		bottom: number;
	}

	const overlaps = (a: Box, b: Box) => a.left < b.right && b.left < a.right && a.top < b.bottom && b.top < a.bottom;
	const circleBox = (x: number, y: number, size: number): Box => ({
		left: x - size / 2,
		right: x + size / 2,
		top: y - size / 2,
		bottom: y + size / 2
	});
	const labelBox = (item: Placed): Box => ({
		left: item.x - LABEL_WIDTH / 2,
		right: item.x + LABEL_WIDTH / 2,
		top: item.y + item.size / 2 + 4,
		bottom: item.y + item.size / 2 + 34
	});

	// A name is written under a device only where it has room: the picked device first, then by prominence. The
	// others show theirs on hover, on focus, or once picked.
	function labelWhereRoom(places: Placed[], first: string | null): Placed[] {
		const items = places.map((item) => ({ ...item, labelled: false }));
		const taken: Box[] = [
			circleBox(cx, cy, 64),
			{ left: cx - LABEL_WIDTH / 2, right: cx + LABEL_WIDTH / 2, top: cy + 36, bottom: cy + 66 }
		];
		const circles = items.map((item) => circleBox(item.x, item.y, item.size));
		const order = [...items].sort((a, b) => Number(b.node.id === first) - Number(a.node.id === first));
		for (const item of order) {
			const box = labelBox(item);
			const own = circles[items.indexOf(item)];
			const free =
				box.left >= 0 &&
				box.right <= width &&
				box.bottom <= height &&
				!taken.some((other) => overlaps(box, other)) &&
				!circles.some((circle) => circle !== own && overlaps(box, circle));
			if (free) {
				item.labelled = true;
				taken.push(box);
			}
		}
		return items;
	}

	// Neighbours on the same ring are linked too: the map reads as a network, not a list around a dot.
	const links = $derived.by(() => {
		const result: { from: Placed; to: Placed }[] = [];
		for (const ring of [0, 1]) {
			const onRing = placed.filter((item) => item.ring === ring);
			if (onRing.length < 3) continue;
			onRing.forEach((item, index) => result.push({ from: item, to: onRing[(index + 1) % onRing.length]! }));
		}
		return result;
	});

	const picked = $derived(nodes.find((node) => node.id === selected && !node.disabled) ?? null);

	function pick(node: MapNode) {
		if (node.disabled) return;
		selected = selected === node.id ? null : node.id;
	}

	const STATUS_DOT = {
		online: 'bg-success',
		waking: 'bg-primary animate-pulse',
		offline: 'bg-muted-foreground/60'
	} as const;

	function nodeClass(node: MapNode, isSelected: boolean): string {
		const look = node.self
			? 'border-primary bg-primary text-primary-foreground shadow-lg shadow-primary/40'
			: node.saved
				? 'border-primary/50 bg-primary/15 text-primary'
				: isPC(node)
					? 'border-border bg-card text-foreground hover:border-primary/60 hover:text-primary'
					: 'border-transparent bg-muted/60 text-muted-foreground hover:text-foreground';
		const state = node.disabled
			? 'cursor-default opacity-60'
			: isSelected
				? 'scale-110 ring-2 ring-primary ring-offset-2 ring-offset-card'
				: 'hover:scale-110';
		return `${look} ${state}`;
	}
</script>

<section class="relative overflow-hidden rounded-3xl border bg-card {className}">
	{#if title || onrescan}
		<header class="relative z-20 flex items-start justify-between gap-3 px-4 pt-4">
			<div class="flex min-w-0 flex-col gap-0.5">
				{#if title}<h2 class="font-semibold">{title}</h2>{/if}
				<p class="text-xs text-muted-foreground" aria-live="polite">
					{#if scanning}
						{m.network_scanning()}
					{:else if error}
						<span class="text-destructive">{error}</span>
					{:else if nodes.filter((node) => !node.router && !node.self).length === 0}
						{m.network_empty()}
					{:else}
						{hint}
					{/if}
				</p>
			</div>
			{#if onrescan}
				<Button
					variant="ghost"
					size="icon"
					disabled={scanning}
					title={m.network_rescan()}
					aria-label={m.network_rescan()}
					onclick={onrescan}
				>
					<RefreshIcon class="size-4 {scanning ? 'animate-spin' : ''}" />
				</Button>
			{/if}
		</header>
	{/if}

	<div
		class="glow relative select-none {nodes.length > ONE_RING + 1 ? 'h-120' : 'h-80 sm:h-96'}"
		class:still={!animated}
		bind:clientWidth={width}
		bind:clientHeight={height}
	>
		{#if width && height}
			<svg class="pointer-events-none absolute inset-0" {width} {height} aria-hidden="true">
				{#each links as link (link.from.node.id + link.to.node.id)}
					<line
						class="spoke stroke-border"
						x1={link.from.x}
						y1={link.from.y}
						x2={link.to.x}
						y2={link.to.y}
						pathLength="1"
						stroke-width="1"
					/>
				{/each}
				{#each placed as item, index (item.node.id)}
					{@const lit = item.node.id === selected || item.node.self || item.node.saved}
					<line
						class="spoke {item.node.id === selected
							? 'stroke-primary'
							: lit
								? 'stroke-primary/50'
								: isPC(item.node)
									? 'stroke-primary/25'
									: 'stroke-border'}"
						style="--delay: {index * 60}ms"
						x1={cx}
						y1={cy}
						x2={item.x}
						y2={item.y}
						pathLength="1"
						stroke-width={item.node.id === selected ? 2 : 1.25}
					/>
					{#if animated && item.node.id === selected && (item.node.self || item.node.status === 'online')}
						<!-- A packet going from the box to the selected device, avoiding continuous idle SVG repaints. -->
						<circle r="2.5" {cx} {cy} class="fill-primary">
							<animateMotion dur="2.6s" repeatCount="indefinite" path="M0 0 L{item.x - cx} {item.y - cy}" />
						</circle>
					{/if}
				{/each}
			</svg>

			{#if scanning}
				<div
					class="sweep pointer-events-none absolute top-(--y) left-(--x) size-(--size) rounded-full"
					style="--x: {cx}px; --y: {cy}px; --size: {Math.min(width, height) * 0.95}px"
				></div>
				{#each ['0s', '1.2s'] as delay (delay)}
					<div
						class="ripple pointer-events-none absolute top-(--y) left-(--x) size-48 rounded-full border border-primary/40"
						style="--x: {cx}px; --y: {cy}px; --delay: {delay}"
					></div>
				{/each}
			{/if}

			<!-- The box, in the middle; while the first search runs, Nestor stands there with his magnifying glass. -->
			<div class="absolute top-(--y) left-(--x) z-10" style="--x: {cx}px; --y: {cy}px">
				{#if scanning && placed.length === 0}
					<div class="absolute -translate-x-1/2 -translate-y-1/2">
						<Nestor pose="search" size={112} />
					</div>
				{:else}
					<div
						class="absolute flex size-16 -translate-x-1/2 -translate-y-1/2 items-center justify-center rounded-full border border-primary/40 bg-card text-primary shadow-lg shadow-primary/30"
						role="img"
						aria-label={hub ? `${hub.label}, ${hub.detail ?? ''}` : m.network_box()}
					>
						<RouterIcon class="size-7" />
					</div>
					<div class="absolute top-9 w-28 -translate-x-1/2 text-center">
						<p class="truncate text-xs font-medium">{hub?.label ?? m.network_box()}</p>
						{#if hub?.detail}<p class="truncate text-3xs text-muted-foreground">{hub.detail}</p>{/if}
					</div>
				{/if}
			</div>

			{#each placed as item, index (item.node.id)}
				{@const Icon = item.node.self
					? kindInfo('server').icon
					: kindInfo(item.node.kind ?? (item.node.saved ? 'computer' : undefined)).icon}
				{@const isSelected = item.node.id === selected}
				<div
					class="node group absolute top-(--y) left-(--x) z-10 focus-within:z-30 hover:z-30"
					style="--x: {item.x}px; --y: {item.y}px; --dx: {cx - item.x}px; --dy: {cy - item.y}px; --delay: {index * 60}ms"
				>
					<button
						type="button"
						class="absolute flex size-(--size) -translate-x-1/2 -translate-y-1/2 items-center justify-center rounded-full border transition duration-200 focus-visible:ring-2 focus-visible:ring-ring focus-visible:outline-none {nodeClass(
							item.node,
							isSelected
						)}"
						style="--size: {item.size}px"
						aria-pressed={item.node.disabled ? undefined : isSelected}
						aria-disabled={item.node.disabled}
						aria-label="{item.node.label}, {item.node.detail ?? kindInfo(item.node.kind).label()}"
						onclick={() => pick(item.node)}
					>
						<Icon class={item.size >= 50 ? 'size-6' : 'size-5'} />
						{#if item.node.status}
							<span class="absolute right-0 bottom-0 size-3 rounded-full ring-2 ring-card {STATUS_DOT[item.node.status]}"></span>
						{/if}
					</button>
					<div
						class="pointer-events-none absolute top-(--top) w-28 -translate-x-1/2 text-center transition-opacity {item.labelled ||
						isSelected
							? ''
							: 'opacity-0 group-focus-within:opacity-100 group-hover:opacity-100'}"
						style="--top: {item.size / 2 + 4}px"
					>
						<p class="truncate text-xs font-medium {isSelected ? 'text-primary' : ''}">{item.node.label}</p>
						{#if item.node.detail}<p class="truncate text-3xs text-muted-foreground">{item.node.detail}</p>{/if}
					</div>
				</div>
			{/each}
		{/if}
	</div>

	{#if picked && selection}
		<div class="relative z-20 border-t bg-card p-4" transition:slide={{ duration: animated ? 200 : 0 }}>
			{@render selection(picked)}
		</div>
	{/if}
</section>

<style>
	.glow {
		background: radial-gradient(ellipse at center, color-mix(in oklab, var(--primary) 10%, transparent), transparent 65%);
	}
	.node {
		animation: node-in 650ms cubic-bezier(0.22, 1, 0.36, 1) var(--delay, 0ms) both;
	}
	.spoke {
		stroke-dasharray: 1;
		animation: draw 750ms ease-out var(--delay, 0ms) both;
	}
	.sweep {
		transform: translate(-50%, -50%);
		background: conic-gradient(from 0deg, transparent 0deg 290deg, color-mix(in oklab, var(--primary) 40%, transparent) 360deg);
		mask: radial-gradient(circle, black 25%, transparent 70%);
		animation: sweep 2.4s linear infinite;
	}
	.ripple {
		transform: translate(-50%, -50%) scale(0.3);
		animation: ripple 2.4s ease-out var(--delay, 0s) infinite;
	}
	.still .node,
	.still .spoke,
	.still .sweep,
	.still .ripple {
		animation: none;
	}
	.still .ripple {
		display: none;
	}
	@keyframes node-in {
		from {
			opacity: 0;
			transform: translate(var(--dx), var(--dy)) scale(0.2);
		}
		to {
			opacity: 1;
			transform: none;
		}
	}
	@keyframes draw {
		from {
			stroke-dashoffset: 1;
		}
		to {
			stroke-dashoffset: 0;
		}
	}
	@keyframes sweep {
		to {
			transform: translate(-50%, -50%) rotate(360deg);
		}
	}
	@keyframes ripple {
		from {
			opacity: 0.8;
			transform: translate(-50%, -50%) scale(0.3);
		}
		to {
			opacity: 0;
			transform: translate(-50%, -50%) scale(1.6);
		}
	}
</style>

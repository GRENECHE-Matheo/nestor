<script lang="ts" module>
	export type TileStatus = 'up' | 'warn' | 'down' | 'pending' | 'none';
</script>

<script lang="ts">
	import { mode } from 'mode-watcher';
	import type { HTMLAttributes } from 'svelte/elements';

	import { iconCatalog, type HomeTile } from '#lib/utils/home-board.svelte.js';

	let {
		tile,
		status,
		statusLabel,
		editing = false,
		compact = false,
		dragging = false,
		onEdit,
		...rest
	}: {
		tile: HomeTile;
		status: TileStatus;
		statusLabel?: string;
		editing?: boolean;
		compact?: boolean;
		dragging?: boolean;
		onEdit?: () => void;
	} & HTMLAttributes<HTMLElement> = $props();

	let failedIcon = $state<string | null>(null);
	const iconUrl = $derived(iconCatalog.url(tile.icon, mode.current !== 'light'));
	const showIcon = $derived(!!iconUrl && failedIcon !== iconUrl);
	// Tiles without an icon get a letter on a colour picked from the name, so it stays the same.
	const LETTER_COLORS = [
		'bg-violet/20 text-violet',
		'bg-cyan/20 text-cyan',
		'bg-teal/20 text-teal',
		'bg-orange/20 text-orange',
		'bg-pink/20 text-pink',
		'bg-indigo/20 text-indigo',
		'bg-lime/20 text-lime',
		'bg-sky/20 text-sky',
		'bg-rose/20 text-rose',
		'bg-fuchsia/20 text-fuchsia'
	];
	const letterColor = $derived(
		LETTER_COLORS[[...tile.name].reduce((sum, char) => (sum * 31 + char.charCodeAt(0)) % 9973, 7) % LETTER_COLORS.length]
	);

	const dotClass: Record<TileStatus, string> = {
		up: 'bg-success ring-2 ring-success/25',
		warn: 'bg-warning ring-2 ring-warning/25',
		down: 'bg-destructive ring-2 ring-destructive/25',
		pending: 'bg-muted-foreground/50 animate-pulse',
		none: 'hidden'
	};

	const tileClass = $derived(
		[
			'group relative flex aspect-square w-full flex-col items-center justify-center rounded-2xl border border-border/60 bg-card/60 text-card-foreground shadow-sm backdrop-blur-md transition-all duration-200 select-none',
			compact ? 'gap-1 p-2' : 'gap-2 p-3',
			'hover:-translate-y-0.5 hover:border-primary/40 hover:bg-card/80 hover:shadow-lg focus-visible:ring-2 focus-visible:ring-ring focus-visible:outline-none',
			editing ? 'cursor-grab border-dashed active:cursor-grabbing' : '',
			dragging ? 'opacity-40' : ''
		].join(' ')
	);
</script>

{#snippet content()}
	{#if showIcon}
		<img
			src={iconUrl}
			alt=""
			loading="lazy"
			draggable="false"
			class="aspect-square w-1/2 object-contain drop-shadow-sm transition-transform duration-200 group-hover:scale-110"
			onerror={() => (failedIcon = iconUrl)}
		/>
	{:else}
		<span
			class="flex aspect-square w-1/2 items-center justify-center rounded-xl text-2xl font-bold transition-transform duration-200 group-hover:scale-110 {letterColor}"
		>
			{tile.name.trim().charAt(0).toUpperCase() || '?'}
		</span>
	{/if}
	<span class="line-clamp-2 w-full text-center leading-tight font-medium {compact ? 'text-xs' : 'text-sm'}">{tile.name}</span>
	{#if tile.description && !compact}
		<span class="line-clamp-1 w-full text-center text-xs text-muted-foreground">{tile.description}</span>
	{/if}
	<span
		class="absolute right-2.5 bottom-2.5 size-2.5 rounded-full {dotClass[status]}"
		title={statusLabel}
		aria-label={statusLabel}
	></span>
{/snippet}

{#if editing}
	<button type="button" class={tileClass} draggable="true" onclick={onEdit} title={tile.name} {...rest}>
		{@render content()}
	</button>
{:else if tile.url}
	<a href={tile.url} target="_blank" rel="noopener noreferrer" class={tileClass} title={tile.description || tile.url} {...rest}>
		{@render content()}
	</a>
{:else}
	<div class="{tileClass} opacity-80" title={tile.name} {...rest}>
		{@render content()}
	</div>
{/if}

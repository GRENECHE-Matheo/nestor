<script lang="ts" module>
	export type TileStatus = 'up' | 'warn' | 'down' | 'pending' | 'none';
</script>

<script lang="ts">
	import type { HTMLAttributes } from 'svelte/elements';

	import AppIcon from '#lib/components/app-icon.svelte';
	import { ExternalLinkIcon } from '#lib/icons/index.js';
	import { m } from '#lib/paraglide/messages.js';
	import type { HomeTile } from '#lib/utils/home-board.svelte.js';

	let {
		tile,
		status,
		statusLabel,
		editing = false,
		compact = false,
		dragging = false,
		onEdit,
		onManage,
		...rest
	}: {
		tile: HomeTile;
		status: TileStatus;
		statusLabel?: string;
		editing?: boolean;
		compact?: boolean;
		dragging?: boolean;
		onEdit?: () => void;
		/** Opens the app's menu (open, start, stop, memory…); apps found in Docker have one, and a click on the tile opens it. */
		onManage?: () => void;
	} & HTMLAttributes<HTMLElement> = $props();

	const dotClass: Record<TileStatus, string> = {
		up: 'bg-success ring-2 ring-success/25',
		warn: 'bg-warning ring-2 ring-warning/25',
		down: 'bg-destructive ring-2 ring-destructive/25',
		pending: 'bg-muted-foreground/50 animate-pulse',
		none: 'hidden'
	};

	const tileClass = $derived(
		[
			'relative flex aspect-square w-full flex-col items-center justify-center rounded-2xl border border-border/60 bg-card/85 text-card-foreground shadow-xs transition-colors duration-150 select-none in-[html[data-backdrop]]:backdrop-blur-xs',
			compact ? 'gap-1 p-2' : 'gap-2 p-3',
			'hover:-translate-y-0.5 hover:border-primary/40 hover:bg-card/80 hover:shadow-lg focus-visible:ring-2 focus-visible:ring-ring focus-visible:outline-none',
			editing ? 'cursor-grab border-dashed active:cursor-grabbing' : '',
			dragging ? 'opacity-40' : ''
		].join(' ')
	);
	function context(event: MouseEvent) {
		const action = editing ? onEdit : (onManage ?? onEdit);
		if (!action) return;
		event.preventDefault();
		action();
	}
</script>

{#snippet content()}
	<AppIcon name={tile.name} icon={tile.icon} class="w-1/2 text-2xl transition-transform duration-200 group-hover:scale-110" />
	<span class="line-clamp-2 w-full text-center leading-tight font-medium {compact ? 'text-xs' : 'text-sm'}">{tile.name}</span>
	{#if !compact && (tile.description || tile.address)}
		<span class="line-clamp-1 w-full text-center text-xs text-muted-foreground {tile.description ? '' : 'font-mono'}">
			{tile.description || tile.address}
		</span>
	{/if}
	<span class="absolute top-2.5 left-2.5 size-2.5 rounded-full {dotClass[status]}" title={statusLabel} aria-label={statusLabel}
	></span>
{/snippet}

<div class="group relative w-full" oncontextmenu={context} role="group" aria-label={tile.name}>
	{#if editing}
		<button type="button" class={tileClass} draggable="true" onclick={onEdit} title={tile.name} {...rest}>
			{@render content()}
		</button>
	{:else if onManage}
		<button type="button" class={tileClass} onclick={onManage} title={m.home_manage_app({ name: tile.name })} {...rest}>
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
	{#if onManage && tile.url && status !== 'down' && !editing}
		<!-- The tile opens the app's menu; this corner opens the app itself in one click. -->
		<a
			href={tile.url}
			target="_blank"
			rel="noopener noreferrer"
			class="absolute top-1.5 right-1.5 flex size-7 items-center justify-center rounded-lg bg-background/85 text-muted-foreground opacity-0 transition-opacity group-hover:opacity-100 hover:text-foreground focus-visible:opacity-100 pointer-coarse:opacity-100"
			title={m.home_open_app({ name: tile.name })}
			aria-label={m.home_open_app({ name: tile.name })}
		>
			<ExternalLinkIcon class="size-4" />
		</a>
	{/if}
</div>

<script lang="ts">
	import { LayoutGridIcon } from '#lib/icons/index.js';
	import { m } from '#lib/paraglide/messages.js';
	import { cn } from '#lib/utils.js';

	let {
		showLabels = true,
		active = false,
		onclick
	}: {
		showLabels?: boolean;
		active?: boolean;
		onclick: () => void;
	} = $props();
</script>

<button
	type="button"
	class={cn(
		'group flex min-w-0 flex-1 flex-col items-center justify-center gap-1 py-2 outline-none select-none',
		showLabels ? 'min-h-16' : 'min-h-14',
		'focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-inset'
	)}
	aria-label={m.mobile_navigation()}
	aria-expanded={active}
	{onclick}
	data-testid="mobile-nav-open"
>
	<span
		class={cn(
			'flex h-8 w-16 items-center justify-center rounded-full transition-colors duration-150 group-active:scale-95',
			active ? 'bg-(--m3-active-pill) text-primary' : 'text-muted-foreground group-hover:bg-muted/60 group-hover:text-foreground'
		)}
	>
		<LayoutGridIcon class="size-5.5" aria-hidden="true" />
	</span>
	{#if showLabels}
		<span
			class={cn(
				'w-full truncate px-1 text-center text-2xs leading-tight transition-colors',
				active ? 'font-semibold text-foreground' : 'font-medium text-muted-foreground'
			)}
		>
			{m.common_more()}
		</span>
	{:else}
		<span class="sr-only">{m.mobile_navigation()}</span>
	{/if}
</button>

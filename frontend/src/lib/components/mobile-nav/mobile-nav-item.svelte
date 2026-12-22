<script lang="ts">
	import type { NavigationItem } from '#lib/config/navigation-config.js';
	import { cn } from '#lib/utils.js';

	let {
		item,
		active = false,
		showLabels = true,
		class: className = ''
	}: {
		item: NavigationItem;
		active?: boolean;
		showLabels?: boolean;
		class?: string;
	} = $props();

	const IconComponent = $derived(item.icon);
</script>

<a
	href={item.url}
	aria-current={active ? 'page' : undefined}
	class={cn(
		'group flex min-w-0 flex-1 flex-col items-center justify-center gap-1 py-2 outline-none select-none',
		showLabels ? 'min-h-16' : 'min-h-14',
		'focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-inset',
		className
	)}
	data-testid="mobile-nav-item"
>
	<span
		class={cn(
			'flex h-8 w-16 items-center justify-center rounded-full transition-colors duration-150 group-active:scale-95',
			active ? 'bg-(--m3-active-pill) text-primary' : 'text-muted-foreground group-hover:bg-muted/60 group-hover:text-foreground'
		)}
	>
		<IconComponent class="size-5.5" aria-hidden="true" />
	</span>
	{#if showLabels}
		<span
			aria-hidden={item.shortTitle ? 'true' : undefined}
			class={cn(
				'w-full truncate px-1 text-center text-2xs leading-tight transition-colors',
				active ? 'font-semibold text-foreground' : 'font-medium text-muted-foreground'
			)}
		>
			{item.shortTitle ?? item.title}
		</span>
		{#if item.shortTitle}<span class="sr-only">{item.title}</span>{/if}
	{:else}
		<span class="sr-only">{item.title}</span>
	{/if}
</a>

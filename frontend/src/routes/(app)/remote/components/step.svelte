<script lang="ts">
	import type { Snippet } from 'svelte';

	import { CheckIcon } from '#lib/icons/index.js';
	import { m } from '#lib/paraglide/messages.js';
	import { cn } from '#lib/utils.js';

	/** One step of the way: done, the one to do now, or still to come. */
	let {
		number,
		title,
		text,
		done = false,
		now = false,
		later = false,
		children
	}: {
		number: number;
		title: string;
		text?: string;
		done?: boolean;
		now?: boolean;
		later?: boolean;
		children?: Snippet;
	} = $props();
</script>

<li class="flex gap-4 p-4 sm:p-5" aria-current={now ? 'step' : undefined}>
	<span
		class={cn(
			'grid size-8 shrink-0 place-items-center rounded-full text-sm font-semibold',
			done || now ? 'bg-primary text-primary-foreground' : 'bg-primary/10 text-primary-text',
			later && 'opacity-60'
		)}
	>
		{#if done}
			<CheckIcon class="size-5" /><span class="sr-only">{m.remote_step_done()}</span>
		{:else}
			{number}
		{/if}
	</span>
	<div class="grid min-w-0 flex-1 gap-1 self-center">
		<h3 class={cn('font-medium', later && 'text-muted-foreground')}>{title}</h3>
		{#if text}<p class="text-sm text-muted-foreground">{text}</p>{/if}
		{@render children?.()}
	</div>
</li>

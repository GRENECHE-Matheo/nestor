<script lang="ts">
	import type { Snippet } from 'svelte';

	import { Label } from '#lib/components/ui/label/index.js';
	import { m } from '#lib/paraglide/messages.js';

	import { TRIAL_DAYS, trialDaysText } from './trial.js';

	let {
		id,
		value = $bindable(),
		disabled = false,
		before
	}: {
		id: string;
		/** Days from now, or what one of the options before stands for. */
		value: number;
		disabled?: boolean;
		/** Other choices, shown first. */
		before?: Snippet;
	} = $props();
</script>

<div class="flex items-center justify-between gap-3">
	<Label for={id}>{m.trial_stops_itself()}</Label>
	<select
		{id}
		{disabled}
		bind:value
		class="h-10 max-w-3/5 min-w-0 rounded-md border border-input bg-background/60 px-3 text-sm shadow-xs outline-none focus-visible:ring-2 focus-visible:ring-ring"
	>
		{@render before?.()}
		{#each TRIAL_DAYS as days (days)}
			<option value={days}>{trialDaysText(days)}</option>
		{/each}
	</select>
</div>

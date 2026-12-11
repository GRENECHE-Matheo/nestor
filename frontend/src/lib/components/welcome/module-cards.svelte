<script lang="ts">
	import { MODULES } from '#lib/config/modules.js';
	import { CheckIcon } from '#lib/icons/index.js';
	import { m } from '#lib/paraglide/messages.js';
	import type { NestorModule } from '#lib/utils/interface-mode.svelte.js';

	// The module showcase: one card per module, added or not in a click. Used by the welcome assistant and the
	// preferences.
	let { chosen, onToggle }: { chosen: NestorModule[]; onToggle: (id: NestorModule, on: boolean) => void } = $props();
</script>

<div class="grid gap-3 sm:grid-cols-2">
	{#each MODULES as module (module.id)}
		{@const on = chosen.includes(module.id)}
		{@const Icon = module.icon}
		<button
			type="button"
			aria-pressed={on}
			onclick={() => onToggle(module.id, !on)}
			class="flex flex-col gap-3 rounded-2xl border p-4 text-left transition-colors focus-visible:ring-2 focus-visible:ring-ring focus-visible:outline-hidden {on
				? 'border-primary bg-primary/10'
				: 'border-border hover:border-primary/40 hover:bg-muted/40'}"
		>
			<span class="flex items-start justify-between gap-2">
				<span class="flex size-12 items-center justify-center rounded-2xl bg-primary/15 text-primary">
					<Icon class="size-6" />
				</span>
				<span
					class="flex items-center gap-1 rounded-full px-2.5 py-1 text-xs font-medium {on
						? 'bg-primary text-primary-foreground'
						: 'bg-muted text-muted-foreground'}"
				>
					{#if on}<CheckIcon class="size-3.5" />{m.modules_added()}{:else}{m.modules_add()}{/if}
				</span>
			</span>
			<span class="flex flex-col gap-1">
				<span class="font-medium">{module.title()}</span>
				<span class="text-sm text-muted-foreground">{module.text()}</span>
			</span>
		</button>
	{/each}
	<div class="flex items-center justify-center rounded-2xl border border-dashed p-4 text-center text-sm text-muted-foreground">
		{m.modules_more_soon()}
	</div>
</div>

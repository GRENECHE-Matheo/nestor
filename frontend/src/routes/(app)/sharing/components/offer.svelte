<script lang="ts">
	import Step from '#lib/components/guide-step.svelte';
	import Nestor from '#lib/components/nestor/nestor.svelte';
	import { Button } from '#lib/components/ui/button/index.js';
	import { ShieldCheckIcon } from '#lib/icons/index.js';
	import { m } from '#lib/paraglide/messages.js';

	let { busy, onStart }: { busy: boolean; onStart: () => void } = $props();
</script>

<section
	class="flex flex-col gap-5 rounded-2xl border border-primary/20 bg-linear-to-r from-primary/10 to-card/60 p-5 sm:flex-row sm:items-center mobile-layout:rounded-3xl mobile-layout:border-0"
	aria-labelledby="sharing-offer"
>
	<Nestor pose="wave" size={96} animate="hover" class="shrink-0 mobile-layout:mx-auto" />
	<div class="grid min-w-0 flex-1 gap-1.5 mobile-layout:text-center">
		<h2 id="sharing-offer" class="text-lg font-semibold">{m.sharing_offer_title()}</h2>
		<p class="text-sm text-muted-foreground">{m.sharing_offer_text()}</p>
	</div>
	<Button class="shrink-0 mobile-layout:h-11 mobile-layout:w-full" disabled={busy} onclick={onStart}>{m.sharing_add()}</Button>
</section>

<section class="flex flex-col gap-3" aria-labelledby="sharing-steps">
	<h2 id="sharing-steps" class="font-semibold">{m.sharing_steps()}</h2>
	<ol class="divide-y overflow-hidden rounded-2xl border bg-card mobile-layout:rounded-3xl mobile-layout:border-0">
		<Step number={1} title={m.sharing_step_folder()} text={m.sharing_step_folder_text()} />
		<Step number={2} title={m.sharing_step_people()} text={m.sharing_step_people_text()} />
		<Step number={3} title={m.sharing_step_open()} text={m.sharing_step_open_text()} />
	</ol>
	<p class="flex gap-2 text-sm text-muted-foreground">
		<ShieldCheckIcon class="mt-0.5 size-4 shrink-0 text-primary-text" />{m.sharing_offer_safe()}
	</p>
</section>

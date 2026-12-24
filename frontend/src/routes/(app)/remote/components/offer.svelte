<script lang="ts">
	import Step from '#lib/components/guide-step.svelte';
	import Nestor from '#lib/components/nestor/nestor.svelte';
	import { Button } from '#lib/components/ui/button/index.js';
	import { Spinner } from '#lib/components/ui/spinner/index.js';
	import { ShieldCheckIcon } from '#lib/icons/index.js';
	import { m } from '#lib/paraglide/messages.js';

	let { busy, onTurnOn }: { busy: boolean; onTurnOn: () => void } = $props();
</script>

<section
	class="flex flex-col gap-5 rounded-2xl border border-primary/20 bg-linear-to-r from-primary/10 to-card/60 p-5 sm:flex-row sm:items-center mobile-layout:rounded-3xl mobile-layout:border-0"
	aria-labelledby="remote-offer"
>
	<Nestor pose="wave" size={96} animate="hover" class="shrink-0 mobile-layout:mx-auto" />
	<div class="grid min-w-0 flex-1 gap-1.5 mobile-layout:text-center">
		<h2 id="remote-offer" class="text-lg font-semibold">{m.remote_offer_title()}</h2>
		<p class="text-sm text-muted-foreground">{m.remote_offer_text()}</p>
	</div>
	<Button class="shrink-0 mobile-layout:h-11 mobile-layout:w-full" disabled={busy} onclick={onTurnOn}>
		{#if busy}<Spinner />{/if}{m.remote_turn_on()}
	</Button>
</section>

<section class="flex flex-col gap-3" aria-labelledby="remote-steps">
	<h2 id="remote-steps" class="font-semibold">{m.remote_offer_steps()}</h2>
	<ol class="divide-y overflow-hidden rounded-2xl border bg-card mobile-layout:rounded-3xl mobile-layout:border-0">
		<Step number={1} title={m.remote_step_server()} text={m.remote_step_server_text()} />
		<Step number={2} title={m.remote_step_secure()} text={m.remote_step_secure_text()} />
		<Step number={3} title={m.remote_step_devices()} text={m.remote_step_devices_text()} />
	</ol>
	<p class="flex gap-2 text-sm text-muted-foreground">
		<ShieldCheckIcon class="mt-0.5 size-4 shrink-0 text-primary-text" />{m.remote_offer_service()}
	</p>
</section>

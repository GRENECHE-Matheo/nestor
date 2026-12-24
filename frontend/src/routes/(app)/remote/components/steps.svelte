<script lang="ts">
	import Step from '#lib/components/guide-step.svelte';
	import Nestor from '#lib/components/nestor/nestor.svelte';
	import Problem from '#lib/components/plain-problem.svelte';
	import { Button } from '#lib/components/ui/button/index.js';
	import { Spinner } from '#lib/components/ui/spinner/index.js';
	import { m } from '#lib/paraglide/messages.js';
	import type { RemoteAccess } from '#lib/types/remote-access.js';

	import OpenLink from './open-link.svelte';

	let { access, busy, onRetry, onTurnOff }: { access: RemoteAccess; busy: boolean; onRetry: () => void; onTurnOff: () => void } =
		$props();

	const securing = $derived(access.state === 'https' || access.state === 'certificate');

	// The network answers within seconds; past that, something is in the way.
	const slowAfter = 15_000;
	let slow = $state(false);
	$effect(() => {
		slow = false;
		if (access.state !== 'starting') return;
		const timer = setTimeout(() => (slow = true), slowAfter);
		return () => clearTimeout(timer);
	});
</script>

{#snippet waiting(text: string)}
	<p class="mt-1 flex items-center gap-2 text-sm text-muted-foreground" role="status"><Spinner />{text}</p>
{/snippet}

{#if access.state === 'failed'}
	<section class="flex flex-col items-center gap-3 rounded-2xl border p-8 text-center" role="alert">
		<Nestor pose="oops" size={96} />
		<p class="font-medium">{m.remote_failed()}</p>
		<p class="text-sm break-words text-muted-foreground">{access.problem}</p>
		<Button disabled={busy} onclick={onRetry}>{m.common_retry()}</Button>
	</section>
{:else}
	<ol class="divide-y overflow-hidden rounded-2xl border bg-card mobile-layout:rounded-3xl mobile-layout:border-0">
		{#if securing}
			<Step number={1} title={m.remote_step_server()} text={access.account} done />
			<Step number={2} title={m.remote_step_secure()} now>
				{#if access.state === 'https'}
					<OpenLink url={access.actionUrl} label={m.remote_https()} text={m.remote_https_text()} />
				{:else}
					{@render waiting(m.remote_certificate())}
					{#if access.problem}<Problem text={m.remote_retrying()} details={access.problem} />{/if}
				{/if}
			</Step>
		{:else}
			<Step number={1} title={m.remote_step_server()} now>
				{#if access.state === 'signIn'}
					<OpenLink url={access.actionUrl} label={m.remote_sign_in()} text={m.remote_sign_in_text()} />
				{:else if access.state === 'approval'}
					<OpenLink url={access.actionUrl} label={m.remote_approve()} text={m.remote_approve_text()} />
				{:else}
					{@render waiting(m.remote_starting())}
					{#if slow}<Problem text={m.remote_starting_slow()} details={access.problem} />{/if}
				{/if}
			</Step>
			<Step number={2} title={m.remote_step_secure()} text={m.remote_step_secure_text()} later />
		{/if}
		<Step number={3} title={m.remote_step_devices()} text={m.remote_step_devices_text()} later />
	</ol>
{/if}

<Button variant="ghost" class="self-center" disabled={busy} onclick={onTurnOff}>
	{access.linked ? m.remote_turn_off() : m.common_cancel()}
</Button>

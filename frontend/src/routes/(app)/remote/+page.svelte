<script lang="ts">
	import { createQuery, useQueryClient } from '@tanstack/svelte-query';
	import { toast } from 'svelte-sonner';

	import { openConfirmDialog } from '#lib/components/confirm-dialog/index.js';
	import Nestor from '#lib/components/nestor/nestor.svelte';
	import { Button } from '#lib/components/ui/button/index.js';
	import { Skeleton } from '#lib/components/ui/skeleton/index.js';
	import { m } from '#lib/paraglide/messages.js';
	import { queryKeys } from '#lib/query/query-keys.js';
	import { remoteAccessQuery } from '#lib/query/remote-access.js';
	import { remoteAccessService } from '#lib/services/remote-access-service.js';
	import { privateAddress } from '#lib/stores/private-address.svelte.js';
	import type { RemoteAccess } from '#lib/types/remote-access.js';
	import { extractApiErrorMessage } from '#lib/utils/api.js';
	import { tryCatch } from '#lib/utils/try-catch.js';

	import Offer from './components/offer.svelte';
	import Ready from './components/ready.svelte';
	import Steps from './components/steps.svelte';

	const queryClient = useQueryClient();
	const query = createQuery(() => remoteAccessQuery());
	const access = $derived(query.data);

	let busy = $state(false);

	async function run(action: () => Promise<RemoteAccess>) {
		busy = true;
		await queryClient.cancelQueries({ queryKey: queryKeys.remoteAccess.all });
		const { data, error } = await tryCatch(action());
		busy = false;
		if (error) {
			toast.error(m.common_action_failed(), { description: extractApiErrorMessage(error) });
			return;
		}
		queryClient.setQueryData(queryKeys.remoteAccess.all, data);
	}

	const turnOff = () =>
		openConfirmDialog({
			title: m.remote_turn_off(),
			message: privateAddress.here ? m.remote_turn_off_here() : m.remote_turn_off_text(),
			confirm: {
				label: m.remote_turn_off(),
				destructive: true,
				button: 'stop',
				action: () => run(() => remoteAccessService.disconnect())
			}
		});
</script>

<div class="mx-auto flex w-full max-w-4xl flex-col gap-6 mobile-layout:gap-4">
	<header>
		<h1 class="text-2xl font-semibold tracking-tight md:text-3xl mobile-layout:hidden">{m.remote_title()}</h1>
		<p class="mt-1 text-sm text-muted-foreground">{m.remote_subtitle()}</p>
	</header>

	{#if query.isPending}
		<Skeleton class="h-40 w-full" />
		<Skeleton class="h-56 w-full" />
	{:else if !access}
		<div class="flex flex-col items-center gap-3 rounded-2xl border p-8 text-center" role="alert">
			<Nestor pose="oops" size={96} />
			<p class="font-medium">{m.remote_unavailable()}</p>
			<p class="text-sm text-muted-foreground">{extractApiErrorMessage(query.error)}</p>
			<Button variant="outline" onclick={() => query.refetch()}>{m.common_retry()}</Button>
		</div>
	{:else if access.state === 'off'}
		<Offer {busy} onTurnOn={() => run(() => remoteAccessService.connect())} />
	{:else if access.state === 'ready'}
		<Ready
			{access}
			{busy}
			onApps={(apps) => run(() => remoteAccessService.setApps(apps))}
			onRenew={() => run(() => remoteAccessService.renew())}
			onTurnOff={turnOff}
		/>
	{:else}
		<Steps
			{access}
			{busy}
			onRetry={() => run(() => remoteAccessService.connect())}
			onTurnOff={access.linked ? turnOff : () => run(() => remoteAccessService.disconnect())}
		/>
	{/if}
</div>

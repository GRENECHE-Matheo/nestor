<script lang="ts">
	import { goto, invalidateAll } from '$app/navigation';
	import { resolve } from '$app/paths';
	import { page } from '$app/state';
	import type { ResolvedPathname } from '$app/types';

	import { ArcaneButton } from '#lib/components/arcane-button/index.js';
	import Nestor from '#lib/components/nestor/nestor.svelte';
	import * as Empty from '#lib/components/ui/empty/index.js';
	import { m } from '#lib/paraglide/messages.js';
	import { environmentStore, LOCAL_DOCKER_ENVIRONMENT_ID } from '#lib/stores/environment.store.svelte.js';

	/** What went wrong on the current page, unless the props say it. */
	let {
		status = page.status,
		message = status === 404 ? m.error_page_missing() : (page.error?.message ?? m.error_generic()),
		title = status === 404 ? m.error_not_found() : m.error_generic(),
		actionHref = resolve('/(app)/home'),
		actionLabel = m.error_go_home()
	}: {
		status?: number;
		message?: string;
		title?: string;
		actionHref?: ResolvedPathname;
		actionLabel?: string;
	} = $props();

	const environment = $derived(environmentStore.available.find((env) => env.id === page.url.searchParams.get('env')));

	const agentUnreachable = $derived.by(() => {
		const lowerMessage = message.toLowerCase();
		const connectionTerms = [
			'error during connect:',
			'agent is not connected',
			'no active tunnel for environment',
			'tunnel connection closed',
			'proxy request failed'
		];
		return connectionTerms.some((term) => lowerMessage.includes(term));
	});
	const agent = $derived(agentUnreachable && environment?.id !== LOCAL_DOCKER_ENVIRONMENT_ID ? environment : undefined);
	const canRetry = $derived(status !== 403 && status !== 404);
	let retrying = $state(false);

	async function retry() {
		retrying = true;
		await invalidateAll();
		retrying = false;
	}
</script>

<div class="grid h-full min-h-96 place-items-center px-6">
	<Empty.Root>
		<Empty.Header>
			<Empty.Media>
				<Nestor pose="oops" size={128} />
			</Empty.Media>
			<Empty.Title role="heading" aria-level={1}>
				{agent ? m.error_connection_remote_environment({ name: agent.name }) : title}
			</Empty.Title>
			<Empty.Description class="whitespace-pre-line">
				{agent ? m.error_connection_remote_environment_desc({ name: agent.name, url: agent.apiUrl }) : message}
			</Empty.Description>
		</Empty.Header>
		<Empty.Content>
			<div class="flex flex-wrap justify-center gap-3">
				{#if canRetry}
					<ArcaneButton action="refresh" customLabel={m.common_retry()} loading={retrying} onclick={retry} />
				{/if}
				<ArcaneButton action="base" customLabel={actionLabel} onclick={() => goto(actionHref)} />
			</div>
		</Empty.Content>
	</Empty.Root>
</div>

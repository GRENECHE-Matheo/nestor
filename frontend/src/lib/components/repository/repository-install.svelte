<script lang="ts">
	import { createMutation } from '@tanstack/svelte-query';

	import InstallDialog from '#lib/components/install/install-dialog.svelte';
	import { installContext } from '#lib/components/install/install.js';
	import Nestor from '#lib/components/nestor/nestor.svelte';
	import { Button } from '#lib/components/ui/button/index.js';
	import { Input } from '#lib/components/ui/input/index.js';
	import { Label } from '#lib/components/ui/label/index.js';
	import { Spinner } from '#lib/components/ui/spinner/index.js';
	import { m } from '#lib/paraglide/messages.js';
	import { gitRepositoryService } from '#lib/services/git-repository-service.js';
	import { installService } from '#lib/services/install-service.js';
	import { LOCAL_DOCKER_ENVIRONMENT_ID } from '#lib/stores/environment.store.svelte.js';
	import type { AppReference, InstallSource, RepositoryPlan } from '#lib/types/install.js';
	import { extractApiErrorMessage } from '#lib/utils/api.js';
	import { hasPermission } from '#lib/utils/auth.js';

	import RepositoryAbout from './repository-about.svelte';
	import { sameRepository, shownAddress } from './repository.js';

	let { open = $bindable(false), onRestore }: { open?: boolean; onRestore: (app: AppReference) => void } = $props();

	let address = $state('');
	let token = $state('');
	let refused = $state.raw<RepositoryPlan>();
	let source = $state.raw<InstallSource>();
	const canSaveAccess = $derived(hasPermission('git-repositories:create', LOCAL_DOCKER_ENVIRONMENT_ID));

	function toSource(plan: RepositoryPlan, from: string): InstallSource {
		return {
			key: `${plan.repository.url}#${plan.repository.commit.hash}:${plan.repository.file}`,
			name: plan.name,
			repository: plan.repository,
			plan: () => Promise.resolve(plan),
			install: (context, answers, ports, anotherCopy) =>
				installService.installRepository(from, plan, context, answers, ports, anotherCopy)
		};
	}

	const read = createMutation(() => ({
		mutationFn: async ({ from, file }: { from: string; file?: string }) => ({
			from,
			plan: await installService.planRepository(from, installContext(), file)
		}),
		onSuccess: ({ plan, from }) => {
			refused = plan.obstacle ? plan : undefined;
			if (!plan.obstacle) source = toSource(plan, from);
		}
	}));

	// A private repository is read with an access of its own, that Nestor keeps encrypted.
	const save = createMutation(() => ({
		mutationFn: async ({ url }: { url: string; from: string }) => {
			const access = {
				authType: 'http' as const,
				// The sites accept any name with a token, save this one, which wants its own.
				username: url.startsWith('https://bitbucket.org/') ? 'x-token-auth' : 'git',
				token: token.trim(),
				enabled: true
			};
			const name = shownAddress({ url });
			const saved = await gitRepositoryService.getRepositories({ search: name, pagination: { page: 1, limit: 100 } });
			const former = saved.data.find((repository) => sameRepository(repository.url, url));
			if (former) return gitRepositoryService.updateRepository(former.id, access);
			return gitRepositoryService.createRepository({ name, url, ...access });
		},
		onSuccess: (_, { from }) => {
			token = '';
			read.mutate({ from });
		}
	}));

	const from = $derived(address.trim());
	const busy = $derived(read.isPending || save.isPending);
	const error = $derived(save.error ?? read.error);
	const askToken = $derived(refused?.obstacle === 'access' && canSaveAccess);
	const obstacle = $derived.by(() => {
		switch (refused?.obstacle) {
			case 'address':
				return /\/\/[^/]*@/.test(from) ? m.repository_obstacle_password() : m.repository_obstacle_address();
			case 'access':
				return canSaveAccess ? m.repository_obstacle_access() : m.repository_obstacle_access_ask();
			case 'branch':
				return m.repository_obstacle_branch();
			case 'nothing':
				return m.repository_obstacle_nothing();
			case 'unsupported':
				return m.repository_obstacle_unsupported();
			default:
				return '';
		}
	});

	function submit() {
		if (!from || busy) return;
		if (askToken && token.trim() && refused) save.mutate({ url: refused.repository.url, from });
		else read.mutate({ from });
	}
</script>

<InstallDialog bind:open {source} {busy} title={m.repository_install()} {onRestore}>
	{#snippet choose()}
		<form
			class="grid gap-4"
			onsubmit={(event) => {
				event.preventDefault();
				submit();
			}}
		>
			<div class="flex items-center gap-3">
				<Nestor pose={busy ? 'work' : 'idle'} size={64} class="shrink-0" />
				<p class="text-sm text-muted-foreground">{m.repository_intro()}</p>
			</div>
			<div class="grid gap-1.5">
				<Label for="repository-address">{m.repository_address()}</Label>
				<Input
					id="repository-address"
					bind:value={address}
					placeholder="https://github.com/example/app"
					inputmode="url"
					maxlength={500}
					autocomplete="off"
					autocapitalize="off"
					spellcheck={false}
					required
					disabled={busy}
					oninput={() => (refused = undefined)}
				/>
				<p class="text-xs text-muted-foreground">{m.repository_address_hint()}</p>
			</div>
			{#if obstacle || error}
				<div role="alert" class="grid gap-1 text-sm">
					<p class="text-destructive">{obstacle || extractApiErrorMessage(error)}</p>
					{#if refused?.obstacle === 'unsupported' && refused.reason}
						<p class="text-xs wrap-anywhere text-muted-foreground">{refused.reason}</p>
					{/if}
				</div>
			{/if}
			{#if askToken}
				<div class="grid gap-1.5">
					<Label for="repository-token">{m.install_question_token()}</Label>
					<Input id="repository-token" type="password" bind:value={token} autocomplete="off" disabled={busy} />
					<p class="text-xs text-muted-foreground">{m.repository_token_hint()}</p>
				</div>
			{/if}
			<div class="flex justify-end gap-2">
				<Button type="button" variant="ghost" onclick={() => (open = false)}>{m.common_cancel()}</Button>
				<Button type="submit" disabled={!from || busy}>
					{#if busy}<Spinner />{/if}{refused ? m.common_retry() : m.common_continue()}
				</Button>
			</div>
		</form>
	{/snippet}
	{#snippet about()}
		{#if source?.repository}
			<RepositoryAbout
				repository={source.repository}
				disabled={read.isPending}
				onFile={(file) => read.mutateAsync({ from, file }).catch(() => undefined)}
			/>
			{#if refused || read.isError}
				<p role="alert" class="text-sm text-destructive">
					{refused ? m.repository_file_refused() : extractApiErrorMessage(read.error)}
				</p>
			{/if}
		{/if}
	{/snippet}
</InstallDialog>

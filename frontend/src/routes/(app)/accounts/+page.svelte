<script lang="ts">
	import { createQuery } from '@tanstack/svelte-query';

	import Nestor from '#lib/components/nestor/nestor.svelte';
	import { Button } from '#lib/components/ui/button/index.js';
	import { Skeleton } from '#lib/components/ui/skeleton/index.js';
	import { useAppChoices } from '#lib/hooks/use-app-choices.svelte.js';
	import { AddIcon } from '#lib/icons/index.js';
	import { m } from '#lib/paraglide/messages.js';
	import { accountListQuery } from '#lib/query/users.js';
	import userStore from '#lib/stores/user-store.svelte.js';
	import type { User } from '#lib/types/user.js';
	import { accountName } from '#lib/utils/account-access.js';
	import { extractApiErrorMessage } from '#lib/utils/api.js';

	import AccountRow from './components/account-row.svelte';
	import AccountSheet from './components/account-sheet.svelte';
	import AddAccountDialog from './components/add-account-dialog.svelte';
	import NewPasswordDialog from './components/new-password-dialog.svelte';

	const query = createQuery(() => accountListQuery());
	const choices = useAppChoices();
	const isYou = (user: User) => user.id === userStore.current?.id;
	// You first, then by name.
	const users = $derived(
		(query.data?.data ?? []).toSorted(
			(one, other) => Number(isYou(other)) - Number(isYou(one)) || accountName(one).localeCompare(accountName(other))
		)
	);

	let adding = $state(false);
	let chosen = $state<string>();
	let open = $state(false);
	let givingPassword = $state(false);
	const shown = $derived(users.find((user) => user.id === chosen));
</script>

<div class="mx-auto flex w-full max-w-4xl flex-col gap-6 mobile-layout:gap-4">
	<header class="flex flex-wrap items-end justify-between gap-4">
		<div class="min-w-0 flex-1 basis-72">
			<h1 class="text-2xl font-semibold tracking-tight md:text-3xl mobile-layout:hidden">{m.accounts_title()}</h1>
			<p class="mt-1 text-sm text-muted-foreground">{m.accounts_subtitle()}</p>
		</div>
		<Button class="mobile-layout:h-11 mobile-layout:w-full" disabled={!query.data} onclick={() => (adding = true)}>
			<AddIcon class="size-4" />{m.accounts_add()}
		</Button>
	</header>

	{#if query.isPending}
		<Skeleton class="h-48 w-full" />
	{:else if !query.data}
		<div class="flex flex-col items-center gap-3 rounded-2xl border p-8 text-center" role="alert">
			<Nestor pose="oops" size={96} />
			<p class="font-medium">{m.accounts_unavailable()}</p>
			<p class="text-sm text-muted-foreground">{extractApiErrorMessage(query.error)}</p>
			<Button variant="outline" onclick={() => query.refetch()}>{m.common_retry()}</Button>
		</div>
	{:else}
		<ul
			class="divide-y overflow-hidden rounded-2xl border bg-card mobile-layout:rounded-3xl mobile-layout:border-0 mobile-layout:bg-(--m3-surface-container)"
		>
			{#each users as user (user.id)}
				<li>
					<AccountRow
						{user}
						apps={choices.list}
						you={isYou(user)}
						onOpen={() => {
							chosen = user.id;
							open = true;
						}}
					/>
				</li>
			{/each}
		</ul>
		{#if users.length === 1}
			<p class="text-center text-sm text-muted-foreground">{m.accounts_alone()}</p>
		{/if}
	{/if}
</div>

{#if adding}
	<AddAccountDialog bind:open={adding} {users} apps={choices.list} loadingApps={choices.pending} />
{/if}
{#if shown}
	{#key open}
		<AccountSheet
			bind:open
			user={shown}
			apps={choices.list}
			loadingApps={choices.pending}
			you={isYou(shown)}
			onNewPassword={() => {
				open = false;
				givingPassword = true;
			}}
		/>
	{/key}
	{#if givingPassword}
		<NewPasswordDialog bind:open={givingPassword} user={shown} />
	{/if}
{/if}

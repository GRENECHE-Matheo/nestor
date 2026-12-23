<script lang="ts">
	import { useQueryClient } from '@tanstack/svelte-query';

	import { Button } from '#lib/components/ui/button/index.js';
	import * as ResponsiveDialog from '#lib/components/ui/responsive-dialog/index.js';
	import { Spinner } from '#lib/components/ui/spinner/index.js';
	import { m } from '#lib/paraglide/messages.js';
	import { queryKeys } from '#lib/query/query-keys.js';
	import { userService } from '#lib/services/user-service.js';
	import settingsStore from '#lib/stores/config-store.svelte.js';
	import type { User } from '#lib/types/user.js';
	import { accountName, easyPassword } from '#lib/utils/account-access.js';
	import { extractApiErrorMessage } from '#lib/utils/api.js';
	import { tryCatch } from '#lib/utils/try-catch.js';

	import PasswordField from './password-field.svelte';
	import SignInCard from './sign-in-card.svelte';

	let { open = $bindable(false), user }: { open?: boolean; user: User } = $props();

	const queryClient = useQueryClient();

	let password = $state(easyPassword(settingsStore.current?.authPasswordMinLength ?? 12));
	let temporary = $state(true);
	let saving = $state(false);
	let saved = $state(false);
	let problem = $state('');

	async function submit(event: SubmitEvent) {
		event.preventDefault();
		saving = true;
		problem = '';
		const { error } = await tryCatch(userService.update(user.id, { password, requiresPasswordChange: temporary }));
		saving = false;
		if (error) {
			problem = extractApiErrorMessage(error);
			return;
		}
		saved = true;
		await queryClient.invalidateQueries({ queryKey: queryKeys.users.all });
	}
</script>

<ResponsiveDialog.Root
	bind:open
	title={m.accounts_new_password_title({ name: accountName(user) })}
	contentClass="sm:max-w-lg"
	dismissible={!saving && !saved}
>
	{#if saved}
		<div class="flex flex-col gap-3 py-4">
			<SignInCard username={user.username} {password} />
		</div>
	{:else}
		<form id="new-password-form" onsubmit={submit} class="flex flex-col gap-5 py-4">
			<PasswordField bind:password bind:temporary disabled={saving} />
			{#if problem}
				<p class="text-sm text-destructive" role="alert">{problem}</p>
			{/if}
		</form>
	{/if}

	{#snippet footer()}
		{#if saved}
			<Button onclick={() => (open = false)}>{m.common_done()}</Button>
		{:else}
			<div class="flex justify-end gap-2">
				<Button variant="ghost" disabled={saving} onclick={() => (open = false)}>{m.common_cancel()}</Button>
				<Button type="submit" form="new-password-form" disabled={saving}>
					{#if saving}<Spinner />{/if}
					{m.common_save()}
				</Button>
			</div>
		{/if}
	{/snippet}
</ResponsiveDialog.Root>

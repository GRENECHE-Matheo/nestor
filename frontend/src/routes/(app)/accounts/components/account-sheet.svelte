<script lang="ts">
	import { resolve } from '$app/paths';
	import { useQueryClient } from '@tanstack/svelte-query';
	import { untrack } from 'svelte';
	import { toast } from 'svelte-sonner';

	import { openConfirmDialog } from '#lib/components/confirm-dialog/index.js';
	import { Button } from '#lib/components/ui/button/index.js';
	import * as Sheet from '#lib/components/ui/sheet/index.js';
	import { Spinner } from '#lib/components/ui/spinner/index.js';
	import type { AppChoices } from '#lib/hooks/use-app-choices.svelte.js';
	import { m } from '#lib/paraglide/messages.js';
	import { queryKeys } from '#lib/query/query-keys.js';
	import { roleService } from '#lib/services/role-service.js';
	import { userService } from '#lib/services/user-service.js';
	import type { User } from '#lib/types/user.js';
	import { accountName, keepsOtherAccess, readAccess, toAssignments, type AccountAccess } from '#lib/utils/account-access.js';
	import { extractApiErrorMessage } from '#lib/utils/api.js';
	import { tryCatch } from '#lib/utils/try-catch.js';

	import AccessPicker from './access-picker.svelte';
	import AccountAvatar from './account-avatar.svelte';

	let {
		open = $bindable(false),
		user,
		choices,
		you,
		onNewPassword
	}: {
		open?: boolean;
		user: User;
		choices: AppChoices;
		you: boolean;
		onNewPassword: () => void;
	} = $props();

	const queryClient = useQueryClient();
	const name = $derived(accountName(user));
	const saved = $derived(readAccess(user));
	let access = $state<AccountAccess | undefined>(
		untrack(() => {
			if (saved === 'custom') return undefined;
			return saved === 'none' ? { level: 'open', apps: [] } : saved;
		})
	);
	let saving = $state(false);
	let problem = $state('');

	const outside = $derived(!!user.oidcSubjectId || !!user.ldapId);
	const same = (one: AccountAccess, other: AccountAccess) =>
		JSON.stringify(toAssignments(one)) === JSON.stringify(toAssignments(other));
	const changed = $derived(!!access && (typeof saved === 'string' || !same(access, saved)));
	const missingApps = $derived(!!access && access.level !== 'admin' && access.apps.length === 0);

	async function save() {
		if (!access) return;
		saving = true;
		problem = '';
		const { error } = await tryCatch(roleService.setUserAssignments(user.id, { assignments: toAssignments(access) }));
		if (error) {
			problem = extractApiErrorMessage(error);
		} else {
			if (keepsOtherAccess(user)) toast.warning(m.accounts_saved_kept());
			else toast.success(m.accounts_saved());
			open = false;
		}
		await queryClient.invalidateQueries({ queryKey: queryKeys.users.all });
		saving = false;
	}

	function remove() {
		openConfirmDialog({
			title: m.accounts_delete_title({ name }),
			message: m.accounts_delete_text(),
			confirm: {
				label: m.common_delete(),
				destructive: true,
				action: async () => {
					const { error } = await tryCatch(userService.delete(user.id));
					if (error) {
						toast.error(m.accounts_delete_failed({ name }), { description: extractApiErrorMessage(error) });
						return;
					}
					toast.success(m.accounts_deleted());
					open = false;
					await queryClient.invalidateQueries({ queryKey: queryKeys.users.all });
				}
			}
		});
	}
</script>

<Sheet.Root bind:open>
	<Sheet.Content class="flex w-full flex-col overflow-hidden sm:max-w-lg">
		<Sheet.Header>
			<div class="flex items-center gap-3 pr-6">
				<AccountAvatar {user} />
				<div class="min-w-0">
					<Sheet.Title><span class="block truncate">{name}</span></Sheet.Title>
					<Sheet.Description>
						<span class="block truncate">{m.accounts_login()}{m.colon()} {user.username}</span>
					</Sheet.Description>
				</div>
			</div>
		</Sheet.Header>

		<div class="flex min-h-0 flex-1 flex-col gap-6 overflow-y-auto px-4 pt-2 pb-6">
			{#if you}
				<p class="text-sm text-muted-foreground">{m.accounts_yours()}</p>
				<Button variant="outline" class="mobile-layout:h-11" href={resolve('/(app)/account')}>{m.accounts_profile()}</Button>
			{:else}
				{#if saved === 'custom' || keepsOtherAccess(user)}
					<div class="flex flex-col items-start gap-2 rounded-xl border p-3 text-sm">
						<p>{keepsOtherAccess(user) ? m.accounts_custom_kept() : m.accounts_custom()}</p>
						<Button size="sm" variant="outline" href={resolve('/(app)/system/users')}>{m.accounts_open_advanced()}</Button>
					</div>
				{/if}
				<AccessPicker bind:value={access} {choices} disabled={saving} />

				<section class="flex flex-col items-start gap-2 border-t pt-5">
					<h3 class="text-sm font-medium">{m.accounts_forgot()}</h3>
					{#if outside}
						<p class="text-sm text-muted-foreground">{m.accounts_password_service()}</p>
					{:else}
						<p class="text-sm text-muted-foreground">{m.accounts_forgot_text()}</p>
						<Button variant="outline" class="mobile-layout:h-11" onclick={onNewPassword}>{m.accounts_new_password()}</Button>
					{/if}
				</section>

				{#if user.canDelete}
					<section class="border-t pt-5">
						<Button variant="destructive" class="mobile-layout:h-11" onclick={remove}>{m.accounts_delete()}</Button>
					</section>
				{/if}
			{/if}
		</div>

		{#if changed}
			<div class="flex flex-col gap-3 border-t p-4">
				{#if problem}
					<p class="text-sm text-destructive" role="alert">{problem}</p>
				{:else if missingApps}
					<p class="text-sm text-muted-foreground">{m.accounts_apps_required()}</p>
				{/if}
				<Button class="w-full mobile-layout:h-11" disabled={saving || missingApps} onclick={save}>
					{#if saving}<Spinner />{/if}
					{m.common_save()}
				</Button>
			</div>
		{/if}
	</Sheet.Content>
</Sheet.Root>

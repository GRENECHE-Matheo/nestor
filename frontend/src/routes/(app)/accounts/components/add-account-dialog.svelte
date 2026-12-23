<script lang="ts">
	import { useQueryClient } from '@tanstack/svelte-query';

	import { Button } from '#lib/components/ui/button/index.js';
	import { Input } from '#lib/components/ui/input/index.js';
	import { Label } from '#lib/components/ui/label/index.js';
	import * as ResponsiveDialog from '#lib/components/ui/responsive-dialog/index.js';
	import { Spinner } from '#lib/components/ui/spinner/index.js';
	import type { AppChoice } from '#lib/hooks/use-app-choices.svelte.js';
	import { m } from '#lib/paraglide/messages.js';
	import { queryKeys } from '#lib/query/query-keys.js';
	import { roleService } from '#lib/services/role-service.js';
	import { userService } from '#lib/services/user-service.js';
	import settingsStore from '#lib/stores/config-store.svelte.js';
	import type { User } from '#lib/types/user.js';
	import { easyPassword, loginFrom, toAssignments, type AccountAccess } from '#lib/utils/account-access.js';
	import { extractApiErrorMessage } from '#lib/utils/api.js';
	import { tryCatch } from '#lib/utils/try-catch.js';

	import AccessPicker from './access-picker.svelte';
	import PasswordField from './password-field.svelte';
	import SignInCard from './sign-in-card.svelte';

	let {
		open = $bindable(false),
		users,
		apps,
		loadingApps
	}: { open?: boolean; users: User[]; apps: AppChoice[]; loadingApps: boolean } = $props();

	const queryClient = useQueryClient();

	let name = $state('');
	let typedLogin = $state<string>();
	let password = $state(easyPassword(settingsStore.current?.authPasswordMinLength ?? 12));
	let temporary = $state(true);
	let access = $state<AccountAccess | undefined>({ level: 'open', apps: [] });

	let saving = $state(false);
	let problem = $state('');
	let created = $state<{ username: string; password: string; hasAccess: boolean }>();

	const taken = $derived(new Set(users.map((user) => user.username.toLowerCase())));
	const suggested = $derived.by(() => {
		const base = loginFrom(name);
		if (!base) return '';
		let candidate = base;
		for (let number = 2; taken.has(candidate); number++) candidate = `${base}-${number}`;
		return candidate;
	});
	const login = $derived((typedLogin ?? suggested).trim());
	const loginProblem = $derived.by(() => {
		if (login.includes('@')) return m.users_username_no_at();
		if (taken.has(login.toLowerCase())) return m.accounts_login_taken();
		return '';
	});
	const missingApps = $derived(!!access && access.level !== 'admin' && access.apps.length === 0);
	const ready = $derived(!!name.trim() && !!login && !loginProblem && !!access && !missingApps && !saving);

	async function submit(event: SubmitEvent) {
		event.preventDefault();
		if (!ready || !access) return;
		saving = true;
		problem = '';
		const account = await tryCatch(
			userService.create({ username: login, password, displayName: name.trim(), requiresPasswordChange: temporary })
		);
		if (account.error) {
			problem = extractApiErrorMessage(account.error);
			saving = false;
			return;
		}
		const assigned = await tryCatch(roleService.setUserAssignments(account.data.id, { assignments: toAssignments(access) }));
		created = { username: login, password, hasAccess: !assigned.error };
		saving = false;
		await queryClient.invalidateQueries({ queryKey: queryKeys.users.all });
	}
</script>

<ResponsiveDialog.Root
	bind:open
	title={created ? m.accounts_ready_title({ name: name.trim() }) : m.accounts_add()}
	contentClass="sm:max-w-lg"
	dismissible={!saving && !created}
>
	{#if created}
		<div class="flex flex-col gap-3 py-4">
			{#if !created.hasAccess}
				<p class="rounded-xl border border-warning/40 bg-warning/5 p-3 text-sm" role="alert">{m.accounts_no_access_saved()}</p>
			{/if}
			<SignInCard username={created.username} password={created.password} />
		</div>
	{:else}
		<form id="account-form" onsubmit={submit} class="flex flex-col gap-5 py-4">
			<div class="flex flex-col gap-1.5">
				<Label for="account-name">{m.accounts_name()}</Label>
				<Input id="account-name" bind:value={name} maxlength={255} required autocomplete="off" disabled={saving} />
			</div>
			<div class="flex flex-col gap-1.5">
				<Label for="account-login">{m.accounts_login()}</Label>
				<Input
					id="account-login"
					bind:value={() => typedLogin ?? suggested, (value) => (typedLogin = value)}
					maxlength={255}
					required
					autocomplete="off"
					autocapitalize="none"
					spellcheck="false"
					aria-invalid={!!loginProblem}
					aria-describedby={loginProblem ? 'account-login-problem' : undefined}
					disabled={saving}
				/>
				{#if loginProblem}
					<p id="account-login-problem" class="text-xs text-destructive" role="alert">{loginProblem}</p>
				{/if}
			</div>
			<PasswordField bind:password bind:temporary disabled={saving} />
			<AccessPicker bind:value={access} {apps} loading={loadingApps} disabled={saving} />
		</form>
	{/if}

	{#snippet footer()}
		{#if created}
			<Button onclick={() => (open = false)}>{m.common_done()}</Button>
		{:else}
			<div class="flex w-full flex-col gap-3">
				{#if problem}
					<p class="text-sm text-destructive" role="alert">{problem}</p>
				{:else if name.trim() && missingApps}
					<p class="text-sm text-muted-foreground">{m.accounts_apps_required()}</p>
				{/if}
				<div class="flex justify-end gap-2">
					<Button variant="ghost" disabled={saving} onclick={() => (open = false)}>{m.common_cancel()}</Button>
					<Button type="submit" form="account-form" disabled={!ready}>
						{#if saving}<Spinner />{/if}
						{m.accounts_create()}
					</Button>
				</div>
			</div>
		{/if}
	{/snippet}
</ResponsiveDialog.Root>

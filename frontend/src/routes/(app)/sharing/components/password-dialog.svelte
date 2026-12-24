<script lang="ts">
	import EasyPasswordField from '#lib/components/easy-password-field.svelte';
	import PassOnCard from '#lib/components/pass-on-card.svelte';
	import { Button } from '#lib/components/ui/button/index.js';
	import * as ResponsiveDialog from '#lib/components/ui/responsive-dialog/index.js';
	import { Spinner } from '#lib/components/ui/spinner/index.js';
	import { m } from '#lib/paraglide/messages.js';
	import type { FileSharing, FileSharingChange } from '#lib/types/file-sharing.js';
	import { easyPassword } from '#lib/utils/account-access.js';
	import { MIN_SHARE_PASSWORD } from '#lib/utils/file-sharing.js';

	let {
		open = $bindable(false),
		person,
		sharing,
		save
	}: {
		open?: boolean;
		person: string;
		sharing: FileSharing;
		save: (change: FileSharingChange) => Promise<string>;
	} = $props();

	const atOpening = () => sharing;
	const { shares, people, revision } = atOpening();

	let password = $state(easyPassword(MIN_SHARE_PASSWORD));
	let saving = $state(false);
	let saved = $state(false);
	let problem = $state('');

	async function submit(event: SubmitEvent) {
		event.preventDefault();
		saving = true;
		problem = await save({
			revision,
			shares,
			people: people.map((name) => (name === person ? { name, password } : { name }))
		});
		saving = false;
		saved = !problem;
	}
</script>

<ResponsiveDialog.Root
	bind:open
	title={m.accounts_new_password_title({ name: person })}
	contentClass="sm:max-w-lg"
	dismissible={!saving && !saved}
>
	{#if saved}
		<div class="flex flex-col gap-3 py-4">
			<PassOnCard
				title={m.sharing_title()}
				note={m.sharing_ready_text()}
				lines={[
					{ label: m.accounts_login(), value: person },
					{ label: m.common_password(), value: password }
				]}
			/>
		</div>
	{:else}
		<form id="share-password-form" onsubmit={submit} class="flex flex-col gap-5 py-4">
			<EasyPasswordField
				bind:password
				minLength={MIN_SHARE_PASSWORD}
				rules={m.password_requirements_min_length({ length: MIN_SHARE_PASSWORD })}
				disabled={saving}
			/>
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
				<Button type="submit" form="share-password-form" disabled={saving || password.length < MIN_SHARE_PASSWORD}>
					{#if saving}<Spinner />{/if}
					{m.common_save()}
				</Button>
			</div>
		{/if}
	{/snippet}
</ResponsiveDialog.Root>

<script lang="ts" module>
	import type { ShareLevel } from '#lib/utils/file-sharing.js';

	export type NewPerson = { name: string; password: string; level: ShareLevel };
</script>

<script lang="ts">
	import EasyPasswordField from '#lib/components/easy-password-field.svelte';
	import { Button } from '#lib/components/ui/button/index.js';
	import { Input } from '#lib/components/ui/input/index.js';
	import { Label } from '#lib/components/ui/label/index.js';
	import * as Select from '#lib/components/ui/select/index.js';
	import { AddIcon } from '#lib/icons/index.js';
	import { m } from '#lib/paraglide/messages.js';
	import { getLocale } from '#lib/paraglide/runtime.js';
	import { easyPassword } from '#lib/utils/account-access.js';
	import { MIN_SHARE_PASSWORD } from '#lib/utils/file-sharing.js';

	/** Who opens a folder, and whether they can change what is inside. */
	let {
		people,
		levels = $bindable(),
		added = $bindable(),
		login,
		problem,
		apps,
		disabled
	}: {
		people: string[];
		levels: Record<string, ShareLevel>;
		/** Someone who is not known yet. */
		added?: NewPerson;
		/** What they will type to sign in. */
		login: string;
		problem: string;
		/** Apps that keep their files in this folder. */
		apps: string[];
		disabled: boolean;
	} = $props();

	const id = $props.id();
	const LABELS: Record<ShareLevel, string> = {
		none: m.sharing_level_none(),
		read: m.sharing_level_read(),
		write: m.sharing_level_write()
	};
	const appNames = $derived(new Intl.ListFormat(getLocale(), { type: 'conjunction' }).format(apps));
</script>

{#snippet level(person: string, value: ShareLevel, choices: ShareLevel[], onChange: (level: ShareLevel) => void)}
	<Select.Root type="single" {value} {disabled} onValueChange={(next) => onChange(next as ShareLevel)}>
		<Select.Trigger class="w-36 shrink-0" aria-label={m.sharing_level_for({ name: person })}>{LABELS[value]}</Select.Trigger>
		<Select.Content>
			{#each choices as choice (choice)}
				<Select.Item value={choice}>{LABELS[choice]}</Select.Item>
			{/each}
		</Select.Content>
	</Select.Root>
{/snippet}

<div class="flex flex-col gap-3" role="group" aria-labelledby="{id}-who">
	<div class="grid gap-1">
		<h3 id="{id}-who" class="text-sm font-medium">{m.sharing_who()}</h3>
		{#if apps.length > 0}
			<p class="text-xs text-muted-foreground">{m.sharing_app_files({ apps: appNames })}</p>
		{/if}
	</div>

	{#if people.length > 0}
		<ul class="divide-y rounded-xl border">
			{#each people as person (person)}
				<li class="flex items-center gap-3 px-3 py-2">
					<span class="min-w-0 flex-1 truncate text-sm font-medium">{person}</span>
					{@render level(person, levels[person] ?? 'none', ['none', 'read', 'write'], (next) => (levels[person] = next))}
				</li>
			{/each}
		</ul>
	{/if}

	{#if added}
		{@const person = added}
		<div class="flex flex-col gap-4 rounded-xl border p-3">
			<div class="flex flex-col gap-1.5">
				<Label for="{id}-name">{m.accounts_name()}</Label>
				<div class="flex gap-2">
					<Input
						id="{id}-name"
						class="min-w-0 flex-1"
						bind:value={person.name}
						maxlength={31}
						required
						autocomplete="off"
						aria-invalid={!!problem}
						aria-describedby="{id}-login"
						{disabled}
					/>
					{@render level(login, person.level, ['read', 'write'], (next) => (person.level = next))}
				</div>
				{#if problem}
					<p id="{id}-login" class="text-xs text-destructive" role="alert">{problem}</p>
				{:else}
					<p id="{id}-login" class="text-xs text-muted-foreground">
						{login ? m.sharing_login_is({ login }) : m.sharing_login_hint()}
					</p>
				{/if}
			</div>
			<EasyPasswordField
				bind:password={person.password}
				minLength={MIN_SHARE_PASSWORD}
				rules={m.password_requirements_min_length({ length: MIN_SHARE_PASSWORD })}
				{disabled}
			/>
			{#if people.length > 0}
				<Button type="button" variant="ghost" size="sm" class="self-end" {disabled} onclick={() => (added = undefined)}>
					{m.sharing_no_new_person()}
				</Button>
			{/if}
		</div>
	{:else}
		<Button
			type="button"
			variant="outline"
			class="self-start"
			{disabled}
			onclick={() =>
				(added = { name: '', password: easyPassword(MIN_SHARE_PASSWORD), level: apps.length > 0 ? 'read' : 'write' })}
		>
			<AddIcon class="size-4" />{m.sharing_add_person()}
		</Button>
	{/if}
</div>

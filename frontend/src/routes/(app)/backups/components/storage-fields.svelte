<script lang="ts">
	import { Input } from '#lib/components/ui/input/index.js';
	import { Label } from '#lib/components/ui/label/index.js';
	import { CloudStorageIcon, MonitorIcon } from '#lib/icons/index.js';
	import { m } from '#lib/paraglide/messages.js';
	import { emptyStorage, regionOf, SHARE_EXAMPLE, type StorageForm } from '#lib/utils/away-copies.js';

	// « choosing » also tells how to get a storage, to someone who has none yet.
	let {
		form = $bindable(),
		choosing = false,
		disabled = false
	}: { form: StorageForm; choosing?: boolean; disabled?: boolean } = $props();

	const uid = $props.id();
	const kinds = [
		{ kind: 'share', icon: MonitorIcon, label: m.share_kind(), help: m.share_kind_help() },
		{ kind: undefined, icon: CloudStorageIcon, label: m.online_kind(), help: m.online_kind_help() }
	] as const;
	const onlineFields = [
		{ name: 'address', label: m.away_address(), help: m.away_address_help(), type: 'text' },
		{ name: 'space', label: m.away_space(), help: m.away_space_help(), type: 'text' },
		{ name: 'keyId', label: m.away_key_id(), help: m.away_key_id_help(), type: 'text' },
		{ name: 'secret', label: m.away_secret(), help: m.away_secret_help(), type: 'password' }
	] as const;
	const shareFields = [
		{ name: 'address', label: m.share_address(), help: m.share_address_help({ example: SHARE_EXAMPLE }), type: 'text' },
		{ name: 'keyId', label: m.common_username(), help: m.share_user_help(), type: 'text' },
		{ name: 'secret', label: m.common_password(), help: m.share_password_help(), type: 'password' }
	] as const;
	const fields = $derived(form.kind === 'share' ? shareFields : onlineFields);
</script>

<fieldset class="grid gap-3 sm:grid-cols-2" {disabled}>
	<legend class="sr-only">{m.away_place()}</legend>
	{#each kinds as { kind, icon: Icon, label, help } (label)}
		<label
			class="flex cursor-pointer items-start gap-3 rounded-xl border p-3 {form.kind === kind
				? 'border-primary/50 bg-primary/5'
				: ''}"
		>
			<input
				type="radio"
				name="{uid}-kind"
				class="mt-1 accent-primary"
				checked={form.kind === kind}
				onchange={() => (form = { ...emptyStorage, kind })}
			/>
			<span class="grid gap-1 text-sm">
				<strong class="flex items-center gap-2"><Icon class="size-4 shrink-0 text-primary" />{label}</strong>
				{#if choosing}<span class="text-xs text-muted-foreground">{help}</span>{/if}
			</span>
		</label>
	{/each}
</fieldset>
{#if choosing}
	<p class="text-sm text-muted-foreground">{form.kind === 'share' ? m.share_place_text() : m.away_place_text()}</p>
{/if}
{#each fields as field (field.label)}
	<div class="grid gap-1.5">
		<Label for="{uid}-{field.name}">{field.label}</Label>
		<Input
			id="{uid}-{field.name}"
			type={field.type}
			bind:value={form[field.name]}
			{disabled}
			required
			autocomplete={field.type === 'password' ? 'new-password' : 'off'}
			autocapitalize="none"
			spellcheck={false}
			aria-describedby="{uid}-{field.name}-help"
		/>
		<p id="{uid}-{field.name}-help" class="text-xs text-muted-foreground">{field.help}</p>
	</div>
{/each}
{#if form.kind !== 'share'}
	<details class="text-sm">
		<summary class="cursor-pointer text-muted-foreground">{m.away_more_options()}</summary>
		<div class="mt-3 grid gap-1.5">
			<Label for="{uid}-region">{m.backups_s3_region_label()}</Label>
			<Input
				id="{uid}-region"
				bind:value={form.region}
				placeholder={regionOf(form.address)}
				{disabled}
				autocomplete="off"
				autocapitalize="none"
				spellcheck={false}
				aria-describedby="{uid}-region-help"
			/>
			<p id="{uid}-region-help" class="text-xs text-muted-foreground">{m.away_region_help()}</p>
		</div>
	</details>
{/if}

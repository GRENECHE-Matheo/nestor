<script lang="ts">
	import { Input } from '#lib/components/ui/input/index.js';
	import { Label } from '#lib/components/ui/label/index.js';
	import { m } from '#lib/paraglide/messages.js';
	import { regionOf, type StorageForm } from '#lib/utils/away-copies.js';

	let { form = $bindable(), disabled = false }: { form: StorageForm; disabled?: boolean } = $props();

	const uid = $props.id();
	const fields = [
		{ name: 'address', label: m.away_address(), help: m.away_address_help(), type: 'text' },
		{ name: 'space', label: m.away_space(), help: m.away_space_help(), type: 'text' },
		{ name: 'keyId', label: m.away_key_id(), help: m.away_key_id_help(), type: 'text' },
		{ name: 'secret', label: m.away_secret(), help: m.away_secret_help(), type: 'password' }
	] as const;
</script>

{#each fields as field (field.name)}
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

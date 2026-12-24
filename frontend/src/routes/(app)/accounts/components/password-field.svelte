<script lang="ts">
	import EasyPasswordField from '#lib/components/easy-password-field.svelte';
	import { Label } from '#lib/components/ui/label/index.js';
	import { Switch } from '#lib/components/ui/switch/index.js';
	import { m } from '#lib/paraglide/messages.js';
	import settingsStore from '#lib/stores/config-store.svelte.js';
	import { passwordRequirements } from '#lib/utils/password-policy.js';

	let {
		password = $bindable(),
		temporary = $bindable(),
		disabled = false
	}: { password: string; temporary: boolean; disabled?: boolean } = $props();

	const id = $props.id();
</script>

<EasyPasswordField
	bind:password
	minLength={settingsStore.current?.authPasswordMinLength ?? 12}
	rules={passwordRequirements()}
	{disabled}
/>
<div class="flex items-center justify-between gap-4">
	<Label for="{id}-temporary" weight="normal" leading="snug">{m.accounts_temporary()}</Label>
	<Switch id="{id}-temporary" bind:checked={temporary} {disabled} />
</div>

<script lang="ts">
	import { Button } from '#lib/components/ui/button/index.js';
	import { Input } from '#lib/components/ui/input/index.js';
	import { Label } from '#lib/components/ui/label/index.js';
	import { m } from '#lib/paraglide/messages.js';
	import { easyPassword } from '#lib/utils/account-access.js';

	/** A password to pass on: always readable, and made by Nestor unless they type one. */
	let {
		password = $bindable(),
		minLength,
		rules,
		disabled = false
	}: { password: string; minLength: number; rules: string; disabled?: boolean } = $props();

	const id = $props.id();
</script>

<div class="flex flex-col gap-1.5">
	<Label for="{id}-password">{m.common_password()}</Label>
	<div class="flex gap-2">
		<Input
			id="{id}-password"
			mono
			class="min-w-0 flex-1"
			bind:value={password}
			required
			minlength={minLength}
			autocomplete="off"
			autocapitalize="none"
			spellcheck="false"
			aria-describedby="{id}-rules"
			{disabled}
		/>
		<Button type="button" variant="outline" {disabled} onclick={() => (password = easyPassword(minLength))}>
			{m.accounts_another_password()}
		</Button>
	</div>
	<p id="{id}-rules" class="text-xs text-muted-foreground">{rules}</p>
</div>

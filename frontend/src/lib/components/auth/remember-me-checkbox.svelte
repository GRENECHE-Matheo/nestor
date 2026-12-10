<script lang="ts">
	import { onMount } from 'svelte';

	import { Checkbox } from '#lib/components/ui/checkbox/index.js';
	import { Label } from '#lib/components/ui/label/index.js';
	import { m } from '#lib/paraglide/messages.js';

	// The last choice is kept on this device, so a shared computer stays unticked next time.
	const STORAGE_KEY = 'nestor.rememberMe';

	let { checked = $bindable(true), disabled = false }: { checked?: boolean; disabled?: boolean } = $props();

	onMount(() => {
		const saved = localStorage.getItem(STORAGE_KEY);
		if (saved !== null) checked = saved === '1';
	});

	function change(value: boolean) {
		checked = value;
		localStorage.setItem(STORAGE_KEY, value ? '1' : '0');
	}
</script>

<div class="flex items-start gap-2">
	<Checkbox id="remember-me" {checked} {disabled} onCheckedChange={(value) => change(value === true)} class="mt-0.5" />
	<div class="flex flex-col gap-0.5">
		<Label for="remember-me" weight="normal">{m.auth_remember_me()}</Label>
		<span class="text-xs text-muted-foreground">{m.auth_remember_me_hint()}</span>
	</div>
</div>

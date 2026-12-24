<script lang="ts">
	import { page } from '$app/state';

	import PassOnCard from '#lib/components/pass-on-card.svelte';
	import { m } from '#lib/paraglide/messages.js';

	let { username, password }: { username: string; password: string } = $props();

	// From the server's own screen, the address would lead the other person nowhere.
	const address = $derived(/^(localhost|127\.|\[::1\])/.test(page.url.hostname) ? undefined : page.url.origin);
	const lines = $derived([
		...(address ? [{ label: m.home_app_url(), value: address }] : []),
		{ label: m.accounts_login(), value: username },
		{ label: m.common_password(), value: password }
	]);
</script>

<PassOnCard {lines} />

<script lang="ts">
	import { onMount } from 'svelte';

	import { getLocale } from '#lib/paraglide/runtime.js';

	let now = $state(new Date());

	onMount(() => {
		const timer = setInterval(() => (now = new Date()), 1000);
		return () => clearInterval(timer);
	});

	const time = $derived(new Intl.DateTimeFormat(getLocale(), { hour: '2-digit', minute: '2-digit' }).format(now));
	const date = $derived(new Intl.DateTimeFormat(getLocale(), { weekday: 'long', day: 'numeric', month: 'long' }).format(now));
</script>

<div class="flex h-full flex-col justify-center">
	<div class="text-5xl font-semibold tracking-tight tabular-nums">{time}</div>
	<div class="mt-2 text-sm text-muted-foreground first-letter:uppercase">{date}</div>
</div>

<script lang="ts">
	import { onMount } from 'svelte';

	import { getLocale } from '#lib/paraglide/runtime.js';

	let now = $state(new Date());

	onMount(() => {
		let timeout: ReturnType<typeof setTimeout> | null = null;
		const scheduleNextMinute = () => {
			if (timeout) clearTimeout(timeout);
			timeout = null;
			if (document.hidden) return;
			now = new Date();
			const delay = 60_000 - (now.getSeconds() * 1000 + now.getMilliseconds()) + 50;
			timeout = setTimeout(scheduleNextMinute, delay);
		};
		const onVisibility = () => {
			if (document.hidden) {
				if (timeout) {
					clearTimeout(timeout);
					timeout = null;
				}
			} else {
				scheduleNextMinute();
			}
		};
		scheduleNextMinute();
		document.addEventListener('visibilitychange', onVisibility);
		return () => {
			document.removeEventListener('visibilitychange', onVisibility);
			if (timeout) clearTimeout(timeout);
		};
	});

	const locale = $derived(getLocale());
	const timeFormatter = $derived(new Intl.DateTimeFormat(locale, { hour: '2-digit', minute: '2-digit' }));
	const dateFormatter = $derived(new Intl.DateTimeFormat(locale, { weekday: 'long', day: 'numeric', month: 'long' }));
	const time = $derived(timeFormatter.format(now));
	const date = $derived(dateFormatter.format(now));
</script>

<div class="flex h-full flex-col justify-center">
	<div class="text-5xl font-semibold tracking-tight tabular-nums">{time}</div>
	<div class="mt-2 text-sm text-muted-foreground first-letter:uppercase">{date}</div>
</div>

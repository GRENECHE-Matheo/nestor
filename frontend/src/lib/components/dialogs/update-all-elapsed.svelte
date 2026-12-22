<script lang="ts">
	import { m } from '#lib/paraglide/messages.js';
	import { formatElapsedTime, nowInstantString, type InstantInput } from '#lib/utils/formatting.js';

	let { since, class: className }: { since: InstantInput; class?: string } = $props();

	// Owns the one-second tick so only this text updates while a stage is running.
	let clock = $state(nowInstantString());

	$effect(() => {
		let ticker: ReturnType<typeof setInterval> | null = null;
		const start = () => {
			if (ticker || document.hidden) return;
			clock = nowInstantString();
			ticker = setInterval(() => (clock = nowInstantString()), 1000);
		};
		const stop = () => {
			if (!ticker) return;
			clearInterval(ticker);
			ticker = null;
		};
		const onVisibility = () => (document.hidden ? stop() : start());
		start();
		document.addEventListener('visibilitychange', onVisibility);
		return () => {
			document.removeEventListener('visibilitychange', onVisibility);
			stop();
		};
	});
</script>

<span class={className}>
	{m.environments_update_all_elapsed({
		duration: formatElapsedTime(since, { base: clock })
	})}
</span>

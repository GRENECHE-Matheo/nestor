<script lang="ts">
	import { onMount } from 'svelte';

	import type { Activity } from '#lib/types/activity.js';

	import { activityDurationLabel } from './activity-labels';

	let { activity }: { activity: Activity } = $props();

	// Re-render once a second while visible; pause in background tabs.
	let tick = $state(0);
	onMount(() => {
		let interval: ReturnType<typeof setInterval> | null = null;
		const start = () => {
			if (interval || document.hidden) return;
			tick += 1;
			interval = setInterval(() => (tick += 1), 1000);
		};
		const stop = () => {
			if (!interval) return;
			clearInterval(interval);
			interval = null;
		};
		const onVisibility = () => (document.hidden ? stop() : start());
		start();
		document.addEventListener('visibilitychange', onVisibility);
		return () => {
			document.removeEventListener('visibilitychange', onVisibility);
			stop();
		};
	});

	const label = $derived.by(() => {
		void tick;
		return activityDurationLabel(activity);
	});
</script>

<span class="tabular-nums">{label}</span>

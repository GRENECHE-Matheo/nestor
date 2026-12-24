<script lang="ts">
	import { encode } from 'uqr';

	let { value, label, size = 144 }: { value: string; label: string; size?: number } = $props();

	const code = $derived(encode(value, { border: 2 }));
	const path = $derived(code.data.flatMap((row, y) => row.flatMap((dark, x) => (dark ? [`M${x} ${y}h1v1h-1z`] : []))).join(''));
</script>

<!-- Black on white in both themes: some phones do not read the opposite. -->
<svg
	viewBox="0 0 {code.size} {code.size}"
	width={size}
	height={size}
	role="img"
	aria-label={label}
	shape-rendering="crispEdges"
	class="shrink-0 rounded-xl border"
>
	<rect width="100%" height="100%" class="fill-white" />
	<path d={path} class="fill-black" />
</svg>

<script lang="ts">
	import { mode } from 'mode-watcher';

	import { iconCatalog } from '#lib/utils/home-board.svelte.js';

	let { name, icon, class: className = '' }: { name: string; icon?: string; class?: string } = $props();

	let failedIcon = $state<string | null>(null);
	const iconUrl = $derived(iconCatalog.url(icon, mode.current !== 'light'));
	const showIcon = $derived(!!iconUrl && failedIcon !== iconUrl);
	// Apps without an icon get a letter on a colour picked from the name, so it stays the same.
	const LETTER_COLORS = [
		'bg-violet/20 text-violet',
		'bg-cyan/20 text-cyan',
		'bg-teal/20 text-teal',
		'bg-orange/20 text-orange',
		'bg-pink/20 text-pink',
		'bg-indigo/20 text-indigo',
		'bg-lime/20 text-lime',
		'bg-sky/20 text-sky',
		'bg-rose/20 text-rose',
		'bg-fuchsia/20 text-fuchsia'
	];
	const letterColor = $derived(
		LETTER_COLORS[[...name].reduce((sum, char) => (sum * 31 + char.charCodeAt(0)) % 9973, 7) % LETTER_COLORS.length]
	);
</script>

{#if showIcon}
	<img
		src={iconUrl}
		alt=""
		loading="lazy"
		draggable="false"
		class="pointer-events-none aspect-square object-contain drop-shadow-sm {className}"
		onerror={() => (failedIcon = iconUrl)}
	/>
{:else}
	<span class="flex aspect-square items-center justify-center rounded-xl font-bold {letterColor} {className}">
		{name.trim().charAt(0).toUpperCase() || '?'}
	</span>
{/if}

<script lang="ts">
	import { m } from '#lib/paraglide/messages.js';

	let { log, open = false }: { log?: string; open?: boolean } = $props();

	// The newest lines are the ones that matter: stay at the end, unless the person scrolled up to read.
	function follow(node: HTMLElement) {
		let atEnd = true;
		const scrolled = () => (atEnd = node.scrollHeight - node.scrollTop - node.clientHeight < 24);
		node.addEventListener('scroll', scrolled);
		$effect(() => {
			if (log && atEnd) node.scrollTop = node.scrollHeight;
		});
		return () => node.removeEventListener('scroll', scrolled);
	}
</script>

{#if log}
	<details class="w-full min-w-0 text-left" {open}>
		<summary class="cursor-pointer text-sm text-primary">{m.install_see_log()}</summary>
		<!-- svelte-ignore a11y_no_noninteractive_tabindex -->
		<pre
			tabindex="0"
			aria-label={m.install_log()}
			class="mt-2 max-h-48 overflow-auto rounded-lg border bg-background p-3 font-mono text-xs wrap-anywhere whitespace-pre-wrap"
			{@attach follow}>{log}</pre>
	</details>
{/if}

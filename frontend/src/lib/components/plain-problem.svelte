<script lang="ts">
	import { m } from '#lib/paraglide/messages.js';

	/** What went wrong in plain words; the words of the network, in English, only for who asks. */
	let { text, details }: { text: string; details?: string } = $props();
</script>

<div class="mt-2 grid gap-1 rounded-xl bg-warning/10 p-3 text-sm" role="status">
	<p>{text}</p>
	{#if details}
		<details class="text-muted-foreground">
			<summary class="cursor-pointer">{m.remote_details()}</summary>
			<p class="mt-1 font-mono text-xs break-words whitespace-pre-wrap">{details}</p>
		</details>
	{/if}
</div>

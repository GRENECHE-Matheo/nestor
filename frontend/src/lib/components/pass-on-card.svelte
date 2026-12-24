<script lang="ts">
	import { Button } from '#lib/components/ui/button/index.js';
	import { UseClipboard } from '#lib/hooks/use-clipboard.svelte.js';
	import { CheckIcon, CopyIcon } from '#lib/icons/index.js';
	import { m } from '#lib/paraglide/messages.js';

	/** What to give to someone so that they can sign in, shown once and copied in one go. */
	let {
		title = 'Nestor',
		lines,
		note = m.accounts_ready_text()
	}: { title?: string; lines: { label: string; value: string }[]; note?: string } = $props();

	const clipboard = new UseClipboard({ delay: 2000 });
	const text = $derived([title, ...lines.map(({ label, value }) => `${label}${m.colon()} ${value}`)].join('\n'));
</script>

<div class="grid gap-4 rounded-2xl border border-primary/30 bg-primary/5 p-4">
	<dl class="grid gap-3">
		{#each lines as { label, value } (label)}
			<div class="grid gap-0.5">
				<dt class="text-xs text-muted-foreground">{label}</dt>
				<dd class="font-mono text-sm break-all select-all">{value}</dd>
			</div>
		{/each}
	</dl>
	<Button type="button" class="mobile-layout:h-11" onclick={() => clipboard.copy(text)}>
		{#if clipboard.status === 'success'}
			<CheckIcon class="size-4" />{m.common_copied()}
		{:else if clipboard.status === 'failure'}
			{m.common_copy_failed()}
		{:else}
			<CopyIcon class="size-4" />{m.accounts_copy_all()}
		{/if}
	</Button>
</div>
<p class="text-sm text-muted-foreground">{note}</p>

<script lang="ts">
	import { ArrowRightIcon, FolderOpenIcon } from '#lib/icons/index.js';
	import { m } from '#lib/paraglide/messages.js';
	import type { FileShare } from '#lib/types/file-sharing.js';

	let { share, disabled, onOpen }: { share: FileShare; disabled: boolean; onOpen: () => void } = $props();

	const who = $derived(
		[
			share.writers.length > 0 && m.sharing_sum_write({ names: share.writers.join(', ') }),
			share.readers.length > 0 && m.sharing_sum_read({ names: share.readers.join(', ') })
		]
			.filter((part) => !!part)
			.join(' · ')
	);
</script>

<button
	type="button"
	{disabled}
	onclick={onOpen}
	class="flex w-full items-center gap-3 px-4 py-3 text-left transition-colors outline-none hover:bg-accent/40 focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-inset"
>
	<span class="grid size-10 shrink-0 place-items-center rounded-xl bg-primary/10 text-primary-text">
		<FolderOpenIcon class="size-5" />
	</span>
	<span class="grid min-w-0 flex-1 gap-0.5">
		<span class="truncate font-medium">{share.name}</span>
		{#if who}
			<span class="text-sm wrap-anywhere text-muted-foreground">{who}</span>
		{:else}
			<span class="text-sm text-warning">{m.sharing_sum_nobody()}</span>
		{/if}
		{#if share.folder.startsWith('/')}
			<span class="truncate font-mono text-xs text-muted-foreground">{share.folder}</span>
		{/if}
	</span>
	<ArrowRightIcon class="size-4 shrink-0 text-muted-foreground" />
</button>

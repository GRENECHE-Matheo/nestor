<script lang="ts">
	import Nestor from '#lib/components/nestor/nestor.svelte';
	import PlainProblem from '#lib/components/plain-problem.svelte';
	import { Button } from '#lib/components/ui/button/index.js';
	import { Spinner } from '#lib/components/ui/spinner/index.js';
	import { m } from '#lib/paraglide/messages.js';
	import type { FileSharing } from '#lib/types/file-sharing.js';

	/** Shown while the folders do not open: being prepared, on a break, or because something is wrong. */
	let { sharing, busy, onStart }: { sharing: FileSharing; busy: boolean; onStart: () => void } = $props();

	const problem = $derived.by(() => {
		if (sharing.reason === 'portTaken') return m.sharing_port_taken();
		if (sharing.reason === 'folderGone') {
			const gone = sharing.shares.find((share) => sharing.problem?.includes(share.folder));
			return gone ? m.sharing_folder_gone({ name: gone.name }) : m.sharing_a_folder_gone();
		}
		if (sharing.reason === 'stillOpen') return m.sharing_still_open_text();
		return m.sharing_failed_text();
	});
</script>

<section
	class="flex flex-col gap-4 rounded-2xl border bg-card p-5 sm:flex-row sm:items-center mobile-layout:rounded-3xl mobile-layout:border-0"
	aria-live="polite"
>
	{#if sharing.state === 'starting'}
		<Nestor pose="work" size={72} class="shrink-0 mobile-layout:mx-auto" />
		<div class="grid min-w-0 flex-1 gap-1 mobile-layout:text-center">
			<h2 class="flex items-center gap-2 font-semibold mobile-layout:justify-center"><Spinner />{m.sharing_starting()}</h2>
			<p class="text-sm text-muted-foreground">{m.sharing_starting_text()}</p>
		</div>
	{:else if sharing.state === 'failed'}
		<Nestor pose="oops" size={72} class="shrink-0 mobile-layout:mx-auto" />
		<div class="grid min-w-0 flex-1 gap-1">
			<h2 class="font-semibold">{sharing.reason === 'stillOpen' ? m.sharing_still_open() : m.sharing_failed()}</h2>
			<PlainProblem text={problem} details={sharing.problem} />
		</div>
		<Button class="shrink-0 mobile-layout:h-11" disabled={busy} onclick={onStart}>{m.common_retry()}</Button>
	{:else}
		<Nestor pose="sleep" size={72} class="shrink-0 mobile-layout:mx-auto" />
		<div class="grid min-w-0 flex-1 gap-1 mobile-layout:text-center">
			<h2 class="font-semibold">{m.sharing_paused()}</h2>
			<p class="text-sm text-muted-foreground">{m.sharing_paused_text()}</p>
		</div>
		<Button class="shrink-0 mobile-layout:h-11" disabled={busy} onclick={onStart}>{m.sharing_resume()}</Button>
	{/if}
</section>

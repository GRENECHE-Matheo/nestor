<script lang="ts">
	import { Portal } from 'bits-ui';

	import Nestor from '#lib/components/nestor/nestor.svelte';
	import { m } from '#lib/paraglide/messages.js';

	import SiteDialog from './site-dialog.svelte';
	import { canChangeSites, canShowSites, dragsFiles, droppedSite, type DroppedSite, type ShownSite } from './site.js';

	let {
		open = $bindable(false),
		target,
		onTake
	}: {
		/** Whether the window to choose a website is open. */
		open?: boolean;
		/** The website whose page is open: what is dropped is its new version. */
		target?: ShownSite;
		onTake?: () => void;
	} = $props();

	const allowed = $derived(target ? canChangeSites() : canShowSites());
	let over = $state(false);
	let taken = $state.raw<{ site: DroppedSite; target?: ShownSite }>();
	let leaving: ReturnType<typeof setTimeout> | undefined;

	$effect(() => {
		if (!open) taken = undefined;
	});

	/** Another window of the page is open, and a website has nothing to do there. */
	const busyElsewhere = () => !target && !!document.querySelector('[role="dialog"][data-state="open"]');

	function dragOver(event: DragEvent) {
		if (!allowed || !event.dataTransfer || !dragsFiles(event)) return;
		// Without this, the browser opens what is dropped instead of this page.
		event.preventDefault();
		if (open || busyElsewhere()) {
			event.dataTransfer.dropEffect = 'none';
			return;
		}
		event.dataTransfer.dropEffect = 'copy';
		over = true;
		// A drag that leaves the window does not always say so, but it stops calling.
		clearTimeout(leaving);
		leaving = setTimeout(() => (over = false), 600);
	}

	function drop(event: DragEvent) {
		if (!allowed || !event.dataTransfer || !dragsFiles(event)) return;
		event.preventDefault();
		clearTimeout(leaving);
		over = false;
		const site = open || busyElsewhere() ? undefined : droppedSite(event.dataTransfer);
		if (!site) return;
		taken = { site, target };
		open = true;
		onTake?.();
	}
</script>

<svelte:window ondragover={dragOver} ondrop={drop} />

{#if over}
	<Portal>
		<div
			class="pointer-events-none fixed inset-0 z-(--arcane-z-critical-surface) flex items-center justify-center bg-background/80 p-6 backdrop-blur-sm"
		>
			<div
				class="flex max-w-md flex-col items-center gap-3 rounded-3xl border-2 border-dashed border-primary bg-card px-10 py-8 text-center"
				role="status"
			>
				<Nestor pose="take" size={120} />
				<p class="text-lg font-semibold wrap-anywhere">
					{target ? m.site_drop_version({ name: target.name }) : m.site_drop_here()}
				</p>
				<p class="text-sm text-muted-foreground">{m.site_drop_hint()}</p>
			</div>
		</div>
	</Portal>
{/if}

{#if open}
	{#key taken}
		<SiteDialog bind:open dropped={taken?.site} target={taken ? taken.target : target} />
	{/key}
{/if}

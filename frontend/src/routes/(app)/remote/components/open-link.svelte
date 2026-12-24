<script lang="ts">
	import QrCode from '#lib/components/qr-code.svelte';
	import { buttonVariants } from '#lib/components/ui/button/index.js';
	import { ExternalLinkIcon } from '#lib/icons/index.js';
	import { m } from '#lib/paraglide/messages.js';
	import { cn } from '#lib/utils.js';

	/** A page of the private network to open here, or on a phone that is already signed in there. */
	let { url, label, text }: { url?: string; label: string; text: string } = $props();

	const link = $derived(url && /^https?:\/\//i.test(url) ? url : undefined);
</script>

<p class="text-sm text-muted-foreground">{text}</p>
{#if link}
	<div class="mt-3 flex flex-wrap items-center gap-x-8 gap-y-4">
		<a
			href={link}
			target="_blank"
			rel="external noopener noreferrer"
			class={cn(buttonVariants(), 'mobile-layout:h-11 mobile-layout:w-full')}
		>
			{label}<ExternalLinkIcon class="size-4" />
		</a>
		<div class="flex items-center gap-3 mobile-layout:hidden">
			<QrCode value={link} label={m.remote_link_code()} size={112} />
			<p class="max-w-36 text-sm text-muted-foreground">{m.remote_scan_instead()}</p>
		</div>
	</div>
{/if}

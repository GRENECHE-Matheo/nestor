<script lang="ts">
	import { buttonVariants } from '#lib/components/ui/button/index.js';
	import { CopyButton } from '#lib/components/ui/copy-button/index.js';
	import { ExternalLinkIcon } from '#lib/icons/index.js';
	import { m } from '#lib/paraglide/messages.js';

	let { url, label, secondary = false }: { url: string; label: string; secondary?: boolean } = $props();
	let clicked = $state(false);
	// The desktop shell sends external navigations to the default browser even when popups are blocked.
	const desktop = typeof window !== 'undefined' && '__TAURI_INTERNALS__' in window;
</script>

<div class="grid min-w-0 gap-1">
	<a
		class={buttonVariants({ variant: secondary ? 'outline' : 'default', class: 'min-w-0' })}
		href={url}
		target={desktop ? '_self' : '_blank'}
		rel="external noopener noreferrer"
		onclick={() => (clicked = true)}
	>
		<ExternalLinkIcon class="size-4" /><span class="truncate">{label}</span>
	</a>
	<div class="flex items-center justify-center gap-1 text-xs text-muted-foreground">
		<span class="truncate font-mono select-all">{url}</span>
		<CopyButton text={url} tabindex={0} size="icon" class="size-7" />
	</div>
	{#if clicked}<p role="status" class="text-center text-xs text-muted-foreground">{m.install_browser_hint()}</p>{/if}
</div>

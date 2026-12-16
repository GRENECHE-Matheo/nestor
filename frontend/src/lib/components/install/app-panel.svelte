<script lang="ts">
	import { onMount } from 'svelte';

	import Nestor from '#lib/components/nestor/nestor.svelte';
	import { Button, buttonVariants } from '#lib/components/ui/button/index.js';
	import { ArrowLeftIcon, ExternalLinkIcon, RefreshIcon } from '#lib/icons/index.js';
	import { m } from '#lib/paraglide/messages.js';
	import { desktopApp } from '#lib/utils/desktop-app.svelte.js';

	let { url, name, onClose }: { url: string; name: string; onClose: () => void } = $props();
	let dialog: HTMLDialogElement;
	let retry = $state(0);
	let problem = $state(false);
	let redirect = $state(false);
	let native = $state<string | null>(null);
	let ready = false;
	let initialized = $state(false);
	const destination = $derived(new URL(url));
	const desktop = typeof window !== 'undefined' && '__TAURI_INTERNALS__' in window;

	function command(action: 'ouvrir' | 'fermer' | 'actualiser') {
		if (!native) return;
		const target = new URL(native);
		target.searchParams.set('appli', action);
		if (action === 'ouvrir') target.searchParams.set('url', url);
		window.location.assign(target.href);
	}

	onMount(() => {
		native = desktopApp.appPanel;
		dialog.showModal();
		const onEvent = (event: Event) => {
			const detail = (event as CustomEvent<string>).detail;
			if (detail === 'closed') onClose();
			if (detail === 'blocked') problem = true;
			if (detail === 'opened') ready = true;
			if (detail === 'redirect') redirect = true;
		};
		window.addEventListener('nestor-app', onEvent);
		// In the browser, never forward a Nestor cookie to another port of the same host.
		if (native) command('ouvrir');
		else if (
			desktop ||
			(location.protocol === 'https:' && destination.protocol === 'http:') ||
			(destination.hostname === location.hostname && !('credentialless' in HTMLIFrameElement.prototype))
		)
			problem = true;
		initialized = true;
		const timer = window.setTimeout(() => {
			if (native && !ready) problem = true;
		}, 10000);
		return () => {
			window.clearTimeout(timer);
			window.removeEventListener('nestor-app', onEvent);
			if (native) command('fermer');
			dialog?.close();
		};
	});

	function reload() {
		redirect = false;
		if (native) command('actualiser');
		else retry++;
	}
</script>

<dialog
	bind:this={dialog}
	aria-label={m.home_manage_app({ name })}
	oncancel={(e) => {
		e.preventDefault();
		onClose();
	}}
	class="fixed inset-0 m-0 h-dvh max-h-none w-screen max-w-none overflow-hidden border-0 bg-background p-0 text-foreground open:flex open:flex-col"
>
	<header class="flex h-18 shrink-0 items-center gap-2 border-b bg-card px-3 sm:gap-4 sm:px-5">
		<Button variant="outline" aria-label={m.back_to_board()} onclick={onClose}>
			<ArrowLeftIcon class="size-4" /><span class="hidden sm:inline">{m.back_to_board()}</span>
		</Button>
		<div class="min-w-0 flex-1">
			<p class="truncate text-sm font-semibold">{name}</p>
			<p class="truncate text-xs text-muted-foreground" title={destination.origin}>
				{redirect ? m.open_external_signin() : destination.origin}
			</p>
		</div>
		{#if !problem}<Button size="icon" variant="ghost" title={m.common_refresh()} aria-label={m.common_refresh()} onclick={reload}
				><RefreshIcon class="size-4" /></Button
			>{/if}
		<a
			class={buttonVariants({ variant: 'outline' })}
			href={url}
			target="_blank"
			rel="external noopener noreferrer"
			aria-label={m.open_browser()}
			title={m.open_browser()}
		>
			<ExternalLinkIcon class="size-4" /><span class="hidden md:inline">{m.open_browser()}</span>
		</a>
	</header>
	{#if !initialized || problem || native}
		<div class="grid min-h-0 flex-1 place-content-center justify-items-center gap-3 px-6 text-center">
			<Nestor size={76} pose={problem ? 'oops' : 'work'} />
			{#if problem}
				<p class="max-w-sm text-sm">{m.cannot_embed_app()}</p>
				<a class={buttonVariants()} href={url} target="_blank" rel="external noopener noreferrer">{m.open_browser()}</a>
			{:else}<p role="status">{m.common_loading()}</p>{/if}
		</div>
	{:else}
		{#key retry}
			<iframe
				title={name}
				src={url}
				class="block min-h-0 w-full flex-1 border-0 bg-white"
				referrerpolicy="no-referrer"
				sandbox="allow-forms allow-scripts allow-same-origin allow-downloads allow-modals"
				{...{ credentialless: '' }}
			></iframe>
		{/key}
		<p class="flex h-9 shrink-0 items-center justify-center truncate px-2 text-xs text-muted-foreground">{m.embed_help()}</p>
	{/if}
</dialog>

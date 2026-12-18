<script lang="ts">
	import { resolve } from '$app/paths';
	import { page } from '$app/state';
	import { onMount } from 'svelte';

	import Nestor from '#lib/components/nestor/nestor.svelte';
	import { getNavigationTitleForPath } from '#lib/config/navigation-config.js';
	import { ArrowLeftIcon, SearchIcon } from '#lib/icons/index.js';
	import { m } from '#lib/paraglide/messages.js';
	import type { User } from '#lib/types/user.js';
	import { cn } from '#lib/utils.js';

	let {
		user = null,
		onOpenSearch,
		onOpenAccount
	}: {
		user?: User | null;
		onOpenSearch: () => void;
		onOpenAccount: () => void;
	} = $props();

	// Top-level destinations show the brand emblem; deeper detail/sub-screens show a native Back arrow.
	const TOP_LEVEL_PATHS = new Set<string>([
		resolve('/(app)/home'),
		resolve('/(app)/pc'),
		resolve('/(app)/minecraft'),
		resolve('/(app)/projects/templates'),
		resolve('/(app)/updates'),
		resolve('/(app)/settings'),
		resolve('/(app)/dashboard'),
		resolve('/(app)/projects'),
		resolve('/(app)/containers'),
		resolve('/(app)/images'),
		resolve('/(app)/networks'),
		resolve('/(app)/volumes'),
		resolve('/(app)/agents'),
		resolve('/(app)/events'),
		resolve('/(app)/security'),
		resolve('/(app)/gitops'),
		resolve('/(app)/system')
	]);

	const pathname = $derived(page.url.pathname);
	const isSubPage = $derived(!TOP_LEVEL_PATHS.has(pathname) && pathname !== '/');
	const title = $derived(
		pathname === resolve('/(app)/home') ? m.layout_title() : (getNavigationTitleForPath(pathname) ?? m.layout_title())
	);
	const initial = $derived((user?.displayName || user?.username)?.trim().charAt(0).toUpperCase() || 'N');

	let scrolled = $state(false);
	onMount(() => {
		const update = () => {
			scrolled = window.scrollY > 4;
		};
		update();
		window.addEventListener('scroll', update, { passive: true });
		return () => window.removeEventListener('scroll', update);
	});

	function goBack() {
		if (window.history.length > 1) {
			window.history.back();
		} else {
			window.location.href = resolve('/(app)/home');
		}
	}
</script>

<header
	class={cn(
		'sticky top-0 z-(--arcane-z-app-chrome) w-full pt-safe transition-colors duration-150 select-none',
		scrolled ? 'border-b border-border/50 bg-(--m3-nav-bg)' : 'bg-(--m3-surface)'
	)}
>
	<div class="flex h-14 items-center gap-2 px-3">
		{#if isSubPage}
			<button
				type="button"
				onclick={goBack}
				aria-label={m.common_back()}
				class="flex size-10 shrink-0 items-center justify-center rounded-full text-foreground transition-colors hover:bg-muted/70 active:scale-95"
			>
				<ArrowLeftIcon class="size-5" aria-hidden="true" />
			</button>
		{:else}
			<a
				href={resolve('/(app)/home')}
				aria-label={m.home_title()}
				class="flex size-9 shrink-0 items-center justify-center rounded-full bg-primary/12"
			>
				<Nestor size={24} animate={false} />
			</a>
		{/if}

		<span class="min-w-0 flex-1 truncate text-lg font-medium tracking-tight text-foreground">
			{title}
		</span>

		<button
			type="button"
			onclick={onOpenSearch}
			aria-label={m.common_search()}
			class="flex size-10 shrink-0 items-center justify-center rounded-full text-muted-foreground transition-colors hover:bg-muted/70 hover:text-foreground active:scale-95"
		>
			<SearchIcon class="size-5" aria-hidden="true" />
		</button>

		{#if user}
			<button
				type="button"
				onclick={onOpenAccount}
				aria-label={user.displayName || user.username}
				class="flex size-9 shrink-0 items-center justify-center rounded-full bg-primary/15 text-sm font-semibold text-primary ring-1 ring-primary/25 transition-transform active:scale-95"
			>
				{initial}
			</button>
		{/if}
	</div>
</header>

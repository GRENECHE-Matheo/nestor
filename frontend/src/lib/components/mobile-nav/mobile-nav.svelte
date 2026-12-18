<script lang="ts">
	import { resolve } from '$app/paths';
	import { page } from '$app/state';
	import { onDestroy } from 'svelte';

	import {
		filterByModules,
		getAvailableMobileNavItems,
		getPodmanNavigationItems,
		getSwarmNavigationItems,
		navigationItems
	} from '#lib/config/navigation-config.js';
	import { m } from '#lib/paraglide/messages.js';
	import type { PodmanStatus } from '#lib/types/podman.js';
	import type { PermissionsManifest } from '#lib/types/role.js';
	import type { User } from '#lib/types/user.js';
	import type { VersionInfo } from '#lib/types/version.js';
	import { cn } from '#lib/utils.js';
	import { interfaceMode } from '#lib/utils/interface-mode.svelte.js';
	import { getMobileNavigation } from '#lib/utils/navigation.js';

	import MobileNavItem from './mobile-nav-item.svelte';
	import MobileNavMenuButton from './mobile-nav-menu-button.svelte';
	import MobileNavSheet from './mobile-nav-sheet.svelte';

	let {
		user = null,
		versionInformation,
		swarmEnabled,
		podmanStatuses = {},
		permissionsManifest = null,
		menuOpen = $bindable(false),
		expandAccount = $bindable(false),
		class: className = ''
	}: {
		user?: User | null;
		versionInformation?: VersionInfo;
		swarmEnabled?: boolean;
		podmanStatuses?: Record<string, PodmanStatus>;
		permissionsManifest?: PermissionsManifest | null;
		menuOpen?: boolean;
		expandAccount?: boolean;
		class?: string;
	} = $props();

	const navigation = getMobileNavigation();
	const navigationSettings = $derived(navigation.settings);
	const swarmItems = $derived(getSwarmNavigationItems(swarmEnabled));
	const podmanItems = $derived(getPodmanNavigationItems(podmanStatuses));

	const pinnedItems = $derived.by(() => {
		const availableItems = filterByModules(
			getAvailableMobileNavItems({
				swarmEnabled,
				podmanStatuses,
				user,
				accessManifest: permissionsManifest
			}),
			interfaceMode.disabledModules
		);
		// Keep up to 4 everyday destinations alongside the "More" tab (standard 5-tab Material 3 Navigation Bar).
		if (interfaceMode.simple) {
			const everyday = navigationItems.mainItems.map((item) => item.url).filter((url) => url !== resolve('/(app)/settings'));
			return availableItems.filter((item) => everyday.includes(item.url)).slice(0, 4);
		}
		if (!navigationSettings?.pinnedItems) return [];
		return navigationSettings.pinnedItems
			.map((url) => availableItems.find((item) => item.url === url))
			.filter((item) => item !== undefined)
			.slice(0, 4);
	});

	const currentPath = $derived(page.url.pathname);
	const showLabels = $derived(navigationSettings?.showLabels ?? true);

	function setMenuOpen(open: boolean) {
		menuOpen = open;
		if (!open) expandAccount = false;
		navigation.visible = true;
	}

	onDestroy(() => {
		navigation.visible = true;
	});

	function measureOffset(navElement: HTMLElement) {
		const root = document.documentElement;

		const applyOffset = () => {
			const rect = navElement.getBoundingClientRect();
			root.style.setProperty('--mobile-floating-nav-offset', `${rect.height}px`);
		};

		applyOffset();

		let observer: ResizeObserver | null = null;
		if (typeof ResizeObserver !== 'undefined') {
			observer = new ResizeObserver(() => applyOffset());
			observer.observe(navElement);
		}

		window.addEventListener('resize', applyOffset);
		window.visualViewport?.addEventListener('resize', applyOffset);

		return () => {
			observer?.disconnect();
			window.removeEventListener('resize', applyOffset);
			window.visualViewport?.removeEventListener('resize', applyOffset);
			root.style.removeProperty('--mobile-floating-nav-offset');
		};
	}
</script>

<nav
	{@attach measureOffset}
	class={cn(
		'fixed inset-x-0 bottom-0 z-(--arcane-z-app-chrome) border-t border-border/50 bg-(--m3-nav-bg) pb-safe select-none',
		className
	)}
	data-testid="mobile-floating-nav"
	aria-label={m.mobile_navigation()}
>
	<div class="mx-auto flex max-w-lg items-stretch justify-around px-1">
		{#each pinnedItems as item (item.url)}
			<MobileNavItem {item} {showLabels} active={currentPath === item.url || currentPath.startsWith(item.url + '/')} />
		{/each}

		<MobileNavMenuButton
			{showLabels}
			active={menuOpen}
			onclick={() => {
				expandAccount = false;
				setMenuOpen(true);
			}}
		/>
	</div>
</nav>

<MobileNavSheet
	bind:open={() => menuOpen, setMenuOpen}
	bind:expandAccount
	{user}
	{versionInformation}
	{swarmItems}
	{podmanItems}
	{permissionsManifest}
/>

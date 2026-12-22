<script lang="ts">
	import { browser } from '$app/env';
	import { goto, afterNavigate } from '$app/navigation';
	import { untrack } from 'svelte';
	import { toast } from 'svelte-sonner';

	import ActivityCenter from '#lib/components/activity/activity-center.svelte';
	import BackdropImage from '#lib/components/backdrop/backdrop-image.svelte';
	import DesktopUpdateButton from '#lib/components/desktop-update-button.svelte';
	import FeedbackButton from '#lib/components/feedback-button.svelte';
	import MobileNav from '#lib/components/mobile-nav/mobile-nav.svelte';
	import MobileTopBar from '#lib/components/mobile-nav/mobile-top-bar.svelte';
	import AskNestor from '#lib/components/nestor/ask-nestor.svelte';
	import OperationWatchDialog from '#lib/components/operation-watch-dialog.svelte';
	import ReleaseNotesWatcher from '#lib/components/release-notes/release-notes-watcher.svelte';
	import MenuEditor from '#lib/components/sidebar/menu-editor.svelte';
	import AppSidebar from '#lib/components/sidebar/sidebar.svelte';
	import * as Sidebar from '#lib/components/ui/sidebar/index.js';
	import WelcomeAssistant from '#lib/components/welcome/welcome-assistant.svelte';
	import { navigationItems, filterByPermissions, type NavigationItem } from '#lib/config/navigation-config.js';
	import { IsMobile } from '#lib/hooks/is-mobile.svelte.js';
	import { IsTablet } from '#lib/hooks/is-tablet.svelte.js';
	import { m } from '#lib/paraglide/messages.js';
	import BaseAPIService from '#lib/services/api-service.js';
	import { environmentStatusStore } from '#lib/stores/environment-status.store.svelte.js';
	import { upgradeJobStore } from '#lib/stores/upgrade-job.store.svelte.js';
	import userStore, { userHasPermissionInAnyEnvironment } from '#lib/stores/user-store.svelte.js';
	import { versionStore } from '#lib/stores/version.store.svelte.js';
	import { installMobileBackHandler } from '#lib/utils/mobile-back.js';
	import { getEffectiveNavigationSettings, setMobileNavigation } from '#lib/utils/navigation.js';
	import { isEditableTarget, matchesShortcutEvent } from '#lib/utils/navigation.js';

	import type { LayoutProps } from './$types';
	import QuickSearch from './quick-search.svelte';
	let { data, children }: LayoutProps = $props();

	let quickSearchOpen = $state(false);
	let mobileMenuOpen = $state(false);
	let mobileAccountExpanded = $state(false);

	const versionInformation = $derived(versionStore.current ?? data.versionInformation);
	const user = $derived(data.user);
	const permissionsManifest = $derived(data.permissionsManifest);
	const swarmEnabled = $derived(data.swarmEnabled);
	const podmanStatuses = $derived(data.podmanStatuses);
	const canReadActivities = $derived(userHasPermissionInAnyEnvironment(user, 'activities:list'));

	const isMobile = new IsMobile();
	const isTablet = new IsTablet();

	const navigationSettings = $derived(getEffectiveNavigationSettings());
	let hiddenNavigationSettings = $state.raw<typeof navigationSettings>();
	setMobileNavigation({
		get settings() {
			return navigationSettings;
		},
		get visible() {
			return !isMobile.current || hiddenNavigationSettings !== navigationSettings;
		},
		set visible(value: boolean) {
			hiddenNavigationSettings = value ? undefined : navigationSettings;
		}
	});
	const mainItems = $derived(filterByPermissions(navigationItems.mainItems, user ?? null, permissionsManifest));
	const overviewItems = $derived(filterByPermissions(navigationItems.overviewItems, user ?? null, permissionsManifest));
	const deployItems = $derived(filterByPermissions(navigationItems.deployItems, user ?? null, permissionsManifest));
	const resourceItems = $derived(filterByPermissions(navigationItems.resourceItems, user ?? null, permissionsManifest));
	const adminItems = $derived(filterByPermissions(navigationItems.adminItems, user ?? null, permissionsManifest));
	const shortcutItems = $derived.by(() => {
		const items: NavigationItem[] = [...mainItems, ...overviewItems, ...deployItems, ...resourceItems, ...adminItems];
		return flattenNavigationItems(items).filter((item) => item.shortcut?.length);
	});

	$effect(() => {
		if (!browser || !isMobile.current) {
			return;
		}
		return installMobileBackHandler();
	});

	$effect(() => {
		if (!user) {
			return;
		}
		void environmentStatusStore.start();
		versionStore.start();
		return () => {
			environmentStatusStore.stop();
			versionStore.stop();
		};
	});

	$effect(() => {
		if (!versionStore.buildChanged) return;
		untrack(() => {
			if (upgradeJobStore.reloadsOnBuildChange) {
				void BaseAPIService.reloadForNewBuild();
				return;
			}
			toast.info(m.upgrade_build_changed_title(), {
				id: 'arcane-build-changed',
				description: m.upgrade_build_changed_description(),
				duration: Number.POSITIVE_INFINITY,
				action: {
					label: m.update_center_step_reload(),
					onClick: () => void BaseAPIService.reloadForNewBuild()
				}
			});
		});
	});

	if (browser) {
		afterNavigate((event) => {
			if (!event.from) {
				return;
			}

			if (isMobile.current || isTablet.current) {
				window.scrollTo({ top: 0, left: 0, behavior: 'auto' });
			}
		});
	}

	function handleNavigationShortcut(event: KeyboardEvent) {
		if (event.defaultPrevented) return;
		if (userStore.current?.preferences?.keyboardShortcutsEnabled === false) return;
		if (isMobile.current || isTablet.current) return;
		if (isEditableTarget(event.target)) return;

		const match = shortcutItems.find((item: NavigationItem) => item.shortcut && matchesShortcutEvent(item.shortcut, event));
		if (!match) return;

		event.preventDefault();
		goto(match.url);
	}

	function flattenNavigationItems(items: NavigationItem[]): NavigationItem[] {
		return items.flatMap((item) => [item, ...(item.items ? flattenNavigationItems(item.items) : [])]);
	}
</script>

<svelte:window onkeydown={handleNavigationShortcut} />

{#snippet page()}
	{#key user?.id}
		{@render children()}
	{/key}
{/snippet}

<Sidebar.Provider class={isMobile.current ? 'h-auto min-h-dvh flex-col' : 'isolate'}>
	{#if isMobile.current}
		<MobileTopBar
			{user}
			onOpenSearch={() => (quickSearchOpen = true)}
			onOpenAccount={() => {
				mobileAccountExpanded = true;
				mobileMenuOpen = true;
			}}
		/>
		<main class="relative z-(--arcane-z-content) flex-1">
			<section class="px-4 pt-3 pb-mobile-content">
				{@render page()}
			</section>
		</main>

		<MobileNav
			bind:menuOpen={mobileMenuOpen}
			bind:expandAccount={mobileAccountExpanded}
			{user}
			{versionInformation}
			{swarmEnabled}
			{podmanStatuses}
			{permissionsManifest}
		/>
		{#if user && hiddenNavigationSettings !== navigationSettings}
			{#key user.id}
				<AskNestor {user} {permissionsManifest} mobile />
			{/key}
		{/if}
	{:else}
		<BackdropImage />
		<AppSidebar
			{versionInformation}
			{user}
			{swarmEnabled}
			{podmanStatuses}
			{permissionsManifest}
			onOpenSearch={() => (quickSearchOpen = true)}
		/>

		<div class="relative z-(--arcane-z-content) my-2 mr-2 flex h-screen-inset-1 min-w-0 flex-1 flex-col">
			<!-- The glass lives on its own layer so it never becomes the containing block for fixed page content. -->
			<div aria-hidden="true" class="shell-glass pointer-events-none absolute inset-0 rounded-2xl"></div>
			<main data-slot="shell-main" class="relative min-h-0 flex-1 overflow-y-auto rounded-t-2xl">
				<section class="h-full p-3 sm:p-5">
					{@render page()}
				</section>
			</main>
			<!-- A slim bar under every page: the desktop app's update button when one is ready, then feedback. -->
			<footer class="relative flex h-10 shrink-0 items-center justify-end gap-2 px-3">
				<DesktopUpdateButton />
				{#if user}
					{#key user.id}
						<AskNestor {user} {permissionsManifest} />
					{/key}
				{/if}
				<FeedbackButton />
			</footer>
		</div>
	{/if}
</Sidebar.Provider>

{#if canReadActivities}
	<ActivityCenter />
{/if}

<OperationWatchDialog />
<QuickSearch bind:open={quickSearchOpen} {user} {permissionsManifest} {swarmEnabled} {podmanStatuses} />
<ReleaseNotesWatcher version={versionInformation?.currentVersion} />
<WelcomeAssistant />
<MenuEditor
	{mainItems}
	sections={[
		{ label: m.sidebar_overview(), items: overviewItems },
		{ label: m.deploy(), items: deployItems },
		{ label: m.resources(), items: resourceItems },
		{ label: m.sidebar_administration(), items: adminItems }
	]}
/>

<script lang="ts">
	import { page } from '$app/state';

	import ActivityCenterTrigger from '#lib/components/activity/activity-center-trigger.svelte';
	import UpdateAllDialog from '#lib/components/dialogs/update-all-dialog.svelte';
	import EnvironmentFilter from '#lib/components/environment-filter.svelte';
	import UpdateAvailableBanner from '#lib/components/sidebar/update-available-banner.svelte';
	import * as Drawer from '#lib/components/ui/drawer/index.js';
	import {
		activeMenuUrl,
		arrangeMainItems,
		navigationItems,
		filterByModules,
		filterByPermissions,
		withoutShown
	} from '#lib/config/navigation-config.js';
	import type { NavigationItem } from '#lib/config/navigation-config.js';
	import { useUpgradeCheck } from '#lib/hooks/use-upgrade-check.svelte.js';
	import { ArrowRightIcon, LayersIcon } from '#lib/icons/index.js';
	import { m } from '#lib/paraglide/messages.js';
	import { sidebarAdvancedStore as advancedOpen } from '#lib/stores/sidebar-advanced.store.svelte.js';
	import userStore from '#lib/stores/user-store.svelte.js';
	import type { PermissionsManifest } from '#lib/types/role.js';
	import type { User } from '#lib/types/user.js';
	import type { VersionInfo } from '#lib/types/version.js';
	import { cn } from '#lib/utils.js';
	import { interfaceMode } from '#lib/utils/interface-mode.svelte.js';

	import MobileUserCard from './mobile-user-card.svelte';

	let {
		open = $bindable(false),
		expandAccount = $bindable(false),
		user = null,
		versionInformation,
		swarmItems = [],
		podmanItems = [],
		permissionsManifest = null,
		debug = false
	}: {
		open: boolean;
		expandAccount?: boolean;
		user?: User | null;
		versionInformation?: VersionInfo;
		swarmItems?: NavigationItem[];
		podmanItems?: NavigationItem[];
		permissionsManifest?: PermissionsManifest | null;
		debug?: boolean;
	} = $props();

	const currentPath = $derived(page.url.pathname);
	const memoizedUser = $derived(user ?? userStore.current);
	const mainItems = $derived(
		filterByModules(
			filterByPermissions(navigationItems.mainItems, memoizedUser ?? null, permissionsManifest),
			interfaceMode.disabledModules
		)
	);
	// Same "Advanced" switch as the sidebar: the everyday entries first, the rest folded away.
	const overviewItems = $derived(filterByPermissions(navigationItems.overviewItems, memoizedUser ?? null, permissionsManifest));
	const deployItems = $derived(filterByPermissions(navigationItems.deployItems, memoizedUser ?? null, permissionsManifest));
	const resourceItems = $derived(filterByPermissions(navigationItems.resourceItems, memoizedUser ?? null, permissionsManifest));
	const permittedPodmanItems = $derived(filterByPermissions(podmanItems, memoizedUser ?? null, permissionsManifest));
	const adminItems = $derived(filterByPermissions(navigationItems.adminItems, memoizedUser ?? null, permissionsManifest));
	// « Mon serveur » as the user arranged it, pages from the other sections included.
	const arrangedMainItems = $derived(
		arrangeMainItems(
			mainItems,
			[...overviewItems, ...deployItems, ...resourceItems, ...swarmItems, ...permittedPodmanItems, ...adminItems],
			interfaceMode.menuLayout
		)
	);

	const upgradeCheck = useUpgradeCheck({
		queryScope: 'mobile-nav',
		getVersionInformation: () => versionInformation,
		getDebug: () => debug
	});

	function handleItemClick() {
		open = false;
	}

	// Each page has one place in the menu, and one entry lights up: the most precise one for the page shown.
	const shownOverview = $derived(withoutShown(overviewItems, arrangedMainItems));
	const shownDeploy = $derived(withoutShown(deployItems, arrangedMainItems));
	const shownResources = $derived(withoutShown(resourceItems, arrangedMainItems));
	const shownSwarm = $derived(withoutShown(swarmItems, arrangedMainItems));
	const shownPodman = $derived(withoutShown(permittedPodmanItems, arrangedMainItems));
	const shownAdmin = $derived(withoutShown(adminItems, arrangedMainItems));
	const activeUrl = $derived(
		activeMenuUrl(currentPath, [
			...arrangedMainItems,
			...shownOverview,
			...shownDeploy,
			...shownResources,
			...shownSwarm,
			...shownPodman,
			...shownAdmin
		])
	);

	function isActiveItem(item: NavigationItem): boolean {
		return item.url === activeUrl;
	}
</script>

{#snippet navLink(item: NavigationItem, focusStyles: boolean)}
	{@const IconComponent = item.icon}
	<a
		href={item.url}
		onclick={handleItemClick}
		class={cn(
			'flex min-h-12 items-center gap-3.5 rounded-2xl px-4 py-2.5 text-sm font-medium transition-colors duration-150',
			focusStyles && 'focus-visible:ring-2 focus-visible:ring-ring',
			isActiveItem(item)
				? 'bg-(--m3-active-pill) font-semibold text-primary'
				: 'text-foreground hover:bg-muted/50 active:bg-muted/70'
		)}
		aria-current={focusStyles && isActiveItem(item) ? 'page' : undefined}
	>
		<IconComponent size={20} />
		<span class="truncate"
			>{item.title}{#if item.term}<small class="ml-1.5 text-muted-foreground">{item.term}</small>{/if}</span
		>
	</a>
{/snippet}

{#snippet subLinks(subItems: NavigationItem[])}
	<div class="ml-7 space-y-0.5 border-l border-border/40 pl-3">
		{#each subItems as subItem (subItem.url)}
			{@const SubIconComponent = subItem.icon}
			<a
				href={subItem.url}
				onclick={handleItemClick}
				class={cn(
					'flex min-h-10 items-center gap-3 rounded-xl px-3 py-2 text-sm transition-colors duration-150',
					'focus-visible:ring-2 focus-visible:ring-ring',
					isActiveItem(subItem)
						? 'bg-(--m3-active-pill) font-medium text-primary'
						: 'text-muted-foreground hover:bg-muted/40 hover:text-foreground'
				)}
				aria-current={isActiveItem(subItem) ? 'page' : undefined}
			>
				<SubIconComponent size={16} />
				<span class="truncate">{subItem.title}</span>
			</a>
		{/each}
	</div>
{/snippet}

{#snippet navItems(sectionItems: NavigationItem[], focusStyles: boolean)}
	<div class="space-y-1 rounded-3xl bg-(--m3-surface-container-high)/65 p-1.5">
		{#each sectionItems as item (item.url)}
			<!-- In the simple interface, « Réglages » opens its page: its technical sub-entries stay off the menu. -->
			{#if item.items && !interfaceMode.simple}
				<div class="space-y-1">
					{@render navLink(item, focusStyles)}
					{@render subLinks(item.items)}
				</div>
			{:else}
				{@render navLink(item, focusStyles)}
			{/if}
		{/each}
	</div>
{/snippet}

<Drawer.Root {open} onOpenChange={(nextOpen) => (open = nextOpen)} shouldScaleBackground direction="bottom" modal={true}>
	<Drawer.Overlay />
	<Drawer.Content data-testid="mobile-nav-sheet" class="flex max-h-(--max-height-screen-85) flex-col">
		<div class="px-4 pt-3">
			{#if memoizedUser}
				<MobileUserCard user={memoizedUser} bind:expanded={expandAccount} class="mb-4" />
			{/if}
			<ActivityCenterTrigger mobile class="mb-2" onOpen={handleItemClick} />
			<div class="mb-3">
				<EnvironmentFilter mobile />
			</div>
		</div>

		<div class="scrollbar-hide flex-1 overflow-y-auto px-4">
			<div class="space-y-6">
				{#if mainItems.length > 0}
					<section>
						<h4 class="mb-2 px-3 text-xs font-medium tracking-wide text-muted-foreground">
							{m.sidebar_main()}
						</h4>
						{@render navItems(arrangedMainItems, true)}
					</section>
				{/if}

				<!-- The simple interface keeps the everyday entries only. -->
				<button
					type="button"
					hidden={interfaceMode.simple}
					class="flex min-h-12 w-full items-center gap-3 rounded-2xl bg-(--m3-surface-container-high)/65 px-4 py-2.5 text-sm font-medium text-foreground transition-colors hover:bg-muted/60"
					aria-expanded={advancedOpen.current}
					onclick={() => (advancedOpen.current = !advancedOpen.current)}
				>
					<LayersIcon class="size-5 text-primary" />
					{m.sidebar_advanced()}
					<ArrowRightIcon
						class="ml-auto size-4 text-muted-foreground transition-transform {advancedOpen.current ? 'rotate-90' : ''}"
					/>
				</button>
			</div>

			<div class="mt-6 space-y-6" hidden={interfaceMode.simple || !advancedOpen.current}>
				<section>
					<h4 class="mb-2 px-3 text-xs font-medium tracking-wide text-muted-foreground">
						{m.sidebar_overview()}
					</h4>
					{@render navItems(shownOverview, true)}
				</section>

				<section>
					<h4 class="mb-2 px-3 text-xs font-medium tracking-wide text-muted-foreground">
						{m.deploy()}
					</h4>
					{@render navItems(shownDeploy, true)}
				</section>

				<section>
					<h4 class="mb-2 px-3 text-xs font-medium tracking-wide text-muted-foreground">
						{m.resources()}
					</h4>
					{@render navItems(shownResources, true)}
				</section>

				{#if shownSwarm.length > 0}
					<section>
						<h4 class="mb-2 px-3 text-xs font-medium tracking-wide text-muted-foreground">
							{m.swarm()}
						</h4>
						{@render navItems(shownSwarm, true)}
					</section>
				{/if}

				{#if shownPodman.length > 0}
					<section>
						<h4 class="mb-2 px-3 text-xs font-medium tracking-wide text-muted-foreground">
							{m.podman()}
						</h4>
						{@render navItems(shownPodman, true)}
					</section>
				{/if}

				{#if adminItems.length > 0}
					<section>
						<h4 class="mb-2 px-3 text-xs font-medium tracking-wide text-muted-foreground">
							{m.sidebar_administration()}
						</h4>
						{@render navItems(shownAdmin, false)}
					</section>
				{/if}
			</div>
		</div>

		<div class="border-t border-border/40 px-4 pt-3 pb-safe-4">
			{#if versionInformation}
				<div class="text-center text-xs text-muted-foreground/60">
					<p class="font-medium">
						{m.layout_title()}
						{versionInformation.displayVersion ?? versionInformation.currentVersion}
					</p>
				</div>
				{#if upgradeCheck.shouldShowBanner}
					<UpdateAvailableBanner
						class="mt-3 rounded-xl px-3 py-2"
						label={m.sidebar_update_available()}
						versionChip={upgradeCheck.versionChip}
						updateCount={upgradeCheck.updateCount}
						disabled={upgradeCheck.checkingUpgrade}
						onclick={upgradeCheck.openDialog}
					/>
				{/if}
			{/if}
		</div>
	</Drawer.Content>
</Drawer.Root>

<UpdateAllDialog
	bind:open={upgradeCheck.showConfirmDialog}
	{versionInformation}
	canConfirm={upgradeCheck.shouldShowUpgrade}
	debugDemo={debug}
/>

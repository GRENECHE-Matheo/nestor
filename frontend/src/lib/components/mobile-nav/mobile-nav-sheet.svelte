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
		user = null,
		versionInformation,
		swarmItems = [],
		podmanItems = [],
		permissionsManifest = null,
		debug = false
	}: {
		open: boolean;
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
			'flex items-center gap-3 rounded-2xl px-4 py-3 text-sm font-medium transition-all duration-200 ease-out',
			focusStyles &&
				'hover:scale-101 focus-visible:ring-1 focus-visible:ring-muted-foreground/50 focus-visible:ring-offset-1 focus-visible:ring-offset-transparent',
			isActiveItem(item) ? 'bg-muted text-foreground shadow-sm hover:bg-muted/70' : 'text-foreground hover:bg-muted/50'
		)}
		aria-current={focusStyles && isActiveItem(item) ? 'page' : undefined}
	>
		<IconComponent size={20} />
		<span>{item.title}</span>
	</a>
{/snippet}

{#snippet subLinks(subItems: NavigationItem[])}
	<div class="ml-6 space-y-1">
		{#each subItems as subItem (subItem.url)}
			{@const SubIconComponent = subItem.icon}
			<a
				href={subItem.url}
				onclick={handleItemClick}
				class={cn(
					'flex items-center gap-3 rounded-xl px-4 py-2 text-sm transition-all duration-200 ease-out',
					'hover:scale-101 focus-visible:ring-1 focus-visible:ring-muted-foreground/50 focus-visible:ring-offset-1 focus-visible:ring-offset-transparent',
					isActiveItem(subItem)
						? 'bg-muted/70 text-foreground shadow-sm'
						: 'text-muted-foreground hover:bg-muted/40 hover:text-foreground'
				)}
				aria-current={isActiveItem(subItem) ? 'page' : undefined}
			>
				<SubIconComponent size={16} />
				<span>{subItem.title}</span>
			</a>
		{/each}
	</div>
{/snippet}

{#snippet navItems(sectionItems: NavigationItem[], focusStyles: boolean)}
	<div class="space-y-2">
		{#each sectionItems as item (item.url)}
			{#if item.items}
				<div class="space-y-2">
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
		<div class="px-6 pt-4">
			{#if memoizedUser}
				<MobileUserCard user={memoizedUser} class="mb-6" />
			{/if}
			<ActivityCenterTrigger mobile class="mb-2" onOpen={handleItemClick} />
			<div class="mb-4">
				<EnvironmentFilter mobile />
			</div>
		</div>

		<div class="scrollbar-hide flex-1 overflow-y-auto px-6">
			<div class="space-y-8">
				{#if mainItems.length > 0}
					<section>
						<h4 class="mb-4 px-3 text-2xs font-semibold tracking-widest text-muted-foreground/70 uppercase">
							{m.sidebar_main()}
						</h4>
						{@render navItems(arrangedMainItems, true)}
					</section>
				{/if}

				<!-- The simple interface keeps the everyday entries only. -->
				<button
					type="button"
					hidden={interfaceMode.simple}
					class="flex w-full items-center gap-3 rounded-xl px-3 py-2.5 text-sm font-medium text-muted-foreground transition-colors hover:bg-muted/50 hover:text-foreground"
					aria-expanded={advancedOpen.current}
					onclick={() => (advancedOpen.current = !advancedOpen.current)}
				>
					<LayersIcon class="size-5" />
					{m.sidebar_advanced()}
					<ArrowRightIcon class="ml-auto size-4 transition-transform {advancedOpen.current ? 'rotate-90' : ''}" />
				</button>
			</div>

			<div class="mt-8 space-y-8" hidden={interfaceMode.simple || !advancedOpen.current}>
				<section>
					<h4 class="mb-4 px-3 text-2xs font-semibold tracking-widest text-muted-foreground/70 uppercase">
						{m.sidebar_overview()}
					</h4>
					{@render navItems(shownOverview, true)}
				</section>

				<section>
					<h4 class="mb-4 px-3 text-2xs font-semibold tracking-widest text-muted-foreground/70 uppercase">
						{m.deploy()}
					</h4>
					{@render navItems(shownDeploy, true)}
				</section>

				<section>
					<h4 class="mb-4 px-3 text-2xs font-semibold tracking-widest text-muted-foreground/70 uppercase">
						{m.resources()}
					</h4>
					{@render navItems(shownResources, true)}
				</section>

				{#if shownSwarm.length > 0}
					<section>
						<h4 class="mb-4 px-3 text-2xs font-semibold tracking-widest text-muted-foreground/70 uppercase">
							{m.swarm()}
						</h4>
						<div class="space-y-2">
							{#each shownSwarm as item (item.url)}
								{@render navLink(item, true)}
							{/each}
						</div>
					</section>
				{/if}

				{#if shownPodman.length > 0}
					<section>
						<h4 class="mb-4 px-3 text-2xs font-semibold tracking-widest text-muted-foreground/70 uppercase">
							{m.podman()}
						</h4>
						<div class="space-y-2">
							{#each shownPodman as item (item.url)}
								{@render navLink(item, true)}
							{/each}
						</div>
					</section>
				{/if}

				{#if adminItems.length > 0}
					<section>
						<h4 class="mb-4 px-3 text-2xs font-semibold tracking-widest text-muted-foreground/70 uppercase">
							{m.sidebar_administration()}
						</h4>
						{@render navItems(shownAdmin, false)}
					</section>
				{/if}
			</div>
		</div>

		<div class="border-t border-border/30 px-6 pt-4 pb-4">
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

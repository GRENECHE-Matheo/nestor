import { resolve } from '$app/paths';
import type { ResolvedPathname } from '$app/types';
import type { Component } from 'svelte';
import type { SVGAttributes } from 'svelte/elements';

import {
	ApiKeyIcon,
	ComputerIcon,
	GamepadIcon,
	UsersIcon,
	LockIcon,
	NotificationsIcon,
	DashboardIcon,
	ProjectsIcon,
	EnvironmentsIcon,
	RegistryIcon,
	ContainersIcon,
	ImagesIcon,
	NetworksIcon,
	VolumesIcon,
	HashIcon,
	JobsIcon,
	LayersIcon,
	EventsIcon,
	SettingsIcon,
	GitBranchIcon,
	ShieldAlertIcon,
	HammerIcon,
	TemplateIcon,
	FolderOpenIcon,
	GlobeIcon,
	UpdateIcon,
	VariableIcon,
	ActivityIcon,
	BackupIcon,
	FileTextIcon,
	DockerBrandIcon,
	SecurityIcon,
	ClockIcon,
	CodeIcon,
	MonitorIcon,
	AgentIcon,
	PaletteIcon,
	ConnectionIcon,
	HomeIcon,
	AddIcon
} from '#lib/icons/index.js';
import { m } from '#lib/paraglide/messages.js';
import { environmentStore } from '#lib/stores/environment.store.svelte.js';
import { featureStore } from '#lib/stores/features.store.svelte.js';
import type { FeatureID } from '#lib/types/features.js';
import type { PodmanStatus } from '#lib/types/podman.js';
import type { PermissionsManifest } from '#lib/types/role.js';
import type { MenuLayout, User } from '#lib/types/user.js';
import { canReachShownAccessSurface, onlyUsesApps, userHasAnyAccess } from '#lib/utils/auth.js';
import { moduleEnabled, type NestorModule } from '#lib/utils/interface-mode.svelte.js';
import type { ShortcutKey } from '#lib/utils/navigation.js';

export type NavigationItem = {
	title: string;
	/** What Docker calls it, shown small beside the title. */
	term?: string;
	/** Shorter label for the phone's bottom bar, when the title does not fit. */
	shortTitle?: string;
	url: ResolvedPathname;
	icon: Component<SVGAttributes<SVGSVGElement> & { size?: number }>;
	shortcut?: ShortcutKey[];
	items?: NavigationItem[];
	/** Left out of the menu in simple view; its parent page still leads to it. */
	technical?: boolean;
	accessSurfaceId?: string;
	requiredFeature?: FeatureID;
	/** Optional part of Nestor the entry belongs to: hidden while that module is off. */
	module?: NestorModule;
};

export type NavigationSections = {
	/** Everyday entries, always shown; the other sections sit under "Advanced". */
	mainItems: NavigationItem[];
	overviewItems: NavigationItem[];
	deployItems: NavigationItem[];
	resourceItems: NavigationItem[];
	swarmItems: NavigationItem[];
	podmanItems: NavigationItem[];
	adminItems: NavigationItem[];
};

export const navigationItems: NavigationSections = {
	mainItems: [
		{
			title: m.home_title(),
			url: resolve('/(app)/home'),
			icon: HomeIcon
		},
		{
			title: m.computers_title(),
			url: resolve('/(app)/pc'),
			icon: ComputerIcon,
			accessSurfaceId: 'route.computers',
			module: 'computers'
		},
		{
			title: m.minecraft_title(),
			url: resolve('/(app)/minecraft'),
			icon: GamepadIcon,
			accessSurfaceId: 'route.minecraft',
			module: 'minecraft'
		},
		{
			title: m.nav_add_app(),
			shortTitle: m.common_add(),
			url: resolve('/(app)/projects/templates'),
			icon: AddIcon,
			accessSurfaceId: 'route.projects.templates'
		},
		{
			title: m.updates(),
			url: resolve('/(app)/updates'),
			icon: UpdateIcon,
			shortcut: ['mod', 'u'],
			accessSurfaceId: 'route.updates'
		},
		{
			title: m.backups(),
			url: resolve('/(app)/backups'),
			icon: BackupIcon,
			accessSurfaceId: 'route.backups'
		},
		{
			title: m.settings(),
			url: resolve('/(app)/settings'),
			icon: SettingsIcon,
			shortcut: ['mod', '0'],
			accessSurfaceId: 'landing.settings',
			items: [
				{
					title: m.accounts_title(),
					url: resolve('/(app)/accounts'),
					icon: UsersIcon,
					accessSurfaceId: 'route.accounts'
				},
				{
					title: m.remote_title(),
					url: resolve('/(app)/remote'),
					icon: GlobeIcon,
					accessSurfaceId: 'route.remote'
				},
				{
					title: m.sharing_title(),
					url: resolve('/(app)/sharing'),
					icon: FolderOpenIcon,
					accessSurfaceId: 'route.sharing'
				},
				{
					title: m.storage_limits(),
					url: resolve('/(app)/settings/storage'),
					icon: VolumesIcon,
					accessSurfaceId: 'settings.category.storage',
					technical: true
				},
				{
					title: m.docker_title(),
					url: resolve('/(app)/settings/docker'),
					icon: DockerBrandIcon,
					accessSurfaceId: 'settings.category.docker',
					technical: true
				},
				{
					title: m.security(),
					url: resolve('/(app)/settings/security'),
					icon: SecurityIcon,
					accessSurfaceId: 'settings.category.security',
					technical: true
				},
				{
					title: m.timeouts_settings(),
					url: resolve('/(app)/settings/timeouts'),
					icon: ClockIcon,
					accessSurfaceId: 'settings.category.timeouts',
					technical: true
				},
				{
					title: m.agent_tunnel_settings(),
					url: resolve('/(app)/settings/tunnel'),
					icon: AgentIcon,
					accessSurfaceId: 'settings.category.tunnel',
					technical: true
				},
				{
					title: m.activity(),
					url: resolve('/(app)/settings/activity'),
					icon: ActivityIcon,
					accessSurfaceId: 'settings.category.activity',
					technical: true
				},
				{
					title: m.builds(),
					url: resolve('/(app)/settings/builds'),
					icon: CodeIcon,
					accessSurfaceId: 'settings.category.build',
					technical: true
				},
				{
					title: m.automations(),
					url: resolve('/(app)/settings/automations'),
					icon: JobsIcon,
					accessSurfaceId: 'settings.category.jobschedule',
					technical: true
				}
			]
		}
	],
	overviewItems: [
		{
			title: m.dashboard_title(),
			url: resolve('/(app)/dashboard'),
			icon: DashboardIcon,
			shortcut: ['mod', '1']
		},
		{
			title: m.nav_security_scan(),
			url: resolve('/(app)/security'),
			requiredFeature: 'vulnerabilityManagement',
			icon: SecurityIcon,
			accessSurfaceId: 'route.images.vulnerabilities'
		},
		{
			title: m.events_title(),
			url: resolve('/(app)/events'),
			icon: EventsIcon,
			shortcut: ['mod', '9'],
			accessSurfaceId: 'route.events'
		}
	],
	deployItems: [
		{
			title: m.projects_title(),
			term: 'Compose',
			url: resolve('/(app)/projects'),
			icon: ProjectsIcon,
			shortcut: ['mod', '2'],
			accessSurfaceId: 'route.projects',
			items: [
				{
					title: m.variables_title(),
					url: resolve('/(app)/projects/variables'),
					icon: VariableIcon,
					accessSurfaceId: 'route.projects.variables'
				},
				{
					title: m.usage_title(),
					url: resolve('/(app)/projects/usage'),
					icon: ActivityIcon,
					accessSurfaceId: 'route.projects.usage'
				},
				{
					title: m.spaces_title(),
					url: resolve('/(app)/projects/spaces'),
					icon: LayersIcon,
					accessSurfaceId: 'route.projects.spaces'
				}
			]
		},
		{
			title: m.git_syncs_title(),
			url: resolve('/(app)/gitops'),
			icon: GitBranchIcon,
			shortcut: ['mod', 'g'],
			accessSurfaceId: 'route.gitops',
			items: [
				{
					title: m.git_repositories_title(),
					url: resolve('/(app)/gitops/repositories'),
					icon: GitBranchIcon,
					accessSurfaceId: 'route.gitops.repositories'
				}
			]
		}
	],
	resourceItems: [
		{
			title: m.containers(),
			url: resolve('/(app)/containers'),
			icon: ContainersIcon,
			shortcut: ['mod', '5'],
			accessSurfaceId: 'route.containers'
		},
		{
			title: m.images(),
			url: resolve('/(app)/images'),
			icon: ImagesIcon,
			shortcut: ['mod', '6'],
			accessSurfaceId: 'route.images',
			items: [
				{
					title: m.builds(),
					url: resolve('/(app)/images/builds'),
					icon: HammerIcon,
					accessSurfaceId: 'route.images.builds'
				},
				{
					title: m.registries_title(),
					url: resolve('/(app)/images/registries'),
					icon: RegistryIcon,
					accessSurfaceId: 'route.images.registries'
				}
			]
		},
		{
			title: m.resource_networks_cap(),
			url: resolve('/(app)/networks'),
			icon: NetworksIcon,
			shortcut: ['mod', '7'],
			accessSurfaceId: 'route.networks',
			items: [
				{
					title: m.common_ports(),
					url: resolve('/(app)/networks/ports'),
					icon: HashIcon,
					accessSurfaceId: 'route.ports'
				},
				{
					title: m.networks_topology_button(),
					url: resolve('/(app)/networks/topology'),
					icon: GitBranchIcon,
					accessSurfaceId: 'route.networks.topology'
				}
			]
		},
		{
			title: m.resource_volumes_cap(),
			url: resolve('/(app)/volumes'),
			icon: VolumesIcon,
			shortcut: ['mod', '8'],
			accessSurfaceId: 'route.volumes'
		}
	],
	swarmItems: [
		{
			title: m.services(),
			url: resolve('/(app)/swarm/services'),
			icon: ContainersIcon,
			accessSurfaceId: 'route.swarm.services'
		},
		{
			title: m.nodes(),
			url: resolve('/(app)/swarm/nodes'),
			icon: UsersIcon,
			accessSurfaceId: 'route.swarm.nodes'
		},
		{
			title: m.tasks(),
			url: resolve('/(app)/swarm/tasks'),
			icon: JobsIcon,
			accessSurfaceId: 'route.swarm.tasks'
		},
		{
			title: m.swarm_stacks_title(),
			url: resolve('/(app)/swarm/stacks'),
			icon: LayersIcon,
			accessSurfaceId: 'route.swarm.stacks'
		},
		{
			title: m.cluster(),
			url: resolve('/(app)/swarm/cluster'),
			icon: SettingsIcon,
			accessSurfaceId: 'route.swarm.cluster'
		},
		{
			title: m.swarm_configs_title(),
			url: resolve('/(app)/swarm/configs'),
			icon: TemplateIcon,
			accessSurfaceId: 'route.swarm.configs'
		},
		{
			title: m.swarm_secrets_title(),
			url: resolve('/(app)/swarm/secrets'),
			icon: LockIcon,
			accessSurfaceId: 'route.swarm.secrets'
		}
	],
	podmanItems: [
		{
			title: m.podman_pods_title(),
			url: resolve('/(app)/podman/pods'),
			icon: ContainersIcon,
			accessSurfaceId: 'route.podman'
		},
		{
			title: m.podman_quadlets_title(),
			url: resolve('/(app)/podman/quadlets'),
			icon: FileTextIcon,
			accessSurfaceId: 'route.podman.quadlets'
		},
		{
			title: m.podman_kube_title(),
			url: resolve('/(app)/podman/kube'),
			icon: LayersIcon,
			accessSurfaceId: 'route.podman.kube'
		},
		{
			title: m.podman_secrets_title(),
			url: resolve('/(app)/podman/secrets'),
			icon: LockIcon,
			accessSurfaceId: 'route.podman.secrets'
		},
		{
			title: m.auto_update(),
			url: resolve('/(app)/podman/autoupdate'),
			icon: UpdateIcon,
			accessSurfaceId: 'route.podman.autoupdate'
		}
	],
	adminItems: [
		{
			title: m.environments_title(),
			url: resolve('/(app)/agents'),
			icon: EnvironmentsIcon,
			shortcut: ['mod', '3'],
			accessSurfaceId: 'route.environments'
		},
		{
			title: m.system(),
			url: resolve('/(app)/system'),
			icon: MonitorIcon,
			accessSurfaceId: 'landing.system',
			items: [
				{
					title: m.api_key_page_title(),
					url: resolve('/(app)/system/api-keys'),
					icon: ApiKeyIcon,
					shortcut: ['mod', 'shift', '1'],
					accessSurfaceId: 'settings.category.apikeys'
				},
				{
					title: m.webhook_page_title(),
					url: resolve('/(app)/system/webhooks'),
					icon: GlobeIcon,
					accessSurfaceId: 'settings.category.webhooks'
				},
				{
					title: m.authentication(),
					url: resolve('/(app)/system/authentication'),
					icon: LockIcon,
					shortcut: ['mod', 'shift', '3'],
					accessSurfaceId: 'settings.category.authentication'
				},
				{
					title: m.notifications_title(),
					url: resolve('/(app)/system/notifications'),
					icon: NotificationsIcon,
					shortcut: ['mod', 'shift', '4'],
					accessSurfaceId: 'settings.category.notifications'
				},
				{
					title: m.system_backups_title(),
					url: resolve('/(app)/system/backups'),
					icon: BackupIcon,
					accessSurfaceId: 'settings.category.systembackups'
				},
				{
					title: m.users_title(),
					url: resolve('/(app)/system/users'),
					icon: UsersIcon,
					shortcut: ['mod', 'shift', '8'],
					accessSurfaceId: 'settings.category.users'
				},
				{
					title: m.roles_title(),
					url: resolve('/(app)/system/roles'),
					icon: ShieldAlertIcon,
					accessSurfaceId: 'settings.category.roles'
				},
				{
					title: m.groups(),
					url: resolve('/(app)/system/groups'),
					icon: UsersIcon,
					accessSurfaceId: 'settings.category.groups'
				},
				{
					title: m.branding(),
					url: resolve('/(app)/system/branding'),
					icon: PaletteIcon,
					accessSurfaceId: 'settings.category.branding'
				},
				{
					title: m.connectivity(),
					url: resolve('/(app)/system/connectivity'),
					icon: ConnectionIcon,
					accessSurfaceId: 'settings.category.connectivity'
				},
				{
					title: m.diagnostics(),
					url: resolve('/(app)/system/diagnostics'),
					icon: ActivityIcon,
					accessSurfaceId: 'settings.category.diagnostics'
				}
			]
		}
	]
};

for (const parent of [...navigationItems.mainItems, ...navigationItems.adminItems]) {
	if (parent.url === resolve('/(app)/settings') || parent.url === resolve('/(app)/system')) {
		parent.items?.sort((a, b) => a.title.localeCompare(b.title, undefined, { sensitivity: 'base' }));
	}
}

export function filterByPermissions(
	items: NavigationItem[] | undefined,
	user: User | null,
	accessManifest?: PermissionsManifest | null
): NavigationItem[] {
	if (!items) return [];
	if (!user || !userHasAnyAccess(user)) return [];
	if (onlyUsesApps(user)) return items.filter((item) => item.url === resolve('/(app)/home'));
	const out: NavigationItem[] = [];
	for (const item of items) {
		if (!canSeeItem(item, user, accessManifest)) {
			if (item.items && (!item.requiredFeature || hasShownFeature(item.requiredFeature))) {
				out.push(...filterByPermissions(item.items, user, accessManifest));
			}
			continue;
		}
		if (item.items && item.items.length > 0) {
			const filteredChildren = filterByPermissions(item.items, user, accessManifest);
			// Drop a parent group only when none of its children survived the
			// filter and it has no access surface of its own to link to.
			if (filteredChildren.length === 0 && !item.accessSurfaceId) continue;
			out.push({ ...item, items: filteredChildren });
		} else {
			out.push(item);
		}
	}
	return out;
}

function hasShownFeature(feature: FeatureID): boolean {
	return environmentStore.shown.some((env) => featureStore.isEnabled(feature, env.id));
}

function canSeeItem(item: NavigationItem, user: User, accessManifest: PermissionsManifest | null | undefined): boolean {
	if (item.requiredFeature && !hasShownFeature(item.requiredFeature)) return false;
	if (!item.accessSurfaceId) return true;
	if (!accessManifest?.accessSurfaces?.length) return true;
	return canReachShownAccessSurface(accessManifest, item.accessSurfaceId, user);
}

export function getNavigationTitleForPath(pathname: string): string | undefined {
	let title: string | undefined;
	let bestLength = 0;
	const visit = (items: NavigationItem[]) => {
		for (const item of items) {
			const url = item.url.split('?')[0] ?? item.url;
			if (url.length > bestLength && (pathname === url || pathname.startsWith(`${url}/`))) {
				title = item.title;
				bestLength = url.length;
			}
			if (item.items) visit(item.items);
		}
	};
	visit(Object.values(navigationItems).flat());
	return title;
}

export function getSettingsSubpageUrlsInNavOrder(): string[] {
	const entry = navigationItems.mainItems.find((item) => item.url === resolve('/(app)/settings'));
	return entry?.items?.map((item) => item.url) ?? [];
}

const defaultMobilePinnedItems: NavigationItem[] = [...navigationItems.mainItems, ...navigationItems.resourceItems].filter(
	(item) =>
		[
			resolve('/(app)/home'),
			resolve('/(app)/projects/templates'),
			resolve('/(app)/updates'),
			resolve('/(app)/containers')
		].includes(item.url)
);

export function getSwarmNavigationItems(swarmEnabled: boolean | undefined): NavigationItem[] {
	if (environmentStore.shown.length === 0) {
		return [];
	}
	if (swarmEnabled) {
		return navigationItems.swarmItems;
	}
	if (swarmEnabled === false && !environmentStore.shown.some((env) => featureStore.isSwarmEnabled(env.id, false))) {
		return [];
	}

	return navigationItems.swarmItems.filter((item) => item.url === resolve('/(app)/swarm/cluster'));
}

export function getPodmanNavigationItems(statuses: Record<string, PodmanStatus>): NavigationItem[] {
	const shown = environmentStore.shown.flatMap((env) => statuses[env.id] ?? []);
	if (shown.length === 0) return [];
	return navigationItems.podmanItems.filter(
		(item) => item.url !== resolve('/(app)/podman/quadlets') || shown.some((status) => status.quadletsSupported)
	);
}

export const DEFAULT_LANDING_PAGE = resolve('/(app)/home');

export function getLandingPageNavItems(): NavigationItem[] {
	return [
		...navigationItems.mainItems.filter((item) => !item.items),
		...navigationItems.overviewItems,
		...navigationItems.deployItems,
		...navigationItems.resourceItems,
		...navigationItems.adminItems.filter((item) => !item.items)
	];
}

export type MobileNavigationSettings = {
	pinnedItems: string[];
	showLabels: boolean;
};

export function getAvailableMobileNavItems(options?: {
	swarmEnabled?: boolean;
	podmanStatuses?: Record<string, PodmanStatus>;
	user?: User | null;
	accessManifest?: PermissionsManifest | null;
}): NavigationItem[] {
	const flatItems: NavigationItem[] = [];
	flatItems.push(
		...navigationItems.mainItems,
		...navigationItems.overviewItems,
		...navigationItems.deployItems,
		...navigationItems.resourceItems
	);

	const swarmItems = getSwarmNavigationItems(options?.swarmEnabled);
	if (swarmItems.length > 0) {
		flatItems.push(...swarmItems);
	}

	flatItems.push(...getPodmanNavigationItems(options?.podmanStatuses ?? {}));

	flatItems.push(...navigationItems.adminItems);

	if (options?.user === null) return [];
	if (!options?.user) return flatItems;
	return filterByPermissions(flatItems, options.user, options.accessManifest);
}

export const defaultMobileNavigationSettings: MobileNavigationSettings = {
	pinnedItems: defaultMobilePinnedItems.map((item) => item.url),
	showLabels: true
};

/** Drops the entries of modules the user turned off. */
export function filterByModules(items: NavigationItem[], disabled: string[] | undefined): NavigationItem[] {
	return items.filter((item) => !item.module || moduleEnabled(disabled, item.module));
}

/** What the menu shows in simple view: no technical sub-pages. */
export function withoutTechnical(items: NavigationItem[]): NavigationItem[] {
	return items.map((item) => ({ ...item, items: item.items?.filter((child) => !child.technical) }));
}

/** Every page of a menu section, sub-pages included, each without its own sub-pages. */
export function flattenItems(items: NavigationItem[]): NavigationItem[] {
	return items.flatMap((item) => [
		{ ...item, items: undefined },
		...(item.items ?? []).map((child) => ({ ...child, items: undefined }))
	]);
}

/**
 * « Mon serveur » as the user arranged it: their pages in their order, then the usual entries they neither placed nor
 * removed (a module added later shows up by itself). Without an arrangement, the usual entries.
 */
export function arrangeMainItems(
	mainItems: NavigationItem[],
	others: NavigationItem[],
	layout: MenuLayout | undefined
): NavigationItem[] {
	const order = layout?.order ?? [];
	const hidden = new Set(layout?.hidden ?? []);
	if (order.length === 0 && hidden.size === 0) return mainItems;
	// Usual entries last, so that they keep their sub-pages.
	const byUrl = new Map<string, NavigationItem>();
	for (const item of [...flattenItems(others), ...mainItems]) byUrl.set(item.url, item);
	const placed = [...new Set(order)].flatMap((url) => byUrl.get(url) ?? []);
	const rest = mainItems.filter((item) => !order.includes(item.url) && !hidden.has(item.url));
	return [...placed, ...rest];
}

/**
 * The menu entry of the page shown: the most precise address that holds it, so a page whose address sits under another
 * entry's (Add an app under Projects) lights only its own entry.
 */
export function activeMenuUrl(pathname: string, items: NavigationItem[]): string | undefined {
	let best: string | undefined;
	for (const item of items.flatMap((entry) => [entry, ...(entry.items ?? [])])) {
		const url: string = item.url;
		const holds = pathname === url || (url !== '/' && pathname.startsWith(`${url}/`));
		if (holds && (!best || url.length > best.length)) best = url;
	}
	return best;
}

/** Leaves out of a section the pages already in « Mon serveur »; an entry that still has sub-pages stays. */
export function withoutShown(items: NavigationItem[], shown: NavigationItem[]): NavigationItem[] {
	const urls = new Set<string>(shown.map((item) => item.url));
	return items.flatMap((item) => {
		const children = item.items?.filter((child) => !urls.has(child.url));
		if (urls.has(item.url) && !children?.length) return [];
		return [{ ...item, items: children?.length ? children : undefined }];
	});
}

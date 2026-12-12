import type { Locale } from '#lib/paraglide/runtime.js';

import type { ResourceScopeType } from './role';
import type { DashboardWidgetType } from './ui/user';

export type TimeFormat = 'auto' | '12h' | '24h';

export type ApplicationTheme = string;

export type IconCatalog = 'selfhst' | 'dashboard-icons';

export type ProjectEditorLayout = 'auto' | 'classic' | 'tree';

export type EnvironmentLabelStyle = 'name' | 'dot';

export type EditorTabWidth = 2 | 4 | 8;

export type ToastPosition = 'auto' | 'top-left' | 'top-right' | 'top-center' | 'bottom-left' | 'bottom-right' | 'bottom-center';

export type DashboardResourceKind = 'containers' | 'projects' | 'images' | 'volumes' | 'networks';

export type DeployPullPolicy = 'missing' | 'always' | 'never';

export type EnvironmentsBoardViewPref = 'auto' | 'cards' | 'table';

export type ActivityCenterLayout = 'tray' | 'inspector';

export type TableSort = {
	column: string;
	direction: 'asc' | 'desc';
};

export type TablePreferences = {
	hiddenColumns?: string[];
	filters?: Record<string, unknown>;
	search?: string;
	sort?: TableSort;
	limit?: number;
	mobileVisibility?: Record<string, boolean>;
	viewMode?: 'list' | 'grid';
	custom?: Record<string, unknown>;
};

export type LogPreferences = {
	tailLines?: string;
	autoStart?: boolean;
	parsedJson?: boolean;
	showStreamLabels?: boolean;
	showTimestamps?: boolean;
};

export type DeployOptionsPreferences = {
	pullPolicy?: DeployPullPolicy;
	forceRecreate?: boolean;
	removeOrphans?: boolean;
	userOverrodePullPolicy?: boolean;
};

export type ThemePalette = {
	background: string;
	foreground: string;
	card: string;
	'card-foreground': string;
	popover: string;
	'popover-foreground': string;
	primary: string;
	'primary-foreground': string;
	secondary: string;
	'secondary-foreground': string;
	muted: string;
	'muted-foreground': string;
	accent: string;
	'accent-foreground': string;
	border: string;
	input: string;
	ring: string;
	sidebar: string;
	'sidebar-foreground': string;
	'sidebar-primary': string;
	'sidebar-primary-foreground': string;
	'sidebar-accent': string;
	'sidebar-accent-foreground': string;
	'sidebar-border': string;
	'sidebar-ring': string;
	surface: string;
	'glass-shadow-color': string;
	'syntax-comment': string;
	'syntax-keyword': string;
	'syntax-property': string;
	'syntax-string': string;
	'syntax-number': string;
	'syntax-operator': string;
};

export type CustomTheme = {
	id: string;
	name: string;
	description?: string;
	light: ThemePalette;
	dark: ThemePalette;
};

export type DashboardWidgetConfig = {
	environmentIds?: string[];
	resourceKind?: DashboardResourceKind;
	resourceId?: string;
	search?: string;
	filters?: Record<string, string>;
	display?: 'count' | 'list';
	limit?: number;
};

export type DashboardWidgetLayout = {
	id?: string;
	type?: DashboardWidgetType;
	title?: string;
	x: number;
	y: number;
	w: number;
	h: number;
	hidden?: boolean;
	config?: DashboardWidgetConfig;
};

export type UserPreferences = {
	themeMode?: 'light' | 'dark' | 'system';
	applicationTheme?: ApplicationTheme;
	customThemes?: CustomTheme[];
	accentColor?: string;
	iconCatalog?: IconCatalog;
	oledMode?: boolean;
	glassEffectsEnabled?: boolean;
	backdrop?: string;
	backdropDim?: number;
	backdropBlur?: number;
	animationsEnabled?: boolean;
	keyboardShortcutsEnabled?: boolean;
	mobileNavigationShowLabels?: boolean;
	defaultLandingPage?: string;
	defaultShell?: string;
	terminalShells?: Record<string, string>;
	terminalUsers?: Record<string, string>;
	defaultProjectEditorLayout?: ProjectEditorLayout;
	editorTabWidth?: EditorTabWidth;
	toastPosition?: ToastPosition;
	environmentColors?: Record<string, string>;
	environmentLabelStyle?: EnvironmentLabelStyle;
	dashboardLayout?: DashboardWidgetLayout[];
	interfaceFont?: string;
	monospaceFont?: string;
	codeFont?: string;
	tablePreferences?: Record<string, TablePreferences>;
	tableWrapText?: boolean;
	containerGroupsCollapsed?: Record<string, boolean>;
	mobileGroupsExpanded?: Record<string, boolean>;
	logPreferences?: LogPreferences;
	deployOptions?: DeployOptionsPreferences;
	dashboardEnvironmentsView?: EnvironmentsBoardViewPref;
	sidebarPinned?: boolean;
	mobileNavigationPinnedItems?: string[];
	activityCompletionToasts?: boolean;
	activityCenterLayout?: ActivityCenterLayout;
	topologyDefaultNetworks?: Record<string, boolean>;
	splitPaneSizes?: Record<string, number>;
	homeBoard?: HomeBoard;
	/** Nestor version whose news the user has seen. */
	lastSeenVersion?: string;
	/** Show what changed after Nestor is updated (on unless turned off). */
	showWhatsNew?: boolean;
	/** Simple interface: only the essential menu entries. */
	simpleMode?: boolean;
	/** Optional parts of Nestor the user turned off. */
	disabledModules?: string[];
	/** The welcome assistant was completed or skipped. */
	welcomeDone?: boolean;
	/** How the user arranged the « Mon serveur » menu. */
	menuLayout?: MenuLayout;
};

export type HomeWidgetType = 'clock' | 'weather' | 'system' | 'containers' | 'notes';

/** A change to an app found in Docker, or an app added by hand (manual). */
export type HomeApp = {
	id: string;
	name?: string;
	url?: string;
	icon?: string;
	description?: string;
	section?: string;
	order?: number;
	hidden?: boolean;
	manual?: boolean;
};

export type HomeSection = {
	id: string;
	name?: string;
	collapsed?: boolean;
};

export type HomeWidget = {
	type: HomeWidgetType;
	hidden?: boolean;
};

export type HomeWeather = {
	name: string;
	latitude: number;
	longitude: number;
};

/** Only what the user changed on the home page; apps found in Docker appear without being stored. */
export type HomeBoard = {
	showAll?: boolean;
	apps?: HomeApp[];
	sections?: HomeSection[];
	widgets?: HomeWidget[];
	weather?: HomeWeather;
	notes?: string;
};

export type RoleAssignmentSource = 'manual' | 'oidc' | 'ldap';

export type RoleAssignmentSummary = {
	roleId: string;
	roleName?: string;
	environmentId?: string;
	resourceType?: ResourceScopeType;
	resourceId?: string;
	source: RoleAssignmentSource;
};

export type ResourcePermissionGrant = {
	type: ResourceScopeType;
	id: string;
	permissions: string[];
};

export type UserGroupSummary = {
	id: string;
	name: string;
	source: RoleAssignmentSource;
};

export type User = {
	id: string;
	username: string;
	password?: string;
	displayName?: string | null;
	email?: string | null;
	avatarUrl?: string;
	backdropUrl?: string;
	roleAssignments: RoleAssignmentSummary[];
	groups?: UserGroupSummary[];
	permissionsByEnv: Record<string, string[]>;
	resourcePermissionsByEnv?: Record<string, ResourcePermissionGrant[]>;
	isGlobalAdmin: boolean;
	canDelete: boolean;
	createdAt?: string;
	lastLogin?: string;
	updatedAt?: string;
	oidcSubjectId?: string;
	ldapId?: string;
	disabled: boolean;
	locale?: Locale | null;
	timeFormat: TimeFormat;
	fontSize?: number;
	preferences: UserPreferences;
	requiresPasswordChange: boolean;
};

/** The « Mon serveur » menu as the user arranged it: pages in their order, and usual entries removed. */
export interface MenuLayout {
	order?: string[];
	hidden?: string[];
}

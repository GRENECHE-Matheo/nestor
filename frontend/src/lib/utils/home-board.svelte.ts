// Home page (Homarr-style board): apps are found in Docker with no setup, then the user may rename,
// move, hide or add apps by hand. Only the user's changes are stored, in their preferences.
import { siteVersions, type SiteVersions } from '#lib/components/site/site.js';
import { m } from '#lib/paraglide/messages.js';
import { appOrigin, appPort, privateAddress } from '#lib/stores/private-address.svelte.js';
import userStore from '#lib/stores/user-store.svelte.js';
import type { ContainerPort, ContainerSummary } from '#lib/types/container.js';
import type { HostingGroup } from '#lib/types/hosting.js';
import type { HomeApp, HomeBoard, HomeSection, HomeWidget, HomeWidgetType } from '#lib/types/user.js';
import { hasChosenApps } from '#lib/utils/auth.js';

export const DEFAULT_SECTION_ID = 'apps';
export const GAMES_SECTION_ID = 'games';
export const HOME_WIDGET_TYPES: HomeWidgetType[] = ['clock', 'weather', 'system', 'containers', 'notes'];
const WIDGETS_SHOWN_BY_DEFAULT: HomeWidgetType[] = ['clock', 'weather', 'system', 'containers'];

const ICON_CDN = 'https://cdn.jsdelivr.net/gh/homarr-labs/dashboard-icons';
const ICON_CACHE_KEY = 'nestor.dashboard-icons';
const ICON_CACHE_MAX_AGE_MS = 7 * 24 * 60 * 60 * 1000;

type IconNames = { svg: Set<string>; png: Set<string>; compact: Map<string, string>; searchable: string[] };

function iconNames(svg: string[], png: string[]): IconNames {
	const compact = new Map<string, string>();
	for (const name of [...svg, ...png]) {
		const key = name.replace(/-/g, '');
		if (!compact.has(key)) compact.set(key, name);
	}
	const searchable = [...new Set([...svg, ...png])].filter((name) => !/-(light|dark)$/.test(name));
	return { svg: new Set(svg), png: new Set(png), compact, searchable };
}

/** Names of the dashboard-icons catalogue, loaded once and kept for a week in the browser. */
class IconCatalog {
	names = $state<IconNames | null>(null);
	#loading: Promise<void> | null = null;

	load(): Promise<void> {
		this.#loading ??= this.#fetch();
		return this.#loading;
	}

	async #fetch() {
		try {
			const cached = JSON.parse(localStorage.getItem(ICON_CACHE_KEY) ?? 'null') as {
				at: number;
				svg: string[];
				png: string[];
			} | null;
			if (cached && Date.now() - cached.at < ICON_CACHE_MAX_AGE_MS) {
				this.names = iconNames(cached.svg, cached.png);
				return;
			}
		} catch {
			// A broken cache is fetched again.
		}
		try {
			const response = await fetch(`${ICON_CDN}/tree.json`);
			if (!response.ok) return;
			const tree = (await response.json()) as { svg?: string[]; png?: string[] };
			const svg = (tree.svg ?? []).map((file) => file.replace(/\.svg$/, ''));
			const png = (tree.png ?? []).map((file) => file.replace(/\.png$/, ''));
			this.names = iconNames(svg, png);
			try {
				localStorage.setItem(ICON_CACHE_KEY, JSON.stringify({ at: Date.now(), svg, png }));
			} catch {
				// Storage full: the catalogue is simply fetched again next time.
			}
		} catch {
			// Offline: tiles show their first letter instead of an icon.
		}
	}

	has(slug: string): boolean {
		return !!this.names && (this.names.svg.has(slug) || this.names.png.has(slug));
	}

	/** Image address for an icon name or URL; null when the catalogue has no such icon. */
	url(icon: string | undefined, dark: boolean): string | null {
		if (!icon) return null;
		if (/^https?:\/\//i.test(icon)) return icon;
		const slug = slugify(icon);
		if (!slug) return null;
		if (!this.names) return `${ICON_CDN}/svg/${slug}.svg`;
		// "-light" icons are drawn for dark backgrounds, "-dark" ones for light backgrounds.
		const themed = `${slug}-${dark ? 'light' : 'dark'}`;
		for (const name of [themed, slug]) {
			if (this.names.svg.has(name)) return `${ICON_CDN}/svg/${name}.svg`;
			if (this.names.png.has(name)) return `${ICON_CDN}/png/${name}.png`;
		}
		return null;
	}

	/** Icon names starting with or containing the text, for the icon picker. */
	search(text: string, limit = 24): string[] {
		const query = slugify(text);
		if (!query || !this.names) return [];
		const all = this.names.searchable;
		const starts = all.filter((name) => name.startsWith(query));
		const contains = all.filter((name) => !name.startsWith(query) && name.includes(query));
		return [...starts.toSorted((a, b) => a.length - b.length), ...contains.toSorted()].slice(0, limit);
	}

	/** First candidate the catalogue knows, trying a few simplified spellings of each ("pihole" finds "pi-hole"). */
	guess(candidates: (string | undefined)[]): string | undefined {
		for (const candidate of candidates) {
			for (const name of iconSpellings(candidate)) {
				if (this.has(name)) return name;
				const spelled = this.names?.compact.get(name.replace(/-/g, ''));
				if (spelled) return spelled;
			}
		}
		return undefined;
	}
}

export const iconCatalog = new IconCatalog();

export function slugify(value: string): string {
	return value
		.toLowerCase()
		.normalize('NFD')
		.replace(/[̀-ͯ]/g, '')
		.replace(/\.(svg|png|webp)$/, '')
		.replace(/[^a-z0-9]+/g, '-')
		.replace(/^-+|-+$/g, '');
}

function iconSpellings(value: string | undefined): string[] {
	if (!value) return [];
	const slug = slugify(value);
	const stripped = slug.replace(/^(docker|linuxserver)-/, '').replace(/-(docker|server|app|web|ui|official|oss)$/, '');
	return [...new Set([slug, stripped, stripped.split('-')[0] ?? ''])].filter((name) => name.length > 1);
}

// --- Apps found in Docker -------------------------------------------------------------------

const LABEL_PREFIXES = ['nestor', 'homepage', 'homarr'];
/** How the server names the images it builds. */
const BUILT_HERE = 'arcane.local/';

function label(labels: Record<string, string> | undefined, ...keys: string[]): string | undefined {
	for (const prefix of LABEL_PREFIXES) {
		for (const key of keys) {
			const value = labels?.[`${prefix}.${key}`]?.trim();
			if (value) return value;
		}
	}
	return undefined;
}

/** Ports that never serve a web page (SSH, databases, game servers…). */
const NOT_WEB_PORTS = new Set([
	21, 22, 23, 25, 53, 67, 68, 110, 123, 137, 138, 139, 143, 161, 389, 445, 465, 514, 587, 636, 993, 995, 1194, 1433, 1521, 1883,
	853, 2049, 3306, 3389, 5432, 5672, 5900, 6379, 7777, 8883, 9042, 9092, 11211, 19132, 19133, 24454, 25565, 25575, 27015, 27017,
	51820
]);
const HTTPS_PORTS = new Set([443, 8443, 9443]);
/** Game and voice servers have no web page but an address that players type in their game. */
const GAME_PORTS = new Set([2456, 7777, 8211, 9987, 15636, 19132, 25565, 26900, 27015, 34197, 64738]);
const GAME_IMAGES =
	/minecraft|valheim|terraria|factorio|satisfactory|palworld|7daystodie|enshrouded|vintagestory|teamspeak|mumble|steamcmd|ark-?server|rust-?server/i;
const PREFERRED_PORTS = [80, 443, 8080, 8000, 3000, 5000, 8096, 8443, 9000, 9443, 8081, 8888];

function portRank(port: number): number {
	const index = PREFERRED_PORTS.indexOf(port);
	return index === -1 ? PREFERRED_PORTS.length : index;
}

function portUrl(ports: ContainerPort[], host: string, image = ''): string | undefined {
	const service = image.split('@')[0]?.split('/').pop()?.split(':')[0] ?? '';
	const preferred: Record<string, number> = {
		'nginx-proxy-manager': 81,
		minio: 9001,
		zoraxy: 8000,
		'all-in-one': 8080,
		sftpgo: 8080,
		syncthing: 8384,
		mailpit: 8025,
		tdarr: 8265
	};
	if (service === 'satisfactory-server') return;
	const usable = ports.filter(
		(port) =>
			port.publicPort &&
			port.type === 'tcp' &&
			!NOT_WEB_PORTS.has(port.privatePort) &&
			(!(port.ip && /^(127\.|::1$)/.test(port.ip)) || ['localhost', '127.0.0.1', '[::1]'].includes(host))
	);
	const best =
		usable.find((entry) => entry.privatePort === preferred[service]) ??
		usable.toSorted((a, b) => portRank(a.privatePort) - portRank(b.privatePort) || a.publicPort! - b.publicPort!)[0];
	if (!best?.publicPort) return undefined;
	const hostPart = publicHost(best, host);
	let scheme = HTTPS_PORTS.has(best.privatePort) ? 'https' : 'http';
	if (service === 'all-in-one' && best.privatePort === 8080) scheme = 'https';
	if (service === 'code-server' && best.privatePort === 8443) scheme = 'http';
	if (privateAddress.here) scheme = 'https';
	let path = '';
	if (service === 'pihole') path = '/admin/';
	if (service === 'plex' || service === 'pms-docker') path = '/web/';
	if (service === 'sftpgo' && best.privatePort === 8080) path = '/web/admin';
	const port = appPort(best.publicPort);
	const defaultPort = (scheme === 'http' && port === 80) || (scheme === 'https' && port === 443);
	return `${scheme}://${hostPart}${defaultPort ? '' : `:${port}`}${path}`;
}

function hostAppUrl(container: ContainerSummary, host: string) {
	if (container.hostConfig?.networkMode !== 'host') return;
	if (/(?:^|\/)home-assistant(?:[:@]|$)/i.test(container.image)) return appOrigin(host, 8123);
	if (/(?:^|\/)(?:plex|pms-docker)(?:[:@]|$)/i.test(container.image)) return `${appOrigin(host, 32400)}/web/`;
}

function publicHost(port: ContainerPort, host: string): string {
	const everywhere = privateAddress.here || !port.ip || port.ip === '0.0.0.0' || port.ip === '::';
	const boundTo = everywhere ? host : port.ip!;
	return boundTo.includes(':') && !boundTo.startsWith('[') ? `[${boundTo}]` : boundTo;
}

/** Address to type in a game, such as "192.168.1.50:25566"; undefined when the server publishes no game port. */
function gameAddress(ports: ContainerPort[], host: string): string | undefined {
	const port = ports.find(
		(candidate) =>
			candidate.publicPort &&
			GAME_PORTS.has(candidate.privatePort) &&
			!(candidate.ip && /^(127\.|::1$)/.test(candidate.ip)) &&
			// The private address only carries TCP.
			!(privateAddress.here && candidate.type === 'udp')
	);
	return port?.publicPort ? `${publicHost(port, host)}:${port.publicPort}` : undefined;
}

/** Names and addresses that only mean something at home; a public name keeps working from anywhere. */
const HOME_HOST =
	/^(?:[^.:]+|.+\.(?:local|lan|home|internal|home\.arpa)|(?:10|127|192\.168|172\.(?:1[6-9]|2\d|3[01]))\.[\d.]+)$/i;

/** The address someone saved for an app at home, turned into the one that answers here. */
function reachable(saved: string, pages: (string | undefined)[]): string {
	const link = safeLink(saved);
	if (!privateAddress.here || !link || !URL.canParse(link)) return saved;
	const { hostname, port, protocol, pathname, search, hash } = new URL(link);
	if (!HOME_HOST.test(hostname)) return saved;
	const here = String(appPort(Number(port) || (protocol === 'https:' ? 443 : 80)));
	const known = pages.find((page) => page && new URL(page).port === here);
	return known ? `${new URL(known).origin}${pathname}${search}${hash}` : saved;
}

/** Address from a Traefik router rule such as Host(`films.example.com`). */
function traefikUrl(labels: Record<string, string> | undefined): string | undefined {
	for (const [key, value] of Object.entries(labels ?? {})) {
		const router = /^traefik\.http\.routers\.([^.]+)\.rule$/.exec(key)?.[1];
		const host = router && /Host\(`([^`]+)`\)/.exec(value)?.[1];
		if (!router || !host) continue;
		const base = `traefik.http.routers.${router}`;
		const tls =
			labels?.[`${base}.tls`] === 'true' ||
			!!labels?.[`${base}.tls.certresolver`] ||
			/websecure|https/i.test(labels?.[`${base}.entrypoints`] ?? '');
		return `${tls ? 'https' : 'http'}://${host}`;
	}
	return undefined;
}

const GENERIC_SERVICE_NAMES = new Set(['app', 'web', 'server', 'main', 'service', 'frontend', 'backend', 'api', 'ui']);

export function prettyName(value: string): string {
	const spaced = value
		.replace(/[-_.]+/g, ' ')
		.replace(/\s+/g, ' ')
		.trim();
	return spaced.replace(/^\p{L}/u, (letter) => letter.toUpperCase());
}

const GENERIC_IMAGE_NAMES = new Set(['server', 'app', 'web', 'docker', 'core', 'main', 'latest', 'base', 'image']);

/** Names an image suggests: "lscr.io/linuxserver/jellyfin:latest" gives "jellyfin", "vaultwarden/server" gives "vaultwarden". */
function imageNames(image: string): string[] {
	const withoutDigest = image.split('@')[0] ?? image;
	const parts = withoutDigest.split('/');
	const last = (parts.pop() ?? '').split(':')[0] ?? '';
	const owner = parts.length > 0 && !parts.at(-1)!.includes('.') ? parts.at(-1)! : undefined;
	return GENERIC_IMAGE_NAMES.has(last) && owner ? [owner, last] : [last];
}

export type ContainerHealth = 'healthy' | 'unhealthy' | 'starting';

export type DetectedApp = {
	project?: string;
	service?: string;
	dnsPort?: number;
	webPages: string[];
	id: string;
	name: string;
	url?: string;
	icon?: string;
	iconCandidates: string[];
	setupUrl?: string;
	description?: string;
	section?: { id: string; name: string };
	/** The app this one is a copy of, made to try something. */
	original?: string;
	/** A game or voice server: shown even without a web page, with the address players connect to. */
	game: boolean;
	address?: string;
	/** Set for a website dropped on Nestor. */
	site?: SiteVersions;
	container: { id: string; name: string; state: string; health?: ContainerHealth; image: string };
};

/** Name for a tile: the container's own name when one was chosen (two Minecraft stacks may both call their service "mc"). */
function appName(containerName: string, service?: string, project?: string): string {
	// Compose names containers "project-service-1" unless container_name chose one.
	const composeDefault =
		!!project &&
		!!service &&
		[`${project}-${service}-`, `${project}_${service}_`].some((prefix) => containerName.startsWith(prefix));
	if (project && service && !composeDefault) return containerName;
	return service && !GENERIC_SERVICE_NAMES.has(service) ? service : (project ?? containerName);
}

export function detectApps(
	containers: ContainerSummary[],
	host: string,
	ownOrigin: string,
	gamesGroupName: string
): DetectedApp[] {
	const apps: DetectedApp[] = [];
	const copies: { app: DetectedApp; of: string }[] = [];
	for (const container of containers) {
		const labels = container.labels ?? {};
		if (/^(true|1|yes)$/i.test(label(labels, 'hide') ?? '')) continue;
		const containerName = (container.names?.[0] ?? container.id.slice(0, 12)).replace(/^\//, '');
		const service = labels['com.docker.compose.service'];
		const project = labels['com.docker.compose.project'];
		// Docker forgets the ports of a stopped app: without them its tile would leave the page.
		const ports = container.ports?.length ? container.ports : (container.stoppedPorts ?? []);
		const endpoint = portUrl(ports, host, container.image) ?? hostAppUrl(container, host);
		const pages = ports.map((port) => portUrl([port], host, container.image));
		const labelUrl = label(labels, 'url', 'href');
		const url = (labelUrl && reachable(labelUrl, [endpoint, ...pages])) ?? traefikUrl(labels) ?? endpoint;
		// Nestor itself is already open.
		if (labels['com.getarcaneapp.arcane'] === 'true' || (url && safeOrigin(url) === ownOrigin)) continue;
		const group = label(labels, 'group');
		const labelIcon = label(labels, 'icon');
		const webPages = [...new Set(pages.filter((u): u is string => !!u && u !== url && safeOrigin(u) !== ownOrigin))];
		// A web app forwarding a game port (a proxy, say) is not a game server.
		const game = GAME_IMAGES.test(container.image) || (!url && ports.some((port) => GAME_PORTS.has(port.privatePort)));
		let section: DetectedApp['section'];
		if (group) section = { id: `label:${slugify(group)}`, name: group };
		else if (game && !url) section = { id: GAMES_SECTION_ID, name: gamesGroupName };
		const app: DetectedApp = {
			project,
			service,
			webPages,
			dnsPort: ports.find((port) => port.privatePort === 53)?.publicPort,
			id: `docker:${containerName}`,
			setupUrl: /(?:^|\/)adguardhome(?:[:@]|$)/i.test(container.image)
				? portUrl(
						ports.filter((port) => port.privatePort === 3000),
						host
					)
				: undefined,
			name: label(labels, 'name') ?? prettyName(appName(containerName, service, project)),
			url,
			icon: labelIcon && /^https?:\/\//i.test(labelIcon) ? labelIcon : (container.iconDarkUrl ?? container.iconLightUrl),
			iconCandidates: [labelIcon, ...imageNames(container.image), service, containerName, project].filter(
				(name): name is string => !!name && !GENERIC_IMAGE_NAMES.has(name)
			),
			description: label(labels, 'description'),
			section,
			game,
			address: game ? gameAddress(ports, host) : undefined,
			site: siteVersions(container),
			container: {
				id: container.id,
				name: containerName,
				state: container.state,
				health: /\(unhealthy\)/i.test(container.status)
					? 'unhealthy'
					: /health: starting/i.test(container.status)
						? 'starting'
						: /\(healthy\)/i.test(container.status)
							? 'healthy'
							: undefined,
				image: container.image
			}
		};
		apps.push(app);
		const copyOf = label(labels, 'copy-of');
		if (copyOf) copies.push({ app, of: copyOf });
	}
	for (const { app, of } of copies) {
		const original = apps.find((other) => other.project === of && other.service === app.service);
		app.original = original?.id;
		app.name = m.copy_tile_name({ name: original?.name ?? app.name });
	}
	// Same name twice: the container's name tells them apart.
	const counts = new Map<string, number>();
	for (const app of apps) counts.set(app.name, (counts.get(app.name) ?? 0) + 1);
	return apps.map((app) => ((counts.get(app.name) ?? 0) > 1 ? { ...app, name: `${app.name} (${app.container.name})` } : app));
}

function safeOrigin(url: string): string | null {
	try {
		return new URL(url).origin;
	} catch {
		return null;
	}
}

/** Links that would run code when opened are never rendered (the server refuses to store them too). */
export function safeLink(url: string | undefined): string | null {
	const trimmed = url?.trim();
	if (!trimmed || /[\t\r\n]/.test(trimmed)) return null;
	if (/^[\w.-]+:\d+(?:[/?#]|$)/.test(trimmed)) return `http://${trimmed}`;
	const scheme = /^([a-z][a-z0-9+.-]*):/i.exec(trimmed)?.[1]?.toLowerCase();
	if (!scheme) return `http://${trimmed}`;
	return ['javascript', 'vbscript', 'data', 'file', 'blob'].includes(scheme) ? null : trimmed;
}

// --- The board as shown -----------------------------------------------------------------------

export type HomeTile = {
	id: string;
	name: string;
	url: string | null;
	icon?: string;
	description?: string;
	section: string;
	/** The group with a share that has the app, wherever this user shows its tile. */
	space?: string;
	order: number;
	hidden: boolean;
	manual: boolean;
	/** Where players connect, for game servers. */
	address?: string;
	detected?: DetectedApp;
};

export type HomeGroup = {
	id: string;
	name: string;
	collapsed: boolean;
	tiles: HomeTile[];
	/** Someone made it, so it shows even when empty; the other groups only exist through their apps. */
	made: boolean;
	/** The group's share of the server, if it has one. */
	space?: HostingGroup;
};

/** The groups that have a share of the server belong to the server, not to one user. */
export type HomeSpaces = {
	/** Unknown until they are read. */
	groups?: HostingGroup[];
	/**
	 * The user can change them: their tiles then always follow them. For the others they are only a first arrangement of
	 * their own page.
	 */
	managed: boolean;
	/** The group each tile is going to while the server moves its app. */
	moving?: Record<string, string>;
};

export type HomeLayout = { groups: HomeGroup[]; hidden: HomeTile[]; tiles: HomeTile[] };

export function spaceSectionId(spaceId: string): string {
	return `space:${spaceId}`;
}

export function buildHome(
	detected: DetectedApp[],
	board: HomeBoard | undefined,
	defaultSectionName: string,
	shared: HomeSpaces = { managed: false }
): HomeLayout {
	const saved = new Map((board?.apps ?? []).map((app) => [app.id, app]));
	const spaces = new Map((shared.groups ?? []).map((space) => [spaceSectionId(space.id), space]));
	const holders = new Map([...spaces].flatMap(([id, space]) => space.apps.map((app) => [app.composeProject, id] as const)));
	const sections: HomeSection[] = (board?.sections ?? []).filter(
		(section) => !section.id.startsWith('space:') || spaces.has(section.id)
	);
	if (!sections.some((section) => section.id === DEFAULT_SECTION_ID)) sections.unshift({ id: DEFAULT_SECTION_ID });
	for (const id of spaces.keys()) {
		if (!sections.some((section) => section.id === id)) sections.push({ id });
	}
	for (const app of detected) {
		if (app.section && !sections.some((section) => section.id === app.section!.id)) {
			sections.push({ id: app.section.id, name: app.section.name });
		}
	}
	const sectionIds = new Set(sections.map((section) => section.id));

	// Someone given chosen apps finds each of them, even one with nothing to open.
	const opened = new Set(detected.filter((app) => app.url || app.game).map((app) => app.project));
	const opensNothing = (app: DetectedApp) => !app.project || !opened.has(app.project);
	const given = (app: DetectedApp) => hasChosenApps(userStore.current) && opensNothing(app);
	// So does whoever had an app built here, such as a bot from a repository.
	const builtHere = (app: DetectedApp) => app.container.image.startsWith(BUILT_HERE) && opensNothing(app);

	const tiles: HomeTile[] = [];
	for (const app of detected.toSorted((a, b) => a.name.localeCompare(b.name))) {
		const change = saved.get(app.id);
		// A copy looks like the original, as this user has set it.
		const source = app.original ? saved.get(app.original) : undefined;
		const url = safeLink(change?.url ? reachable(change.url, [app.url, ...app.webPages]) : app.url);
		const holder = app.project ? holders.get(app.project) : undefined;
		const section =
			shared.moving?.[app.id] ?? (shared.managed ? (holder ?? change?.section) : (change?.section ?? holder)) ?? app.section?.id;
		tiles.push({
			id: app.id,
			name: change?.name || (source?.name ? m.copy_tile_name({ name: source.name }) : app.name),
			url,
			icon: change?.icon || source?.icon || app.icon || iconCatalog.guess(app.iconCandidates),
			description: change?.description || source?.description || app.description,
			section: pickSection(section, sectionIds),
			space: holder && spaces.get(holder)?.id,
			order: change?.order ?? Number.MAX_SAFE_INTEGER,
			// Services with neither a web page nor a game address (databases, tunnels…) start hidden.
			hidden: change?.hidden ?? !(board?.showAll || url || app.game || given(app) || builtHere(app)),
			manual: false,
			address: app.address,
			detected: app
		});
	}
	for (const app of board?.apps ?? []) {
		if (!app.manual) continue;
		tiles.push({
			id: app.id,
			name: app.name || app.url || '?',
			url: safeLink(app.url),
			icon: app.icon || iconCatalog.guess([app.name, hostLabel(app.url)]),
			description: app.description,
			section: pickSection(app.section, sectionIds),
			order: app.order ?? Number.MAX_SAFE_INTEGER,
			hidden: !!app.hidden,
			manual: true
		});
	}

	const byOrder = (a: HomeTile, b: HomeTile) => a.order - b.order || a.name.localeCompare(b.name);
	const groups = sections.map((section) => {
		const space = spaces.get(section.id);
		return {
			id: section.id,
			name: space?.name || section.name || (section.id === DEFAULT_SECTION_ID ? defaultSectionName : section.id),
			collapsed: !!section.collapsed,
			tiles: tiles.filter((tile) => !tile.hidden && tile.section === section.id).toSorted(byOrder),
			made: (shared.managed && !!space) || section.id.startsWith('s-'),
			space
		};
	});
	return { groups, hidden: tiles.filter((tile) => tile.hidden).toSorted(byOrder), tiles };
}

function pickSection(id: string | undefined, known: Set<string>): string {
	return id && known.has(id) ? id : DEFAULT_SECTION_ID;
}

function hostLabel(url: string | undefined): string | undefined {
	try {
		return url ? new URL(safeLink(url) ?? '').hostname.split('.')[0] : undefined;
	} catch {
		return undefined;
	}
}

export function homeWidgets(board: HomeBoard | undefined): HomeWidget[] {
	const saved = (board?.widgets ?? []).filter((widget) => HOME_WIDGET_TYPES.includes(widget.type));
	const missing = HOME_WIDGET_TYPES.filter((type) => !saved.some((widget) => widget.type === type)).map((type) => ({
		type,
		hidden: !WIDGETS_SHOWN_BY_DEFAULT.includes(type)
	}));
	return [...saved, ...missing];
}

// --- Changes (each returns a new board to save) --------------------------------------------------

export function changeApp(board: HomeBoard | undefined, id: string, change: Partial<HomeApp>): HomeBoard {
	const apps = board?.apps ?? [];
	const existing = apps.find((app) => app.id === id);
	const next: HomeApp = { ...existing, ...change, id };
	return { ...board, apps: existing ? apps.map((app) => (app.id === id ? next : app)) : [...apps, next] };
}

/** Puts tiles in a group, after its others; without a group, this page no longer says where they go. */
export function moveTiles(board: HomeBoard | undefined, ids: string[], section: string | undefined): HomeBoard {
	const stored = new Set(board?.apps?.map((app) => app.id));
	return ids
		.filter((id) => section || stored.has(id))
		.reduce<HomeBoard>((next, id) => changeApp(next, id, { section, order: undefined }), board ?? {});
}

export function forgetApp(board: HomeBoard | undefined, id: string): HomeBoard {
	return { ...board, apps: (board?.apps ?? []).filter((app) => app.id !== id) };
}

/** Saves the order of a group. */
export function orderTiles(board: HomeBoard | undefined, orderedIds: string[]): HomeBoard {
	const apps = new Map(board?.apps?.map((app) => [app.id, app]));
	orderedIds.forEach((id, index) => {
		apps.set(id, { ...apps.get(id), id, order: index * 10 });
	});
	return { ...board, apps: [...apps.values()] };
}

export function newId(prefix: string): string {
	return `${prefix}${crypto.getRandomValues(new Uint32Array(1))[0]!.toString(16).padStart(8, '0')}`;
}

/** The groups as shown, in the stored form. */
function storedSections(board: HomeBoard | undefined, current: HomeGroup[]): HomeSection[] {
	return current.map((group) => {
		let name: string | undefined = group.name;
		// The default group keeps its translated name unless renamed, and a group with a share has its own on the server.
		if (group.id === DEFAULT_SECTION_ID) name = board?.sections?.find((section) => section.id === group.id)?.name;
		else if (group.space) name = undefined;
		return { id: group.id, ...(name ? { name } : {}), ...(group.collapsed ? { collapsed: true } : {}) };
	});
}

export function addSection(board: HomeBoard | undefined, current: HomeGroup[], id: string, name: string): HomeBoard {
	return { ...board, sections: [...storedSections(board, current), { id, name }] };
}

export function changeSection(
	board: HomeBoard | undefined,
	current: HomeGroup[],
	id: string,
	change: Partial<HomeSection>
): HomeBoard {
	return {
		...board,
		sections: storedSections(board, current).map((section) => (section.id === id ? { ...section, ...change } : section))
	};
}

/** Where the tiles taken out of a group go: back where they were found, unless that is this very group. */
export function sectionAfter(id: string): string | undefined {
	return id === GAMES_SECTION_ID || id.startsWith('label:') ? DEFAULT_SECTION_ID : undefined;
}

export function removeSection(board: HomeBoard | undefined, current: HomeGroup[], id: string): HomeBoard {
	const tiles = current.find((group) => group.id === id)?.tiles ?? [];
	const section = sectionAfter(id);
	const emptied = moveTiles(
		board,
		tiles.map((tile) => tile.id),
		section
	);
	return {
		...emptied,
		sections: storedSections(board, current).filter((stored) => stored.id !== id),
		apps: (emptied.apps ?? []).map((app) => (app.section === id ? { ...app, section } : app))
	};
}

/** Gives a group another ID, in the same place on the page: it got a share of the server, or lost it. */
export function replaceSection(
	board: HomeBoard | undefined,
	current: HomeGroup[],
	id: string,
	next: { id: string; name?: string }
): HomeBoard {
	return {
		...board,
		sections: storedSections(board, current).map((section) =>
			section.id === id ? { ...next, ...(section.collapsed ? { collapsed: true } : {}) } : section
		),
		apps: (board?.apps ?? []).map((app) => (app.section === id ? { ...app, section: next.id } : app))
	};
}

/** Makes two groups change places. */
export function swapSections(board: HomeBoard | undefined, current: HomeGroup[], id: string, other: string): HomeBoard {
	const sections = storedSections(board, current);
	const from = sections.findIndex((section) => section.id === id);
	const to = sections.findIndex((section) => section.id === other);
	if (from < 0 || to < 0) return board ?? {};
	[sections[from], sections[to]] = [sections[to]!, sections[from]!];
	return { ...board, sections };
}

// --- Reachability of apps added by hand ------------------------------------------------------------

/** True when the browser reaches the address; opaque no-cors replies are enough to know it is up. */
export async function probe(url: string, timeoutMs = 6000): Promise<boolean> {
	if (!/^https?:\/\//i.test(url)) return true;
	try {
		await fetch(url, { mode: 'no-cors', cache: 'no-store', signal: AbortSignal.timeout(timeoutMs) });
		return true;
	} catch {
		return false;
	}
}

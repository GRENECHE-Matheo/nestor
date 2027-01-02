import { Zip, ZipDeflate, ZipPassThrough } from 'fflate';

import { m } from '#lib/paraglide/messages.js';
import { LOCAL_DOCKER_ENVIRONMENT_ID } from '#lib/stores/environment.store.svelte.js';
import type { ContainerSummary } from '#lib/types/container.js';
import type { AppReference, SiteObstacle } from '#lib/types/install.js';
import { hasPermission } from '#lib/utils/auth.js';
import { formatDateTime } from '#lib/utils/formatting.js';

/** What someone dropped or chose: the browser only says what it is during the drop itself. */
export interface DroppedSite {
	/** Name of the folder or of the archive. */
	name: string;
	files: () => Promise<SiteFile[]>;
}

interface SiteFile {
	path: string;
	file: File;
}

/** A website shown by Nestor, as its container tells it. */
export interface ShownSite {
	projectId: string;
	name: string;
}

/** The version of a website that is shown, and the one before it, by the moment they came. */
export interface SiteVersions {
	current: string;
	before?: string;
}

/** Said when what was dropped cannot be a website. */
export class SiteRefused extends Error {
	constructor(readonly obstacle: SiteObstacle) {
		super(obstacle);
	}
}

const SITE_LABEL = 'io.nestor.site';
const BEFORE_LABEL = 'io.nestor.site.before';
const COPY_LABEL = 'nestor.copy-of';
const MAX_FILES = 20_000;
const MAX_BYTES = 1024 ** 3;
const TEXT = /\.(html?|css|m?js|json|map|svg|xml|txt|md|csv|webmanifest|wasm)$/i;
/** What the tools call a page that nobody named. */
const NO_TITLE =
	/^(document|untitled.*|sans titre|index|home|accueil|react app|(vite|vue|svelte|angular|next).{0,12}(app|js|ts)?)$/i;
/** Hidden files may hold secrets, and the others are what tools and systems leave: the server takes none of them. */
const LEFT_OUT = /^(\.(?!well-known$).*|__MACOSX|node_modules|thumbs\.db|desktop\.ini)$/i;

/** The name to propose for a website: the one of its first page, or of what was dropped. */
export function proposedName(title: string | undefined, dropped: string): string {
	if (title && !(dropped && NO_TITLE.test(title))) return title;
	return dropped || m.site_default_name();
}

export const canShowSites = () =>
	hasPermission('projects:create', LOCAL_DOCKER_ENVIRONMENT_ID) && hasPermission('projects:deploy', LOCAL_DOCKER_ENVIRONMENT_ID);

export const canChangeSites = () => canShowSites() && hasPermission('projects:update', LOCAL_DOCKER_ENVIRONMENT_ID);

/** Tells whether files are being dragged, and not a tile or a link of the page. */
export const dragsFiles = (event: DragEvent) => !!event.dataTransfer?.types.includes('Files');

export function droppedSite(data: DataTransfer): DroppedSite | undefined {
	const entries = [...data.items].map((item) => item.webkitGetAsEntry()).filter((entry) => entry !== null);
	if (entries.length === 0) return undefined;
	const [first] = entries;
	return {
		name: entries.length === 1 && first ? bareName(first.name) : '',
		files: async () => {
			const found: SiteFile[] = [];
			for (const entry of entries) await collect(entry, found);
			return found;
		}
	};
}

export function chosenSite(list: FileList | null): DroppedSite | undefined {
	const files = [...(list ?? [])].map((file) => ({ path: file.webkitRelativePath || file.name, file }));
	const [first] = files;
	if (!first) return undefined;
	return {
		name: bareName(first.path.split('/')[0] ?? ''),
		files: () => Promise.resolve(files.filter(({ path }) => !path.split('/').some((part) => LEFT_OUT.test(part))))
	};
}

const bareName = (name: string) => name.replace(/\.zip$/i, '');

async function collect(entry: FileSystemEntry, found: SiteFile[]): Promise<void> {
	if (LEFT_OUT.test(entry.name)) return;
	if (entry.isFile) {
		const file = await new Promise<File>((resolve, reject) => (entry as FileSystemFileEntry).file(resolve, reject));
		found.push({ path: entry.fullPath.replace(/^\//, ''), file });
		if (found.length > MAX_FILES) throw new SiteRefused('tooBig');
		return;
	}
	const reader = (entry as FileSystemDirectoryEntry).createReader();
	// A browser gives the content of a folder piece by piece.
	for (;;) {
		const some = await new Promise<FileSystemEntry[]>((resolve, reject) => reader.readEntries(resolve, reject));
		if (some.length === 0) return;
		for (const inner of some) await collect(inner, found);
	}
}

/** The archive to send: the one that was dropped, or one made of its files. */
export async function packSite(site: DroppedSite, signal: AbortSignal): Promise<File> {
	const files = await site.files();
	const [first] = files;
	if (files.length === 1 && first && /\.zip$/i.test(first.file.name)) {
		if (first.file.size > MAX_BYTES) throw new SiteRefused('tooBig');
		return first.file;
	}
	if (files.length > MAX_FILES || files.reduce((size, { file }) => size + file.size, 0) > MAX_BYTES)
		throw new SiteRefused('tooBig');
	const parts: Uint8Array<ArrayBuffer>[] = [];
	const archive = new Zip((error, part) => {
		if (error) throw error;
		parts.push(new Uint8Array(part));
	});
	for (const { path, file } of files) {
		signal.throwIfAborted();
		const entry = TEXT.test(path) ? new ZipDeflate(path, { level: 6 }) : new ZipPassThrough(path);
		archive.add(entry);
		const reader = file.stream().getReader();
		for (let read = await reader.read(); !read.done; read = await reader.read()) entry.push(read.value);
		entry.push(new Uint8Array(0), true);
	}
	archive.end();
	return new File(parts, `${site.name || 'site'}.zip`, { type: 'application/zip' });
}

/** The websites that can get a new version, by name. */
export function shownSites(containers: ContainerSummary[], references: AppReference[]): ShownSite[] {
	// A website that is changing version has two containers for a moment.
	const found = new Map<string, ShownSite>();
	for (const container of containers) {
		if (!siteVersions(container)) continue;
		const project = container.labels['com.docker.compose.project'];
		const reference = references.find((app) => !app.isArchived && (app.composeProjectName || app.name) === project);
		if (reference) found.set(reference.id, { projectId: reference.id, name: container.labels['nestor.name'] || reference.name });
	}
	const sites = [...found.values()].toSorted((one, other) => one.name.localeCompare(other.name));
	// Two websites of the same name are told apart by their project.
	return sites.map((site) =>
		sites.some((other) => other !== site && other.name === site.name)
			? { ...site, name: `${site.name} (${references.find((app) => app.id === site.projectId)?.name})` }
			: site
	);
}

/** Undefined for the apps that are not websites dropped on Nestor. */
export function siteVersions({ labels }: ContainerSummary): SiteVersions | undefined {
	const current = labels?.[SITE_LABEL];
	// A copy made to try something keeps the version it was made with.
	return current && !labels[COPY_LABEL] ? { current, before: labels[BEFORE_LABEL] || undefined } : undefined;
}

/** « 20270102-103000 », in the time of Greenwich, as a date to read. */
export function versionDate(version: string): string {
	const instant = version.replace(/^(\d{4})(\d\d)(\d\d)-(\d\d)(\d\d)(\d\d)$/, '$1-$2-$3T$4:$5:$6Z');
	return formatDateTime(instant, { dateStyle: 'medium', includeSeconds: false });
}

export function obstacleText(obstacle: SiteObstacle): string {
	switch (obstacle) {
		case 'unbuilt':
			return m.site_obstacle_unbuilt();
		case 'php':
			return m.site_obstacle_php();
		case 'locked':
			return m.site_obstacle_locked();
		case 'tooBig':
			return m.site_obstacle_too_big();
		case 'broken':
			return m.site_obstacle_broken();
		default:
			return m.site_obstacle_nothing();
	}
}

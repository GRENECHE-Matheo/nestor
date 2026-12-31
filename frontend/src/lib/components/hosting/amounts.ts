import { m } from '#lib/paraglide/messages.js';
import { getLocale } from '#lib/paraglide/runtime.js';
import type { HostingAppNeeds, HostingOverview, HostingSpace } from '#lib/types/hosting.js';

export const NANO_PER_CPU = 1_000_000_000;
/** The finest processor share. */
export const NANO_PER_CPU_HUNDREDTH = NANO_PER_CPU / 100;
export const MIB = 1024 * 1024;
/** What dragging an app carries: the app and the space it comes from, if any. */
export const APP_DRAG_TYPE = 'application/x-nestor-app';

/** Colours of the spaces, the same on the gauge and on their cards: neighbours differ in lightness. */
const SPACE_COLORS = ['bg-(--chart-2)', 'bg-(--chart-1)', 'bg-(--chart-4)', 'bg-(--chart-3)', 'bg-(--chart-5)'] as const;

export function spaceColor(index: number): string {
	return SPACE_COLORS[index % SPACE_COLORS.length] ?? SPACE_COLORS[0];
}

/** Memory in the reader's own units: "1.6 GB", "1,6 Go". */
export function memory(value: number): string {
	const mib = value / MIB;
	// Something small is not nothing.
	let [amount, unit] = [value > 0 ? Math.max(1, Math.round(mib)) : 0, 'megabyte'];
	if (mib >= 1024 * 1024) [amount, unit] = [mib / 1024 / 1024, 'terabyte'];
	else if (mib >= 1024) [amount, unit] = [mib / 1024, 'gigabyte'];
	return new Intl.NumberFormat(getLocale(), { style: 'unit', unit, maximumFractionDigits: amount < 100 ? 1 : 0 }).format(amount);
}

export function cpu(nano: number): string {
	const cores = Math.round((nano / NANO_PER_CPU) * 100) / 100;
	const count = new Intl.NumberFormat(getLocale(), { maximumFractionDigits: 2 }).format(cores);
	return new Intl.PluralRules(getLocale()).select(cores) === 'one' ? m.spaces_core({ count }) : m.spaces_cores({ count });
}

export function percent(value: number): string {
	return new Intl.NumberFormat(getLocale(), { style: 'percent' }).format(value / 100);
}

export type AppDrag = { projectId: string; from?: string };

/** The smallest memory share, in MiB, that keeps these apps running. */
export function memoryNeeded(apps: { minMemoryBytes: number }[]): number {
	return apps.reduce((total, app) => total + Math.ceil(app.minMemoryBytes / MIB), 0);
}

/**
 * The most a space can have once it holds these apps, in MiB and hundredths of a core: they then no longer count among
 * the others. It can always keep what it has.
 */
export function roomFor(
	overview: HostingOverview,
	spaceId: string | undefined,
	apps: HostingAppNeeds[]
): { memory: number; cpu: number } {
	const room = (
		unit: number,
		usable: number,
		others: number,
		counted: (app: HostingAppNeeds) => number,
		share: (space: HostingSpace) => number
	) => {
		const taken = overview.spaces.reduce((total, space) => total + (space.id === spaceId ? 0 : share(space)), 0);
		const outside = apps.reduce((total, app) => total - counted(app), others);
		const present = overview.spaces.find((space) => space.id === spaceId);
		return Math.max(present ? share(present) / unit : 0, Math.floor((usable - taken) / unit - Math.ceil(outside / unit)));
	};
	return {
		memory: room(
			MIB,
			overview.memoryTotalBytes - overview.systemMemoryBytes,
			overview.othersMemoryBytes,
			(app) => app.countedMemoryBytes,
			(space) => space.memoryBytes
		),
		cpu: room(
			NANO_PER_CPU_HUNDREDTH,
			overview.cpuCount * NANO_PER_CPU - overview.systemCpuNano,
			overview.othersCpuNano,
			(app) => app.countedCpuNano,
			(space) => space.cpuNano
		)
	};
}

/** How the server splits a total: following the weights, but never under anyone's floor. */
export function spread(total: number, floors: number[], weights: number[]): number[] {
	const atFloor = floors.map(() => false);
	for (;;) {
		const left = total - floors.reduce((sum, floor, index) => sum + (atFloor[index] ? floor : 0), 0);
		const weight = weights.reduce((sum, value, index) => sum + (atFloor[index] ? 0 : value), 0);
		const parts = weights.map((value, index) => (atFloor[index] ? floors[index]! : (left * value) / weight));
		const short = parts.findIndex((part, index) => !atFloor[index] && part < floors[index]!);
		if (short === -1) return parts;
		atFloor[short] = true;
	}
}

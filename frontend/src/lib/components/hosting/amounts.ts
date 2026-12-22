import { m } from '#lib/paraglide/messages.js';
import { getLocale } from '#lib/paraglide/runtime.js';

export const NANO_PER_CPU = 1_000_000_000;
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
	const [amount, unit] = mib >= 1024 ? [mib / 1024, 'gigabyte'] : [Math.round(mib), 'megabyte'];
	return new Intl.NumberFormat(getLocale(), { style: 'unit', unit, maximumFractionDigits: 1 }).format(amount);
}

export function cpu(nano: number): string {
	const cores = Math.round((nano / NANO_PER_CPU) * 100) / 100;
	const count = new Intl.NumberFormat(getLocale(), { maximumFractionDigits: 2 }).format(cores);
	return new Intl.PluralRules(getLocale()).select(cores) === 'one' ? m.spaces_core({ count }) : m.spaces_cores({ count });
}

export type AppDrag = { projectId: string; from?: string };

/** The smallest memory share, in MiB, that gives each of these apps what the hungriest one uses now. */
export function memoryNeeded(apps: { usedMemoryBytes: number }[]): number {
	const each = Math.max(16, ...apps.map((app) => Math.ceil(app.usedMemoryBytes / MIB)));
	return each * Math.max(1, apps.length);
}

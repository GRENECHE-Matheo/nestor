import { m } from '#lib/paraglide/messages.js';
import { bytes } from '#lib/utils/formatting.js';

export const NANO_PER_CPU = 1_000_000_000;
export const MIB = 1024 * 1024;
/** What dragging an app carries: the app and the space it comes from, if any. */
export const APP_DRAG_TYPE = 'application/x-nestor-app';

/** Colours of the spaces, the same on the gauge and on their cards. */
const SPACE_COLORS = ['bg-chart-2', 'bg-chart-4', 'bg-chart-1', 'bg-chart-5', 'bg-chart-3'];

export function spaceColor(index: number): string {
	return SPACE_COLORS[index % SPACE_COLORS.length] ?? 'bg-chart-2';
}

export function memory(value: number): string {
	return bytes.format(value, { decimalPlaces: 1 }) ?? '';
}

export function cpu(nano: number): string {
	return m.resources_cores({
		count: (nano / NANO_PER_CPU).toLocaleString(undefined, {
			maximumFractionDigits: 2
		})
	});
}

export type AppDrag = { projectId: string; from?: string };

import type { ProjectBackup } from '#lib/types/project.js';
import { instantEpochMilliseconds } from '#lib/utils/formatting.js';

/** A time when several apps of a group had just been copied, with the copy of each, by project. */
export type GroupMoment = { id: string; at: string; copies: Map<string, ProjectBackup> };

/** Apps copied one after the other belong together, until none has been for this long. */
const APART = 45 * 60_000;

const time = (value: string | undefined) => instantEpochMilliseconds(value) ?? 0;

/** Splits copies, the oldest first, where nothing was copied for a while. */
function sittings(copies: ProjectBackup[]): ProjectBackup[][] {
	const all: ProjectBackup[][] = [];
	let end = -Infinity;
	for (const copy of copies) {
		if (time(copy.createdAt) - end < APART) all.at(-1)?.push(copy);
		else all.push([copy]);
		end = Math.max(end, time(copy.completedAt ?? copy.createdAt));
	}
	return all;
}

/** The times one can bring a group back to, the latest first. */
export function groupMoments(copies: ProjectBackup[]): GroupMoment[] {
	// What was copied to undo a return is not a state anyone chose to keep.
	const kept = copies
		.filter((copy) => copy.trigger !== 'safety')
		.toSorted((one, other) => time(one.createdAt) - time(other.createdAt));
	const moments: GroupMoment[] = [];
	for (const sitting of sittings(kept).toReversed()) {
		const used = new Set<string>();
		for (const latest of sitting.toReversed()) {
			if (used.has(latest.id)) continue;
			// Each app as it was then, or else as it was first copied after.
			const state = new Map<string, ProjectBackup>();
			for (const copy of sitting) {
				if (!state.has(copy.projectId) || time(copy.createdAt) <= time(latest.createdAt)) state.set(copy.projectId, copy);
			}
			for (const copy of state.values()) used.add(copy.id);
			if (state.size > 1) moments.push({ id: latest.id, at: latest.createdAt, copies: state });
		}
	}
	return moments;
}

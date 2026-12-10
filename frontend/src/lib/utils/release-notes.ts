import { getLocale } from '#lib/paraglide/runtime.js';
import type { ReleaseNote } from '#lib/types/version.js';

const RELEASE_VERSION = /^v?(\d+)\.(\d+)\.(\d+)/;

/** True for a released version such as "0.2.1" or "v0.2.1"; development builds ("dev") are not. */
export function isReleaseVersion(version: string | undefined): version is string {
	return !!version && RELEASE_VERSION.test(version.trim());
}

/** Orders two released versions by their numbers; anything after the third number is ignored. */
export function compareVersions(a: string, b: string): number {
	const parts = (version: string) => (RELEASE_VERSION.exec(version.trim()) ?? []).slice(1, 4).map(Number);
	const [left, right] = [parts(a), parts(b)];
	for (let index = 0; index < 3; index++) {
		const difference = (left[index] ?? 0) - (right[index] ?? 0);
		if (difference !== 0) return difference;
	}
	return 0;
}

/** Releases newer than `after` up to and including `upTo`, newest first. */
export function releasesSince(releases: ReleaseNote[], after: string, upTo: string): ReleaseNote[] {
	return releases
		.filter((release) => compareVersions(release.version, after) > 0 && compareVersions(release.version, upTo) <= 0)
		.toSorted((a, b) => compareVersions(b.version, a.version));
}

export function releaseDate(release: ReleaseNote): string {
	const date = new Date(release.publishedAt);
	return Number.isNaN(date.getTime())
		? ''
		: date.toLocaleDateString(getLocale(), { day: 'numeric', month: 'long', year: 'numeric' });
}

/** Releases grouped by the month they came out, for the history list. */
export function releasesByMonth(releases: ReleaseNote[]): { month: string; releases: ReleaseNote[] }[] {
	const groups: { month: string; releases: ReleaseNote[] }[] = [];
	for (const release of releases) {
		const date = new Date(release.publishedAt);
		const month = Number.isNaN(date.getTime()) ? '' : date.toLocaleDateString(getLocale(), { month: 'long', year: 'numeric' });
		const last = groups.at(-1);
		if (last?.month === month) last.releases.push(release);
		else groups.push({ month, releases: [release] });
	}
	return groups;
}

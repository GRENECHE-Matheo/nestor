export type VersionInfo = {
	currentVersion: string;
	currentTag?: string;
	currentDigest?: string;
	digestPinned?: boolean;
	displayVersion: string;
	revision: string;
	shortRevision: string;
	goVersion: string;
	nodeVersion: string;
	svelteKitVersion: string;
	enabledFeatures?: string[];
	buildTime?: string;
	isSemverVersion: boolean;
	isStableVersion: boolean;
	newestVersion?: string;
	newestDigest?: string;
	updateAvailable: boolean;
	releaseUrl?: string;
	releaseNotes?: string;
	releasedAt?: string;
};

export type ReleaseNoteKind = 'new' | 'improved' | 'fixed';

export type ReleaseNoteItem = {
	kind: ReleaseNoteKind;
	text: string;
};

/** A published Nestor release and what it added, improved or fixed. */
export type ReleaseNote = {
	version: string;
	name: string;
	publishedAt: string;
	url: string;
	items: ReleaseNoteItem[];
};

export type ReleaseNotes = {
	releases: ReleaseNote[];
};

/** Why an app cannot join a space. */
export type HostingAppReason = 'not-running' | 'nestor';

/** What an app asks of the space it joins. */
export interface HostingAppNeeds {
	/** The app's Compose project, as its containers carry it. */
	composeProject: string;
	/** The least the app can be given: what it uses now, and a margin. */
	minCpuNano: number;
	minMemoryBytes: number;
	/** What the app counts for among the apps in no space, which it frees by joining one. */
	countedCpuNano: number;
	countedMemoryBytes: number;
}

/** An app in no space. */
export interface HostingOverviewApp extends HostingAppNeeds {
	projectId: string;
	name: string;
	reason?: HostingAppReason;
}

/** An app in a space, with its part of the space's share. */
export interface HostingSpaceApp extends HostingAppNeeds {
	projectId: string;
	name: string;
	cpuNano: number;
	memoryBytes: number;
	/** How much of the share the app gets, compared with the other apps' weights. */
	weight: number;
	running: boolean;
	/** Docker holds the app to its part right now. */
	limited: boolean;
}

export interface HostingSpace {
	id: string;
	name: string;
	apps: HostingSpaceApp[];
	revision: number;
	/** The space's share of the server; zero before one is set. */
	cpuNano: number;
	memoryBytes: number;
}

export interface HostingReason {
	code: string;
	resource: string;
	message: string;
}

/** The server, what is kept for the system and for apps in no space, and every space. */
export interface HostingOverview {
	observedAt: string;
	spaces: HostingSpace[];
	apps: HostingOverviewApp[];
	reasons: HostingReason[];
	cpuCount: number;
	memoryTotalBytes: number;
	systemCpuNano: number;
	systemMemoryBytes: number;
	othersCpuNano: number;
	othersMemoryBytes: number;
	estimatedCpuNano: number;
	estimatedMemoryBytes: number;
	freeCpuNano: number;
	freeMemoryBytes: number;
}

export interface HostingGroupApp {
	projectId: string;
	name: string;
	composeProject: string;
	/** The app this one is a copy of, made to try something. */
	copyOf?: string;
}

/** A space as the home page shows it: a group that has a share of the server. */
export interface HostingGroup {
	id: string;
	name: string;
	apps: HostingGroupApp[];
	revision: number;
	/** When its apps stop by themselves; missing for a group that is there to stay. */
	trialEndsAt?: string;
	/** When they were stopped, once they were. */
	trialEndedAt?: string;
	/** The group's share of the server; zero before one is set. */
	cpuNano: number;
	memoryBytes: number;
	/** After a change: why some limits could not be set yet. */
	problem?: string;
}

/** Everything a group with a share is made of, saved at once. */
export interface SaveHostingGroup {
	name: string;
	projectIds: string[];
	cpus: number;
	memoryMiB: number;
	revision?: number;
	/** Days from now until its apps stop, 0 for a group that stays; left as it is when missing. */
	trialDays?: number;
}

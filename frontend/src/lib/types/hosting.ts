/** Why an app cannot join a space. */
export type HostingAppReason = 'not-running' | 'several-containers' | 'nestor';

/** An app in no space. */
export interface HostingOverviewApp {
	projectId: string;
	name: string;
	reason?: HostingAppReason;
	/** Memory the app uses now; zero when it is stopped. */
	usedMemoryBytes: number;
}

/** An app in a space, with its part of the space's share. */
export interface HostingSpaceApp {
	projectId: string;
	name: string;
	cpuNano: number;
	memoryBytes: number;
	/** Docker holds the app to its part right now. */
	limited: boolean;
	/** Memory the app uses now; zero when it is stopped. */
	usedMemoryBytes: number;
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

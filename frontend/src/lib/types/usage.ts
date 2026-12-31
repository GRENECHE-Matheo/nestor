export type UsageAlertCode = 'disk-full' | 'server-memory' | 'server-cpu' | 'app-memory' | 'app-cpu';

/** An average over one step of the period; `at` is its start, in Unix seconds. */
export type UsagePoint = { at: number; cpuNano: number; memoryBytes: number };

export type UsageApp = {
	projectId: string;
	name: string;
	/** Name of the space the app is in. */
	space?: string;
	points: UsagePoint[];
	cpuNano: number;
	memoryBytes: number;
	running: boolean;
};

export type UsageAlert = {
	since: string;
	code: UsageAlertCode;
	/** The app the alert is about, or the one that uses the most when it is about the server. */
	projectId?: string;
	name?: string;
	/** Bytes, or billionths of a processor core. */
	used: number;
	limit: number;
};

/** What the server and its apps use, now and over a period; no points for now. */
export type Usage = {
	measuredAt: string | null;
	alerts: UsageAlert[];
	apps: UsageApp[];
	server: UsagePoint[];
	stepSeconds: number;
	cpuNano: number;
	cpuTotalNano: number;
	memoryBytes: number;
	memoryTotalBytes: number;
	diskFreeBytes: number;
	diskTotalBytes: number;
};

export type UsagePeriod = 'now' | 'day' | 'week';

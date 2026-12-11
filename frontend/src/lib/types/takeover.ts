/** An app that runs outside Nestor (started by another tool or by hand), that Nestor can take over. */
export interface TakeoverApp {
	containerId: string;
	name: string;
	project?: string;
	manager?: 'portainer' | 'compose';
	containers: string[];
}

export interface TakeoverPack {
	url: string;
	shareAddress?: string;
	sharePort?: number;
	portTakenBy?: string;
	required: boolean;
	shared: boolean;
}

/** What taking an app over does, before anything is done. */
export interface TakeoverPlan {
	name: string;
	project?: string;
	manager?: 'portainer' | 'compose';
	blocked?: 'self' | 'managed' | 'internal' | 'swarm';
	compose?: string;
	containers: string[];
	players?: string[];
	notes?: string[];
	pack?: TakeoverPack;
	running: boolean;
	minecraft: boolean;
}

export interface TakeoverResult {
	projectId: string;
	projectName: string;
	containers?: Record<string, string>;
	backup?: string;
	packError?: string;
	packTaken: boolean;
	notes?: string[];
}

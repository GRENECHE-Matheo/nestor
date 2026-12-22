/** A PC of the home network that Nestor can wake up (« Mes PC »). */
export interface Computer {
	id: string;
	name: string;
	/** Address of its network card, such as AA:BB:CC:DD:EE:FF. */
	mac: string;
	/** IP address or host name, used to tell whether it is on. */
	address?: string;
}

export interface ComputerInput {
	name: string;
	mac: string;
	address?: string;
}

export interface ComputerState extends Computer {
	/** Whether it answers on the network; absent when it has no address. */
	online?: boolean;
	/** The Nestor app installed on this PC, when one is linked: it lets Nestor turn the PC off. */
	agent?: ComputerAgent;
}

export interface ComputerAgent {
	connected: boolean;
	seenAt?: string;
	os?: string;
	version?: string;
	restart?: boolean;
}

export type ComputerOrder = 'shutdown' | 'restart' | 'sleep';

/** What a device of the home network seems to be. */
export type DeviceKind =
	| 'router'
	| 'server'
	| 'computer'
	| 'laptop'
	| 'phone'
	| 'tablet'
	| 'console'
	| 'tv'
	| 'printer'
	| 'speaker'
	| 'camera'
	| 'smart';

/** A device found on the home network, to add as a PC. */
export interface NetworkDevice {
	ip: string;
	mac: string;
	/** Name it gave, or the home router gave. */
	name?: string;
	/** Maker of its network card, such as MSI. */
	vendor?: string;
	/** What it seems to be; absent when unknown. */
	kind?: DeviceKind;
	/** Whether it is the home router. */
	router?: boolean;
	/** Whether it is the server Nestor runs on. */
	self?: boolean;
	/** Whether it is already in the list. */
	known: boolean;
}

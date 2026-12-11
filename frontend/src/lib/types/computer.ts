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
}

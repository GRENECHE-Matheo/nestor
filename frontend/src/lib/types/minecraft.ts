/** A Minecraft Java server: a container of the itzg/minecraft-server image. */
export interface MinecraftServer {
	id: string;
	name: string;
	/** Container state, such as running, paused or exited. */
	state: string;
	/** Server type, such as VANILLA, PAPER or FABRIC. */
	type?: string;
	version?: string;
	motd?: string;
	/** Port players connect to on the host; absent when none is published. */
	port?: number;
	/** Who is online; absent while the server is stopped or does not answer. */
	players?: MinecraftPlayers;
}

export interface MinecraftPlayers {
	names: string[];
	online: number;
	max: number;
}

/** Who may join a server, and who may run its commands. */
export interface MinecraftAccess {
	whitelist: string[];
	operators: string[];
}

export type MinecraftList = 'whitelist' | 'operators';

/** Settings of server.properties Nestor can change; a locked one is fixed by a variable of the container. */
export interface MinecraftSettings {
	values: Record<string, string>;
	locked: Record<string, string>;
}

/** A resource pack Nestor keeps for a server. */
export interface MinecraftPack {
	name: string;
	sha1: string;
	size: number;
	uploadedAt: string;
}

/** The pack a server offers, and where the players download it from. */
export interface MinecraftPackState {
	pack?: MinecraftPack;
	url?: string;
	address: string;
	required: boolean;
	managedElsewhere: boolean;
	fromInternet: boolean;
	/** Where the pack is set, when it is set in the server's configuration. */
	project?: string;
	manager?: 'portainer';
	variables?: string[];
}

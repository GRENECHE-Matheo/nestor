export type FileSharingState = 'off' | 'starting' | 'on' | 'stopped' | 'failed';

export interface FileShare {
	/** Name of the share on the network. */
	name: string;
	/** Folder of the server; empty for a new one, which Nestor makes. */
	folder: string;
	writers: string[];
	readers: string[];
}

export interface FileSharing {
	state: FileSharingState;
	/** Why it failed, when the interface can explain it. */
	reason?: 'portTaken' | 'folderGone' | 'stillOpen';
	problem?: string;
	/** To give back with a change: the server refuses it if someone else changed the shares meanwhile. */
	revision?: string;
	shares: FileShare[];
	people: string[];
	port: number;
}

export interface FileSharingChange {
	revision?: string;
	shares: FileShare[];
	/** Someone without a password here keeps theirs. */
	people: { name: string; password?: string }[];
}

export interface ServerFolder {
	path: string;
	/** It cannot be shared itself, although what is inside may be. */
	refused?: 'system' | 'settings';
	usedBy?: string[];
}

export interface ServerFolders extends Omit<ServerFolder, 'usedBy'> {
	folders: ServerFolder[];
	/** Where to start: the folders the apps use, and those of earlier shares. */
	suggested: ServerFolder[];
	truncated: boolean;
}

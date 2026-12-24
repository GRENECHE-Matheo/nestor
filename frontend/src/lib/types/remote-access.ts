export type RemoteAccessState = 'off' | 'starting' | 'signIn' | 'approval' | 'https' | 'certificate' | 'ready' | 'failed';

export interface RemoteDevice {
	name: string;
	os: string;
	online: boolean;
	lastSeen?: string;
}

export interface RemoteAccess {
	state: RemoteAccessState;
	/** Page of the private network where the user has something to accept. */
	actionUrl?: string;
	address?: string;
	account?: string;
	expiresAt?: string;
	problem?: string;
	devices: RemoteDevice[];
	/** Whether the apps answer on the private address too. */
	apps: boolean;
	/** The server itself cannot reach its apps, for example behind a firewall. */
	appsBlocked: boolean;
}

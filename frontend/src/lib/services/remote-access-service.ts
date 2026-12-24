import type { RemoteAccess } from '#lib/types/remote-access.js';

import BaseAPIService from './api-service';

// « Accéder de partout » belongs to the Nestor server, not to an environment, so these calls take no environment.
class RemoteAccessService extends BaseAPIService {
	async get(): Promise<RemoteAccess> {
		return this.handleResponse(this.api.get('/remote-access'));
	}

	async connect(): Promise<RemoteAccess> {
		return this.handleResponse(this.api.post('/remote-access/connect'));
	}

	/** Asks for a new sign-in link before the current sign-in expires. */
	async renew(): Promise<RemoteAccess> {
		return this.handleResponse(this.api.post('/remote-access/renew'));
	}

	async setApps(apps: boolean): Promise<RemoteAccess> {
		return this.handleResponse(this.api.put('/remote-access', { apps }));
	}

	async disconnect(): Promise<RemoteAccess> {
		return this.handleResponse(this.api.delete('/remote-access'));
	}
}

export const remoteAccessService = new RemoteAccessService();

import type { HostingGroup, HostingOverview, SaveHostingGroup } from '#lib/types/hosting.js';
import type { Usage, UsagePeriod } from '#lib/types/usage.js';

import BaseAPIService from './api-service';

// Spaces: shares of the server that their apps split between them, held by Docker limits on each app.
class HostingService extends BaseAPIService {
	private base(environmentId: string) {
		return `/agents/${environmentId}/projects/hosting`;
	}

	async overview(environmentId: string): Promise<HostingOverview> {
		return this.handleResponse(this.api.get(`${this.base(environmentId)}/overview`));
	}

	async usage(environmentId: string, period: UsagePeriod): Promise<Usage> {
		return this.handleResponse(this.api.get(`${this.base(environmentId)}/usage`, { params: { period } }));
	}

	/** The spaces with their share and apps, without measuring the server. */
	async groups(environmentId: string): Promise<HostingGroup[]> {
		return this.handleResponse(this.api.get(`${this.base(environmentId)}/groups`));
	}

	/** Saves a space's name, share and apps at once, and creates it when no ID is given. Apps of another space leave it. */
	async saveGroup(environmentId: string, id: string | undefined, group: SaveHostingGroup): Promise<HostingGroup> {
		if (!id) return this.handleResponse(this.api.post(`${this.base(environmentId)}/groups`, group));
		return this.handleResponse(this.api.put(`${this.base(environmentId)}/groups/${encodeURIComponent(id)}`, group));
	}

	/** Stops the apps of a space in some days from now, or never with 0. */
	async setTrial(environmentId: string, id: string, days: number): Promise<HostingGroup> {
		return this.handleResponse(this.api.put(`${this.base(environmentId)}/groups/${encodeURIComponent(id)}/trial`, { days }));
	}

	async createSpace(environmentId: string, name: string): Promise<{ id: string; revision: number }> {
		return this.handleResponse(this.api.post(`${this.base(environmentId)}/spaces`, { name }));
	}

	async renameSpace(environmentId: string, id: string, revision: number, name: string): Promise<void> {
		await this.handleResponse(this.api.patch(`${this.base(environmentId)}/spaces/${encodeURIComponent(id)}`, { name, revision }));
	}

	async setShare(
		environmentId: string,
		id: string,
		share: { revision: number; cpus: number; memoryMiB: number }
	): Promise<HostingOverview> {
		return this.handleResponse(this.api.put(`${this.base(environmentId)}/spaces/${encodeURIComponent(id)}/share`, share));
	}

	/** Splits the space's share between its apps following their weights; every app of the space must be given one. */
	async setParts(
		environmentId: string,
		id: string,
		revision: number,
		parts: { projectId: string; weight: number }[]
	): Promise<HostingOverview> {
		return this.handleResponse(
			this.api.put(`${this.base(environmentId)}/spaces/${encodeURIComponent(id)}/parts`, { revision, parts })
		);
	}

	async placeApp(environmentId: string, id: string, revision: number, projectId: string): Promise<HostingOverview> {
		return this.handleResponse(
			this.api.post(`${this.base(environmentId)}/spaces/${encodeURIComponent(id)}/apps`, { projectId, revision })
		);
	}

	async removeApp(environmentId: string, id: string, revision: number, projectId: string): Promise<HostingOverview> {
		return this.handleResponse(
			this.api.delete(`${this.base(environmentId)}/spaces/${encodeURIComponent(id)}/apps/${encodeURIComponent(projectId)}`, {
				params: { revision }
			})
		);
	}

	/** Frees every app of the space (they get their former limits back), then deletes it. */
	async deleteSpace(environmentId: string, id: string, revision: number): Promise<HostingOverview> {
		return this.handleResponse(
			this.api.delete(`${this.base(environmentId)}/spaces/${encodeURIComponent(id)}/apps`, { params: { revision } })
		);
	}
}

export const hostingService = new HostingService();

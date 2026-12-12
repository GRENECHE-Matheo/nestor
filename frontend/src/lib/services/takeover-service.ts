import type { TakeoverApp, TakeoverPlan, TakeoverResult } from '#lib/types/takeover.js';

import BaseAPIService from './api-service';

// Taking over apps started outside Nestor: Nestor keeps them as its projects, with the same containers and data.
class TakeoverService extends BaseAPIService {
	async apps(): Promise<TakeoverApp[]> {
		const list = await this.handleResponse<{ apps?: TakeoverApp[] }>(this.api.get('/takeover/apps'));
		return list.apps ?? [];
	}

	async plan(containerId: string): Promise<TakeoverPlan> {
		return this.handleResponse(this.api.get(`/takeover/containers/${encodeURIComponent(containerId)}`));
	}

	/** Takes the app over; it restarts once. It can take a few minutes: the new containers must run first. */
	async take(containerId: string, options: { confirm?: boolean; sharePacks?: boolean }): Promise<TakeoverResult> {
		return this.handleResponse(
			this.api.post(`/takeover/containers/${encodeURIComponent(containerId)}`, options, { timeout: 15 * 60 * 1000 })
		);
	}
}

export const takeoverService = new TakeoverService();

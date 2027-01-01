import type { Phone } from '#lib/types/phone.js';

import BaseAPIService from './api-service';

// The phones of the signed-in person. They belong to the Nestor server, so these calls take no environment.
class PhoneService extends BaseAPIService {
	async list(): Promise<Phone[]> {
		const list = await this.handleResponse<{ phones?: Phone[] }>(this.api.get('/phones'));
		return list.phones ?? [];
	}

	/** A one-time code, valid ten minutes, that the Nestor app of a phone uses to link it. */
	async linkCode(): Promise<{ code: string; expiresAt: string }> {
		return this.handleResponse(this.api.post('/phones/link-code'));
	}

	async unlink(id: string): Promise<void> {
		await this.api.delete(`/phones/${encodeURIComponent(id)}`);
	}
}

export const phoneService = new PhoneService();

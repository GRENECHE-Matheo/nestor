import type { Computer, ComputerInput, ComputerOrder, ComputerState, NetworkDevice } from '#lib/types/computer.js';

import BaseAPIService from './api-service';

// « Mes PC »: the PCs of the home network that Nestor can wake up. They belong to the Nestor server, not to an
// environment, so these calls take no environment.
class ComputerService extends BaseAPIService {
	async list(): Promise<ComputerState[]> {
		const list = await this.handleResponse<{ computers?: ComputerState[] }>(this.api.get('/computers'));
		return list.computers ?? [];
	}

	/** URL of the Server-Sent Events stream pushing live PC status changes. */
	streamUrl(): string {
		return `${this.api.defaults.baseURL}/computers/events`;
	}

	async create(input: ComputerInput): Promise<Computer> {
		return this.handleResponse(this.api.post('/computers', input));
	}

	async update(id: string, input: ComputerInput): Promise<Computer> {
		return this.handleResponse(this.api.put(`/computers/${encodeURIComponent(id)}`, input));
	}

	async remove(id: string): Promise<void> {
		await this.api.delete(`/computers/${encodeURIComponent(id)}`);
	}

	/** The devices of the home network, to pick a PC from; takes a few seconds. */
	async scan(): Promise<NetworkDevice[]> {
		const list = await this.handleResponse<{ devices?: NetworkDevice[] }>(this.api.post('/computers/scan'));
		return list.devices ?? [];
	}

	/** A one-time code, valid ten minutes, that the Nestor app of a PC uses to link it. */
	async linkCode(): Promise<{ code: string; expiresAt: string }> {
		return this.handleResponse(this.api.post('/computers/link-code'));
	}

	/** Turns a PC off or puts it to sleep, through its Nestor app. */
	async order(id: string, order: ComputerOrder): Promise<void> {
		await this.api.post(`/computers/${encodeURIComponent(id)}/order`, { order });
	}

	async unlink(id: string): Promise<void> {
		await this.api.delete(`/computers/${encodeURIComponent(id)}/agent`);
	}

	async wake(id: string): Promise<void> {
		await this.api.post(`/computers/${encodeURIComponent(id)}/wake`);
	}
}

export const computerService = new ComputerService();

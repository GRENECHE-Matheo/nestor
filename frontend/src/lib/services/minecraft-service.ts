import type {
	MinecraftAccess,
	MinecraftList,
	MinecraftPackSharing,
	MinecraftPackState,
	MinecraftServer,
	MinecraftSettings
} from '#lib/types/minecraft.js';

import BaseAPIService from './api-service';

// Minecraft: the Minecraft servers of the Nestor server's host. Changes go through each server's console, live.
class MinecraftService extends BaseAPIService {
	async list(): Promise<MinecraftServer[]> {
		const list = await this.handleResponse<{ servers?: MinecraftServer[] }>(this.api.get('/minecraft/servers'));
		return list.servers ?? [];
	}

	async get(id: string): Promise<MinecraftServer> {
		return this.handleResponse(this.api.get(`/minecraft/servers/${encodeURIComponent(id)}`));
	}

	/** Starts, resumes, stops or restarts a server; stopping or restarting with players online needs confirm. */
	async power(id: string, action: 'start' | 'resume' | 'stop' | 'restart', confirm = false): Promise<void> {
		await this.api.post(
			`/minecraft/servers/${encodeURIComponent(id)}/${action}`,
			action === 'stop' || action === 'restart' ? { confirm } : undefined
		);
	}

	async logs(id: string, lines = 300): Promise<string[]> {
		const logs = await this.handleResponse<{ lines?: string[] }>(
			this.api.get(`/minecraft/servers/${encodeURIComponent(id)}/logs`, { params: { lines } })
		);
		return logs.lines ?? [];
	}

	async command(id: string, command: string): Promise<string> {
		const answer = await this.handleResponse<{ output: string }>(
			this.api.post(`/minecraft/servers/${encodeURIComponent(id)}/command`, { command })
		);
		return answer.output;
	}

	async settings(id: string): Promise<MinecraftSettings> {
		return this.handleResponse(this.api.get(`/minecraft/servers/${encodeURIComponent(id)}/settings`));
	}

	async saveSettings(id: string, values: Record<string, string>): Promise<MinecraftSettings> {
		return this.handleResponse(this.api.put(`/minecraft/servers/${encodeURIComponent(id)}/settings`, { values }));
	}

	async pack(id: string): Promise<MinecraftPackState> {
		return this.handleResponse(this.api.get(`/minecraft/servers/${encodeURIComponent(id)}/pack`));
	}

	/** Gives the server a resource pack: Nestor keeps the .zip and offers it to the players. */
	async uploadPack(id: string, file: File): Promise<MinecraftPackState> {
		const formData = new FormData();
		formData.append('file', file);
		return this.handleResponse(this.api.post(`/minecraft/servers/${encodeURIComponent(id)}/pack`, formData));
	}

	async removePack(id: string): Promise<MinecraftPackState> {
		return this.handleResponse(this.api.delete(`/minecraft/servers/${encodeURIComponent(id)}/pack`));
	}

	async packSharing(): Promise<MinecraftPackSharing> {
		return this.handleResponse(this.api.get('/minecraft/pack-sharing'));
	}

	/** Shares the packs on the Internet on their own port; stopOther stops the container that uses the port (kept). */
	async setPackSharing(input: {
		address: string;
		port?: number;
		enabled: boolean;
		stopOther?: boolean;
	}): Promise<MinecraftPackSharing> {
		return this.handleResponse(this.api.put('/minecraft/pack-sharing', input));
	}

	/** Address that downloads a copy of the server's world. */
	backupUrl(id: string): string {
		return `/api/minecraft/servers/${encodeURIComponent(id)}/backup`;
	}

	async access(id: string): Promise<MinecraftAccess> {
		return this.handleResponse(this.api.get(`/minecraft/servers/${encodeURIComponent(id)}/access`));
	}

	async add(id: string, list: MinecraftList, name: string): Promise<void> {
		await this.api.post(`/minecraft/servers/${encodeURIComponent(id)}/${list}`, { name });
	}

	async remove(id: string, list: MinecraftList, name: string): Promise<void> {
		await this.api.delete(`/minecraft/servers/${encodeURIComponent(id)}/${list}/${encodeURIComponent(name)}`);
	}
}

export const minecraftService = new MinecraftService();

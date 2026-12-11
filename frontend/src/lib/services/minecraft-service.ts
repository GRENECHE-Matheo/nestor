import type { MinecraftAccess, MinecraftList, MinecraftServer } from '#lib/types/minecraft.js';

import BaseAPIService from './api-service';

// Minecraft: the Minecraft servers of the Nestor server's host. Changes go through each server's console, live.
class MinecraftService extends BaseAPIService {
	async list(): Promise<MinecraftServer[]> {
		const list = await this.handleResponse<{ servers?: MinecraftServer[] }>(this.api.get('/minecraft/servers'));
		return list.servers ?? [];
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

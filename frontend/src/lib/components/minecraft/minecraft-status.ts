// How a Minecraft server is shown: its state, its kind, the address players use.
import { m } from '#lib/paraglide/messages.js';
import type { MinecraftServer } from '#lib/types/minecraft.js';

export type MinecraftStatus = 'online' | 'starting' | 'paused' | 'stopped';

export function minecraftStatus(server: MinecraftServer): MinecraftStatus {
	if (server.state === 'paused') return 'paused';
	if (server.state !== 'running') return 'stopped';
	return server.players ? 'online' : 'starting';
}

export const MINECRAFT_STATUS = {
	online: { label: m.minecraft_online, dot: 'bg-success', text: 'text-success' },
	starting: { label: m.minecraft_starting, dot: 'bg-primary animate-pulse', text: 'text-primary' },
	paused: { label: m.minecraft_paused, dot: 'bg-warning', text: 'text-warning' },
	stopped: { label: m.minecraft_stopped, dot: 'bg-muted-foreground/50', text: 'text-muted-foreground' }
} as const;

/** Server type and version, such as « Fabric · 26.4 ». */
export function minecraftKind(server: MinecraftServer): string {
	return [
		server.type && server.type.charAt(0) + server.type.slice(1).toLowerCase(),
		server.version === 'LATEST' ? m.minecraft_latest() : server.version
	]
		.filter(Boolean)
		.join(' · ');
}

/** Players connect with the address of the Nestor server and the published port. */
export function minecraftAddress(server: MinecraftServer, hostname: string): string {
	return server.port ? `${hostname}:${server.port}` : '';
}

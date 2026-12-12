<script lang="ts">
	import { page } from '$app/state';
	import { createQuery } from '@tanstack/svelte-query';

	import { MINECRAFT_STATUS, minecraftAddress, minecraftStatus } from '#lib/components/minecraft/minecraft-status.js';
	import { Button } from '#lib/components/ui/button/index.js';
	import { m } from '#lib/paraglide/messages.js';
	import { minecraftServersQuery } from '#lib/query/minecraft.js';

	import { normalizeWords } from './intent.js';

	let { question }: { question: string } = $props();

	// The existing list endpoint checks players on each running server. Avoid adding a polling loop.
	const query = createQuery(() => ({ ...minecraftServersQuery(), refetchOnMount: 'always', retry: false }));
	const servers = $derived(query.data ?? []);
	const online = $derived(servers.filter((server) => minecraftStatus(server) === 'online').length);
	const words = $derived(normalizeWords(question));
	const history = $derived(/\b(hier|etait|etaient|avant|historique|semaine|yesterday|was|were|history|last)\b/.test(words));
	const showAddress = $derived(/\b(ip|adresse|address|join|rejoindre|port)\b/.test(words));
</script>

{#if query.isPending || query.isFetching}
	<p>{m.common_loading()}</p>
{:else if query.isError}
	<p>{m.nestor_minecraft_unavailable()}</p>
	<Button size="sm" variant="outline" onclick={() => void query.refetch()}>{m.common_refresh()}</Button>
{:else}
	{#if history}
		<p class="text-muted-foreground">{m.nestor_minecraft_history()}</p>
	{/if}
	{#if !servers.length}
		<p>{m.minecraft_empty_title()}</p>
	{:else}
		<p class="font-medium">{m.nestor_game_guide({ online, total: servers.length })}</p>
		<ul class="grid max-h-56 gap-2 overflow-y-auto">
			{#each servers as server (server.id)}
				{@const state = minecraftStatus(server)}
				{@const status = MINECRAFT_STATUS[state]}
				<li class="grid gap-1 rounded-lg bg-background p-3">
					<div class="flex items-center justify-between gap-2">
						<span class="truncate font-medium">{server.motd || server.name}</span>
						<span class="flex shrink-0 items-center gap-1.5 text-xs {status.text}">
							<span class="size-2 rounded-full {status.dot}"></span>
							{state === 'starting' ? m.nestor_minecraft_waiting() : status.label()}
						</span>
					</div>
					{#if state === 'starting'}
						<p class="text-xs text-muted-foreground">{m.minecraft_no_answer()}</p>
					{:else if state === 'online' && server.players}
						<p class="text-xs text-muted-foreground">
							{m.minecraft_players_count({ online: server.players.online, max: server.players.max })}
						</p>
						{#if server.players.names?.length}
							<p class="text-xs wrap-anywhere">{server.players.names.join(', ')}</p>
						{/if}
					{/if}
					{#if showAddress && server.port}
						<p class="font-mono text-xs select-all">{minecraftAddress(server, page.url.hostname)}</p>
					{/if}
				</li>
			{/each}
		</ul>
	{/if}
{/if}

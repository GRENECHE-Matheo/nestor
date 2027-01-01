<script lang="ts">
	import { goto } from '$app/navigation';
	import { resolve } from '$app/paths';
	import { page } from '$app/state';
	import { createQuery } from '@tanstack/svelte-query';

	import InstallDialog from '#lib/components/install/install-dialog.svelte';
	import { catalogueSource } from '#lib/components/install/install.js';
	import {
		MINECRAFT_STATUS,
		minecraftAddress,
		minecraftKind,
		minecraftStatus
	} from '#lib/components/minecraft/minecraft-status.js';
	import Nestor from '#lib/components/nestor/nestor.svelte';
	import { Button } from '#lib/components/ui/button/index.js';
	import { CopyButton } from '#lib/components/ui/copy-button/index.js';
	import { Skeleton } from '#lib/components/ui/skeleton/index.js';
	import { AddIcon, GamepadIcon, SettingsIcon, UsersIcon } from '#lib/icons/index.js';
	import { m } from '#lib/paraglide/messages.js';
	import { minecraftServersQuery } from '#lib/query/minecraft.js';
	import { templateListQuery } from '#lib/query/templates.js';
	import type { MinecraftServer } from '#lib/types/minecraft.js';
	import { extractApiErrorMessage } from '#lib/utils/api.js';
	import { hasShownPermission } from '#lib/utils/environments.js';

	const serversQuery = createQuery(() => ({
		...minecraftServersQuery(),
		refetchInterval: 15_000
	}));
	const servers = $derived(serversQuery.data ?? []);

	// The Minecraft server of the app catalogue, installed here; the catalogue itself otherwise.
	const templatesQuery = createQuery(() => templateListQuery({ search: 'minecraft' }));
	const template = $derived(templatesQuery.data?.data?.find((entry) => /(^|:)minecraft$/.test(entry.id)));
	const canCreate = $derived(hasShownPermission('projects:create'));
	let creating = $state(false);

	const status = minecraftStatus;
	const STATUS = MINECRAFT_STATUS;
	const kind = minecraftKind;
	const address = (server: MinecraftServer) => minecraftAddress(server, page.url.hostname);
</script>

{#snippet create()}
	{#if template && canCreate}
		<Button onclick={() => (creating = true)}><AddIcon class="size-4" />{m.minecraft_create()}</Button>
	{:else}
		<Button href={resolve('/(app)/projects/templates')}><AddIcon class="size-4" />{m.minecraft_create()}</Button>
	{/if}
{/snippet}

<div class="flex flex-col gap-6">
	<header class="flex flex-col gap-4 sm:flex-row sm:items-center sm:justify-between">
		<div class="flex flex-col gap-1">
			<h1 class="text-2xl font-semibold tracking-tight md:text-3xl">{m.minecraft_title()}</h1>
			<p class="text-sm text-muted-foreground">{m.minecraft_subtitle()}</p>
		</div>
		{@render create()}
	</header>

	{#if serversQuery.isPending}
		<div class="grid gap-4 sm:grid-cols-2 xl:grid-cols-3">
			<Skeleton class="h-44" />
			<Skeleton class="h-44" />
		</div>
	{:else if serversQuery.isError}
		<p class="text-sm text-destructive">{extractApiErrorMessage(serversQuery.error)}</p>
	{:else if servers.length === 0}
		<div class="flex flex-col items-center gap-3 rounded-2xl border border-dashed p-8 text-center">
			<Nestor pose="idle" size={96} />
			<p class="font-medium">{m.minecraft_empty_title()}</p>
			<p class="max-w-md text-sm text-muted-foreground">{m.minecraft_empty_text()}</p>
			{@render create()}
		</div>
	{:else}
		<div class="grid gap-4 sm:grid-cols-2 xl:grid-cols-3">
			{#each servers as server (server.id)}
				{@const state = STATUS[status(server)]}
				<article class="flex flex-col gap-4 rounded-2xl border bg-card p-4">
					<div class="flex items-start gap-3">
						<span class="flex size-11 shrink-0 items-center justify-center rounded-xl bg-primary/10 text-primary">
							<GamepadIcon class="size-6" />
						</span>
						<div class="min-w-0 flex-1">
							<h2 class="truncate font-medium">{server.motd || server.name}</h2>
							<p class="truncate text-xs text-muted-foreground">{kind(server) || server.name}</p>
						</div>
						<span class="flex shrink-0 items-center gap-1.5 text-xs font-medium {state.text}">
							<span class="size-2 rounded-full {state.dot}"></span>
							{state.label()}
						</span>
					</div>

					{#if address(server)}
						<div class="flex items-center justify-between gap-2 rounded-xl bg-muted/40 px-3 py-1.5">
							<span class="truncate font-mono text-sm">{address(server)}</span>
							<CopyButton text={address(server)} size="icon" class="size-7 shrink-0" />
						</div>
					{/if}

					<div class="flex flex-col gap-2 text-sm">
						{#if server.players}
							<span class="flex items-center gap-1.5 font-medium">
								<UsersIcon class="size-4 text-primary" />
								{m.minecraft_players_count({ online: server.players.online, max: server.players.max })}
							</span>
							{#if server.players.names.length > 0}
								<div class="flex flex-wrap gap-1.5">
									{#each server.players.names as name (name)}
										<span class="rounded-full bg-primary/15 px-2.5 py-0.5 text-xs text-primary">{name}</span>
									{/each}
								</div>
							{/if}
						{:else}
							<span class="text-muted-foreground">
								{{
									starting: m.minecraft_no_answer,
									paused: m.minecraft_paused_text,
									stopped: m.minecraft_not_running,
									online: m.minecraft_no_answer
								}[status(server)]()}
							</span>
						{/if}
					</div>

					<Button variant="outline" class="mt-auto" href={resolve('/(app)/minecraft/[id]', { id: server.id })}>
						<SettingsIcon class="size-4" />{m.minecraft_manage_server()}
					</Button>
				</article>
			{/each}
		</div>
	{/if}
</div>

{#if template && creating}
	<InstallDialog
		source={catalogueSource(template)}
		bind:open={creating}
		onRestore={() => goto(resolve('/(app)/projects/templates'))}
	/>
{/if}

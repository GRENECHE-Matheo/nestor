<script lang="ts">
	import { resolve } from '$app/paths';
	import { page } from '$app/state';
	import { createMutation, createQuery, useQueryClient } from '@tanstack/svelte-query';
	import { toast } from 'svelte-sonner';

	import { Button } from '#lib/components/ui/button/index.js';
	import { CopyButton } from '#lib/components/ui/copy-button/index.js';
	import { Input } from '#lib/components/ui/input/index.js';
	import * as ResponsiveDialog from '#lib/components/ui/responsive-dialog/index.js';
	import { Skeleton } from '#lib/components/ui/skeleton/index.js';
	import { Spinner } from '#lib/components/ui/spinner/index.js';
	import { AddIcon, CloseIcon, CrownIcon, GamepadIcon, ShieldUserIcon, UsersIcon } from '#lib/icons/index.js';
	import { m } from '#lib/paraglide/messages.js';
	import { queryKeys } from '#lib/query/query-keys.js';
	import { templateListQuery } from '#lib/query/templates.js';
	import { minecraftService } from '#lib/services/minecraft-service.js';
	import type { MinecraftList, MinecraftServer } from '#lib/types/minecraft.js';
	import { extractApiErrorMessage } from '#lib/utils/api.js';

	type Status = 'online' | 'starting' | 'paused' | 'stopped';

	const queryClient = useQueryClient();

	const serversQuery = createQuery(() => ({
		queryKey: queryKeys.minecraft.servers,
		queryFn: () => minecraftService.list(),
		refetchInterval: 15_000
	}));
	const servers = $derived(serversQuery.data ?? []);

	// The Minecraft server of the app catalogue, to create one in a click; the catalogue itself otherwise.
	const templatesQuery = createQuery(() => templateListQuery({ search: 'minecraft' }));
	const createHref = $derived.by(() => {
		const template = templatesQuery.data?.data.find((entry) => /(^|:)minecraft$/.test(entry.id));
		return template ? resolve('/(app)/projects/templates/[id]', { id: template.id }) : resolve('/(app)/projects/templates');
	});

	function status(server: MinecraftServer): Status {
		if (server.state === 'paused') return 'paused';
		if (server.state !== 'running') return 'stopped';
		return server.players ? 'online' : 'starting';
	}

	const STATUS = {
		online: { label: m.minecraft_online, dot: 'bg-success', text: 'text-success' },
		starting: { label: m.minecraft_starting, dot: 'bg-primary animate-pulse', text: 'text-primary' },
		paused: { label: m.minecraft_paused, dot: 'bg-warning', text: 'text-warning' },
		stopped: { label: m.minecraft_stopped, dot: 'bg-muted-foreground/50', text: 'text-muted-foreground' }
	} as const;

	// Players connect with the address of the Nestor server and the published port.
	const address = (server: MinecraftServer) => (server.port ? `${page.url.hostname}:${server.port}` : '');
	const kind = (server: MinecraftServer) =>
		[
			server.type && server.type.charAt(0) + server.type.slice(1).toLowerCase(),
			server.version === 'LATEST' ? m.minecraft_latest() : server.version
		]
			.filter(Boolean)
			.join(' · ');

	// Players window: the whitelist and the operators of one server.
	let managed = $state<MinecraftServer | null>(null);
	let managerOpen = $state(false);
	let newName = $state<Record<MinecraftList, string>>({ whitelist: '', operators: '' });

	const accessQuery = createQuery(() => ({
		queryKey: queryKeys.minecraft.access(managed?.id ?? ''),
		queryFn: () => minecraftService.access(managed!.id),
		enabled: managerOpen && managed !== null
	}));

	function openManager(server: MinecraftServer) {
		managed = server;
		newName = { whitelist: '', operators: '' };
		managerOpen = true;
	}

	const changeMutation = createMutation(() => ({
		mutationFn: ({ list, name, add }: { list: MinecraftList; name: string; add: boolean }) =>
			add ? minecraftService.add(managed!.id, list, name) : minecraftService.remove(managed!.id, list, name),
		onSuccess: async (_, { list, name, add }) => {
			if (add) newName[list] = '';
			const messages = {
				whitelist: add ? m.minecraft_whitelist_added : m.minecraft_whitelist_removed,
				operators: add ? m.minecraft_operator_added : m.minecraft_operator_removed
			};
			toast.success(messages[list]({ name }));
			await queryClient.invalidateQueries({ queryKey: queryKeys.minecraft.access(managed?.id ?? '') });
		},
		onError: (error) => {
			const message = extractApiErrorMessage(error);
			// The server knows no Minecraft account by that name: said plainly rather than in the server's words.
			if (message.includes('unknown player')) toast.error(m.minecraft_unknown_player());
			else toast.error(m.minecraft_change_failed(), { description: message });
		}
	}));

	function add(event: SubmitEvent, list: MinecraftList) {
		event.preventDefault();
		const name = newName[list].trim();
		if (name) changeMutation.mutate({ list, name, add: true });
	}

	const lists = [
		{
			id: 'whitelist',
			icon: ShieldUserIcon,
			title: m.minecraft_whitelist,
			hint: m.minecraft_whitelist_hint,
			empty: m.minecraft_whitelist_empty
		},
		{
			id: 'operators',
			icon: CrownIcon,
			title: m.minecraft_operators,
			hint: m.minecraft_operators_hint,
			empty: m.minecraft_operators_empty
		}
	] as const;
</script>

<div class="flex flex-col gap-6">
	<header class="flex flex-col gap-4 sm:flex-row sm:items-center sm:justify-between">
		<div class="flex flex-col gap-1">
			<h1 class="text-2xl font-semibold tracking-tight md:text-3xl">{m.minecraft_title()}</h1>
			<p class="text-sm text-muted-foreground">{m.minecraft_subtitle()}</p>
		</div>
		<Button href={createHref}>
			<AddIcon class="size-4" />{m.minecraft_create()}
		</Button>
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
			<span class="flex size-14 items-center justify-center rounded-2xl bg-primary/10 text-primary">
				<GamepadIcon class="size-7" />
			</span>
			<p class="font-medium">{m.minecraft_empty_title()}</p>
			<p class="max-w-md text-sm text-muted-foreground">{m.minecraft_empty_text()}</p>
			<Button href={createHref}>
				<AddIcon class="size-4" />{m.minecraft_create()}
			</Button>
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
								{status(server) === 'starting' ? m.minecraft_no_answer() : m.minecraft_not_running()}
							</span>
						{/if}
					</div>

					<Button variant="outline" class="mt-auto" disabled={status(server) !== 'online'} onclick={() => openManager(server)}>
						<ShieldUserIcon class="size-4" />{m.minecraft_manage()}
					</Button>
				</article>
			{/each}
		</div>
	{/if}
</div>

<ResponsiveDialog.Root
	bind:open={managerOpen}
	title={m.minecraft_manage_title({ name: managed?.motd || managed?.name || '' })}
	description={m.minecraft_manage_text()}
	contentClass="sm:max-w-xl"
>
	<div class="flex flex-col gap-6 py-4">
		{#if accessQuery.isPending}
			<Skeleton class="h-24" />
			<Skeleton class="h-24" />
		{:else if accessQuery.isError}
			<p class="text-sm text-destructive">{extractApiErrorMessage(accessQuery.error)}</p>
		{:else if accessQuery.data}
			{#each lists as list (list.id)}
				{@const names = accessQuery.data[list.id]}
				<section class="flex flex-col gap-3">
					<div class="flex flex-col gap-0.5">
						<h3 class="flex items-center gap-2 font-medium"><list.icon class="size-4 text-primary" />{list.title()}</h3>
						<p class="text-xs text-muted-foreground">{list.hint()}</p>
					</div>
					{#if names.length === 0}
						<p class="text-sm text-muted-foreground">{list.empty()}</p>
					{:else}
						<div class="flex flex-wrap gap-1.5">
							{#each names as name (name)}
								<span class="flex items-center gap-1 rounded-full border py-0.5 pr-1 pl-2.5 text-sm">
									{name}
									<button
										type="button"
										class="rounded-full p-0.5 text-muted-foreground hover:bg-muted hover:text-foreground"
										title={m.minecraft_remove({ name })}
										aria-label={m.minecraft_remove({ name })}
										disabled={changeMutation.isPending}
										onclick={() => changeMutation.mutate({ list: list.id, name, add: false })}
									>
										<CloseIcon class="size-3.5" />
									</button>
								</span>
							{/each}
						</div>
					{/if}
					<form class="flex gap-2" onsubmit={(event) => add(event, list.id)}>
						<Input
							bind:value={newName[list.id]}
							placeholder={m.minecraft_player_placeholder()}
							aria-label={m.minecraft_player_placeholder()}
							minlength={2}
							maxlength={16}
							pattern="[A-Za-z0-9_]+"
							autocomplete="off"
							spellcheck={false}
						/>
						<Button type="submit" variant="outline" disabled={changeMutation.isPending || newName[list.id].trim().length < 2}>
							{#if changeMutation.isPending && changeMutation.variables?.list === list.id && changeMutation.variables.add}
								<Spinner />
							{:else}
								<AddIcon class="size-4" />
							{/if}
							{m.minecraft_add()}
						</Button>
					</form>
				</section>
			{/each}
		{/if}
	</div>
</ResponsiveDialog.Root>

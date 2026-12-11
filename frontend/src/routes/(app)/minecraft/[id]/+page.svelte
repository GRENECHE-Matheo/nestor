<script lang="ts">
	import { resolve } from '$app/paths';
	import { page } from '$app/state';
	import { createMutation, createQuery, useQueryClient } from '@tanstack/svelte-query';
	import { tick } from 'svelte';
	import { toast } from 'svelte-sonner';

	import { openConfirmDialog } from '#lib/components/confirm-dialog/index.js';
	import SelectWithLabel from '#lib/components/form/select-with-label.svelte';
	import MinecraftAccess from '#lib/components/minecraft/minecraft-access.svelte';
	import {
		MINECRAFT_STATUS,
		minecraftAddress,
		minecraftKind,
		minecraftStatus
	} from '#lib/components/minecraft/minecraft-status.js';
	import { TabBar, type TabItem } from '#lib/components/tab-bar/index.js';
	import { Button } from '#lib/components/ui/button/index.js';
	import { CopyButton } from '#lib/components/ui/copy-button/index.js';
	import { Input } from '#lib/components/ui/input/index.js';
	import { Label } from '#lib/components/ui/label/index.js';
	import { Skeleton } from '#lib/components/ui/skeleton/index.js';
	import { Spinner } from '#lib/components/ui/spinner/index.js';
	import { Switch } from '#lib/components/ui/switch/index.js';
	import * as Tabs from '#lib/components/ui/tabs/index.js';
	import { useUrlTab } from '#lib/hooks/use-url-tab.svelte.js';
	import {
		ArrowLeftIcon,
		DownloadIcon,
		GamepadIcon,
		PlayIcon,
		RestartIcon,
		SettingsIcon,
		StopIcon,
		TerminalIcon,
		UsersIcon
	} from '#lib/icons/index.js';
	import { m } from '#lib/paraglide/messages.js';
	import { queryKeys } from '#lib/query/query-keys.js';
	import { minecraftService } from '#lib/services/minecraft-service.js';
	import { extractApiErrorMessage } from '#lib/utils/api.js';

	// One Minecraft server: start and stop it, its players, its console, its settings and a copy of its world.
	const id = $derived(page.params.id ?? '');
	const queryClient = useQueryClient();

	const serverQuery = createQuery(() => ({
		queryKey: queryKeys.minecraft.server(id),
		queryFn: () => minecraftService.get(id),
		// Each check asks the server who is online through its console, which writes it in the server log: not too often.
		refetchInterval: 15_000
	}));
	const server = $derived(serverQuery.data);
	const status = $derived(server ? minecraftStatus(server) : 'stopped');
	const running = $derived(status === 'online' || status === 'starting');
	const address = $derived(server ? minecraftAddress(server, page.url.hostname) : '');

	const tabItems: TabItem[] = [
		{ value: 'players', label: m.minecraft_tab_players(), icon: UsersIcon },
		{ value: 'console', label: m.minecraft_tab_console(), icon: TerminalIcon },
		{ value: 'settings', label: m.minecraft_tab_settings(), icon: SettingsIcon },
		{ value: 'backup', label: m.minecraft_tab_backup(), icon: DownloadIcon }
	];
	const urlTab = useUrlTab({ validTabs: () => tabItems.map((tab) => tab.value), defaultTab: () => 'players' });

	async function refresh() {
		await queryClient.invalidateQueries({ queryKey: queryKeys.minecraft.server(id) });
		await queryClient.invalidateQueries({ queryKey: queryKeys.minecraft.servers });
	}

	// Start, resume, stop, restart. With players online, Nestor says who would be disconnected and waits for a yes.
	type Action = 'start' | 'resume' | 'stop' | 'restart';
	const powerMutation = createMutation(() => ({
		mutationFn: ({ action, confirm }: { action: Action; confirm: boolean }) => minecraftService.power(id, action, confirm),
		onSuccess: async (_, { action }) => {
			toast.success(
				{
					start: m.minecraft_started,
					resume: m.minecraft_resumed,
					stop: m.minecraft_stopped_done,
					restart: m.minecraft_restarted
				}[action]()
			);
			await refresh();
		},
		onError: (error, { action }) => {
			const message = extractApiErrorMessage(error);
			if (message.includes('players are online') && (action === 'stop' || action === 'restart')) {
				const players = message.split(': ').pop() ?? '';
				openConfirmDialog({
					title: action === 'stop' ? m.minecraft_stop_players_title() : m.minecraft_restart_players_title(),
					message: m.minecraft_players_disconnected({ players }),
					confirm: {
						label: action === 'stop' ? m.minecraft_stop() : m.minecraft_restart(),
						destructive: true,
						button: action === 'stop' ? 'stop' : 'restart',
						action: () => powerMutation.mutate({ action, confirm: true })
					}
				});
				return;
			}
			toast.error(m.minecraft_power_failed(), { description: message });
		}
	}));
	const busy = $derived(powerMutation.isPending);

	function kick(name: string) {
		openConfirmDialog({
			title: m.minecraft_kick_title({ name }),
			message: m.minecraft_kick_message(),
			confirm: { label: m.minecraft_kick(), destructive: true, action: () => commandMutation.mutate(`kick ${name}`) }
		});
	}

	// Console: the end of the server log, and commands sent to the server.
	const logsQuery = createQuery(() => ({
		queryKey: queryKeys.minecraft.logs(id),
		queryFn: () => minecraftService.logs(id),
		enabled: urlTab.value === 'console',
		refetchInterval: 3_000
	}));
	let logBox = $state<HTMLPreElement | null>(null);
	let stickToBottom = $state(true);
	$effect(() => {
		void logsQuery.data;
		if (stickToBottom && logBox) void tick().then(() => logBox?.scrollTo({ top: logBox.scrollHeight }));
	});

	let command = $state('');
	let answers = $state<{ command: string; output: string }[]>([]);
	const commandMutation = createMutation(() => ({
		mutationFn: (text: string) => minecraftService.command(id, text),
		onSuccess: async (output, text) => {
			answers = [...answers.slice(-9), { command: text, output: output || m.minecraft_command_done() }];
			if (text.startsWith('kick ')) toast.success(output || m.minecraft_command_done());
			await queryClient.invalidateQueries({ queryKey: queryKeys.minecraft.logs(id) });
			await refresh();
		},
		onError: (error, text) => {
			// The command comes back in the field, to fix it.
			if (!text.startsWith('kick ') && !command) command = text;
			toast.error(m.minecraft_command_failed(), { description: extractApiErrorMessage(error) });
		}
	}));

	function send(event: SubmitEvent) {
		event.preventDefault();
		const text = command.trim().replace(/^\//, '');
		if (!text) return;
		command = '';
		commandMutation.mutate(text);
	}

	// Settings of server.properties; they apply at the next start.
	const settingsQuery = createQuery(() => ({
		queryKey: queryKeys.minecraft.settings(id),
		queryFn: () => minecraftService.settings(id),
		enabled: urlTab.value === 'settings'
	}));
	let form = $state<Record<string, string>>({});
	let saved = $state(false);
	$effect(() => {
		if (settingsQuery.data) form = { ...settingsQuery.data.values };
	});
	const locked = (name: string) => settingsQuery.data?.locked[name];
	// Number fields give numbers: every value goes back as text, the way server.properties keeps it.
	const changed = $derived(
		Object.entries(form)
			.map(([name, value]) => [name, String(value ?? '')] as const)
			.filter(([name, value]) => !locked(name) && value !== (settingsQuery.data?.values[name] ?? ''))
	);

	const saveMutation = createMutation(() => ({
		mutationFn: () => minecraftService.saveSettings(id, Object.fromEntries(changed)),
		onSuccess: async (settings) => {
			queryClient.setQueryData(queryKeys.minecraft.settings(id), settings);
			saved = true;
			toast.success(m.minecraft_settings_saved(), { description: running ? m.minecraft_settings_restart_hint() : undefined });
		},
		onError: (error) => toast.error(m.minecraft_settings_failed(), { description: extractApiErrorMessage(error) })
	}));

	function save(event: SubmitEvent) {
		event.preventDefault();
		if (changed.length > 0) saveMutation.mutate();
	}

	const choices = {
		difficulty: [
			{ value: 'peaceful', label: m.minecraft_difficulty_peaceful() },
			{ value: 'easy', label: m.minecraft_difficulty_easy() },
			{ value: 'normal', label: m.minecraft_difficulty_normal() },
			{ value: 'hard', label: m.minecraft_difficulty_hard() }
		],
		gamemode: [
			{ value: 'survival', label: m.minecraft_gamemode_survival() },
			{ value: 'creative', label: m.minecraft_gamemode_creative() },
			{ value: 'adventure', label: m.minecraft_gamemode_adventure() },
			{ value: 'spectator', label: m.minecraft_gamemode_spectator() }
		]
	};
</script>

{#snippet lockedHint(name: string)}
	{#if locked(name)}
		<p class="text-xs text-muted-foreground">{m.minecraft_setting_locked({ variable: locked(name) ?? '' })}</p>
	{/if}
{/snippet}

{#snippet toggle(name: string, label: string, hint: string)}
	<div class="flex items-center justify-between gap-4 rounded-2xl border p-3">
		<div class="flex flex-col gap-0.5">
			<Label for="mc-{name}">{label}</Label>
			<p class="text-xs text-muted-foreground">{hint}</p>
			{@render lockedHint(name)}
		</div>
		<Switch
			id="mc-{name}"
			checked={form[name] === 'true'}
			disabled={!!locked(name)}
			onCheckedChange={(on) => (form[name] = on ? 'true' : 'false')}
		/>
	</div>
{/snippet}

<div class="flex flex-col gap-6">
	<a
		href={resolve('/(app)/minecraft')}
		class="flex w-fit items-center gap-1.5 text-sm text-muted-foreground hover:text-foreground"
	>
		<ArrowLeftIcon class="size-4" />{m.minecraft_title()}
	</a>

	{#if serverQuery.isPending}
		<Skeleton class="h-28" />
	{:else if serverQuery.isError || !server}
		<p class="text-sm text-destructive">{serverQuery.error ? extractApiErrorMessage(serverQuery.error) : ''}</p>
	{:else}
		{@const state = MINECRAFT_STATUS[status]}
		<header class="flex flex-col gap-4 rounded-2xl border bg-card p-4 md:flex-row md:items-center">
			<span class="flex size-14 shrink-0 items-center justify-center rounded-2xl bg-primary/10 text-primary">
				<GamepadIcon class="size-7" />
			</span>
			<div class="flex min-w-0 flex-1 flex-col gap-1">
				<div class="flex flex-wrap items-center gap-x-3 gap-y-1">
					<h1 class="truncate text-xl font-semibold">{server.motd || server.name}</h1>
					<span class="flex items-center gap-1.5 text-xs font-medium {state.text}">
						<span class="size-2 rounded-full {state.dot}"></span>{state.label()}
					</span>
				</div>
				<p class="text-sm text-muted-foreground">
					{[minecraftKind(server), server.name].filter(Boolean).join(' · ')}
					{#if server.players}· {m.minecraft_players_count({ online: server.players.online, max: server.players.max })}{/if}
				</p>
				{#if address}
					<div class="flex w-fit items-center gap-2 rounded-xl bg-muted/40 px-3 py-1">
						<span class="font-mono text-sm">{address}</span>
						<CopyButton text={address} size="icon" class="size-7" />
					</div>
				{/if}
			</div>
			<div class="flex flex-wrap gap-2">
				{#if status === 'paused'}
					<Button disabled={busy} onclick={() => powerMutation.mutate({ action: 'resume', confirm: false })}>
						{#if busy}<Spinner />{:else}<PlayIcon class="size-4" />{/if}{m.minecraft_resume()}
					</Button>
				{:else if status === 'stopped'}
					<Button disabled={busy} onclick={() => powerMutation.mutate({ action: 'start', confirm: false })}>
						{#if busy}<Spinner />{:else}<PlayIcon class="size-4" />{/if}{m.minecraft_start()}
					</Button>
				{:else}
					<Button variant="outline" disabled={busy} onclick={() => powerMutation.mutate({ action: 'restart', confirm: false })}>
						{#if busy}<Spinner />{:else}<RestartIcon class="size-4" />{/if}{m.minecraft_restart()}
					</Button>
					<Button variant="outline" disabled={busy} onclick={() => powerMutation.mutate({ action: 'stop', confirm: false })}>
						<StopIcon class="size-4" />{m.minecraft_stop()}
					</Button>
				{/if}
			</div>
		</header>

		<Tabs.Root value={urlTab.value}>
			<div class="pb-4">
				<TabBar items={tabItems} onValueChange={urlTab.select} />
			</div>

			<Tabs.Content value="players">
				<div class="flex flex-col gap-6">
					<section class="flex flex-col gap-3 rounded-2xl border p-4">
						<h2 class="flex items-center gap-2 font-medium">
							<UsersIcon class="size-4 text-primary" />{m.minecraft_online_now()}
						</h2>
						{#if !running}
							<p class="text-sm text-muted-foreground">
								{status === 'paused' ? m.minecraft_paused_text() : m.minecraft_not_running()}
							</p>
						{:else if !server.players || server.players.names.length === 0}
							<p class="text-sm text-muted-foreground">{m.minecraft_nobody_online()}</p>
						{:else}
							<ul class="flex flex-col gap-1">
								{#each server.players.names as name (name)}
									<li class="flex items-center justify-between gap-3 rounded-xl px-2 py-1.5 hover:bg-muted/40">
										<span class="font-medium">{name}</span>
										<Button variant="outline" size="sm" onclick={() => kick(name)}>{m.minecraft_kick()}</Button>
									</li>
								{/each}
							</ul>
						{/if}
					</section>
					<section class="flex flex-col gap-3 rounded-2xl border p-4">
						{#if status === 'online'}
							<MinecraftAccess serverId={server.id} />
						{:else}
							<p class="text-sm text-muted-foreground">{m.minecraft_access_needs_running()}</p>
						{/if}
					</section>
				</div>
			</Tabs.Content>

			<Tabs.Content value="console">
				<div class="flex flex-col gap-3">
					<pre
						bind:this={logBox}
						onscroll={() => {
							if (logBox) stickToBottom = logBox.scrollHeight - logBox.scrollTop - logBox.clientHeight < 40;
						}}
						class="h-96 overflow-auto rounded-2xl border bg-muted/30 p-3 font-mono text-xs leading-relaxed whitespace-pre-wrap">{#if logsQuery.isPending}{m.common_loading()}{:else}{(
								logsQuery.data ?? []
							).join('\n')}{/if}</pre>
					{#if answers.length > 0}
						<ul class="flex flex-col gap-1 rounded-2xl border p-3 font-mono text-xs">
							{#each answers as answer, index (index)}
								<li><span class="text-primary">/{answer.command}</span> → {answer.output}</li>
							{/each}
						</ul>
					{/if}
					<form class="flex gap-2" onsubmit={send}>
						<Input
							bind:value={command}
							placeholder={m.minecraft_command_placeholder()}
							aria-label={m.minecraft_command_placeholder()}
							maxlength={256}
							autocomplete="off"
							spellcheck={false}
							disabled={status !== 'online'}
						/>
						<Button type="submit" disabled={status !== 'online' || !command.trim() || commandMutation.isPending}>
							{#if commandMutation.isPending}<Spinner />{/if}{m.minecraft_command_send()}
						</Button>
					</form>
					<p class="text-xs text-muted-foreground">{m.minecraft_command_hint()}</p>
				</div>
			</Tabs.Content>

			<Tabs.Content value="settings">
				{#if settingsQuery.isPending}
					<Skeleton class="h-64" />
				{:else if settingsQuery.isError}
					<p class="text-sm text-destructive">{extractApiErrorMessage(settingsQuery.error)}</p>
				{:else}
					<form class="flex flex-col gap-6" onsubmit={save}>
						<section class="grid gap-4 md:grid-cols-2">
							<div class="grid gap-2 md:col-span-2">
								<Label for="mc-motd">{m.minecraft_setting_motd()}</Label>
								<Input id="mc-motd" bind:value={form['motd']} maxlength={150} disabled={!!locked('motd')} />
								{@render lockedHint('motd')}
							</div>
							<div class="grid gap-2">
								<Label for="mc-max-players">{m.minecraft_setting_max_players()}</Label>
								<Input
									id="mc-max-players"
									type="number"
									min={1}
									max={1000}
									bind:value={form['max-players']}
									disabled={!!locked('max-players')}
								/>
								{@render lockedHint('max-players')}
							</div>
							<div class="grid gap-2">
								<Label for="mc-view-distance">{m.minecraft_setting_view_distance()}</Label>
								<Input
									id="mc-view-distance"
									type="number"
									min={2}
									max={32}
									bind:value={form['view-distance']}
									disabled={!!locked('view-distance')}
								/>
								{@render lockedHint('view-distance')}
							</div>
							<div class="grid gap-2">
								<SelectWithLabel
									id="mc-difficulty"
									label={m.minecraft_setting_difficulty()}
									value={form['difficulty'] ?? ''}
									options={choices.difficulty}
									disabled={!!locked('difficulty')}
									onValueChange={(value) => (form['difficulty'] = value)}
								/>
								{@render lockedHint('difficulty')}
							</div>
							<div class="grid gap-2">
								<SelectWithLabel
									id="mc-gamemode"
									label={m.minecraft_setting_gamemode()}
									value={form['gamemode'] ?? ''}
									options={choices.gamemode}
									disabled={!!locked('gamemode')}
									onValueChange={(value) => (form['gamemode'] = value)}
								/>
								{@render lockedHint('gamemode')}
							</div>
							{@render toggle('pvp', m.minecraft_setting_pvp(), m.minecraft_setting_pvp_hint())}
							{@render toggle('white-list', m.minecraft_setting_whitelist(), m.minecraft_setting_whitelist_hint())}
						</section>

						<section class="flex flex-col gap-4 rounded-2xl border p-4">
							<div class="flex flex-col gap-0.5">
								<h2 class="font-medium">{m.minecraft_resource_pack()}</h2>
								<p class="text-sm text-muted-foreground">{m.minecraft_resource_pack_hint()}</p>
							</div>
							<div class="grid gap-2">
								<Label for="mc-resource-pack">{m.minecraft_setting_resource_pack()}</Label>
								<Input
									id="mc-resource-pack"
									type="url"
									placeholder="https://example.com/pack.zip"
									bind:value={form['resource-pack']}
									disabled={!!locked('resource-pack')}
								/>
								{@render lockedHint('resource-pack')}
							</div>
							<div class="grid gap-2">
								<Label for="mc-resource-pack-sha1">{m.minecraft_setting_resource_pack_sha1()}</Label>
								<Input
									id="mc-resource-pack-sha1"
									maxlength={40}
									bind:value={form['resource-pack-sha1']}
									disabled={!!locked('resource-pack-sha1')}
								/>
								{@render lockedHint('resource-pack-sha1')}
							</div>
							{@render toggle(
								'require-resource-pack',
								m.minecraft_setting_require_pack(),
								m.minecraft_setting_require_pack_hint()
							)}
						</section>

						<div class="flex flex-wrap items-center justify-end gap-2">
							{#if saved && running}
								<Button
									type="button"
									variant="outline"
									disabled={busy}
									onclick={() => powerMutation.mutate({ action: 'restart', confirm: false })}
								>
									<RestartIcon class="size-4" />{m.minecraft_restart_now()}
								</Button>
							{/if}
							<Button type="submit" disabled={changed.length === 0 || saveMutation.isPending}>
								{#if saveMutation.isPending}<Spinner />{/if}{m.minecraft_settings_save()}
							</Button>
						</div>
					</form>
				{/if}
			</Tabs.Content>

			<Tabs.Content value="backup">
				<section class="flex flex-col gap-3 rounded-2xl border p-4">
					<h2 class="font-medium">{m.minecraft_backup_title()}</h2>
					<p class="text-sm text-muted-foreground">{m.minecraft_backup_text()}</p>
					<Button
						class="w-fit"
						disabled={status === 'paused'}
						onclick={() => window.location.assign(minecraftService.backupUrl(server.id))}
					>
						<DownloadIcon class="size-4" />{m.minecraft_backup_download()}
					</Button>
					{#if status === 'paused'}
						<p class="text-xs text-muted-foreground">{m.minecraft_backup_paused()}</p>
					{/if}
				</section>
			</Tabs.Content>
		</Tabs.Root>
	{/if}
</div>

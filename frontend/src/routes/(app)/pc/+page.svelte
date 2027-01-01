<script lang="ts">
	import { createMutation, createQuery, useQueryClient } from '@tanstack/svelte-query';
	import { onMount } from 'svelte';
	import { toast } from 'svelte-sonner';
	import { SvelteMap } from 'svelte/reactivity';

	import { deviceDetail, deviceLabel, kindInfo, macKey } from '#lib/components/computers/device-kinds.js';
	import NetworkMap, { type MapNode } from '#lib/components/computers/network-map.svelte';
	import { openConfirmDialog } from '#lib/components/confirm-dialog/index.js';
	import Nestor from '#lib/components/nestor/nestor.svelte';
	import * as Alert from '#lib/components/ui/alert/index.js';
	import { Button } from '#lib/components/ui/button/index.js';
	import { Input } from '#lib/components/ui/input/index.js';
	import { Label } from '#lib/components/ui/label/index.js';
	import * as ResponsiveDialog from '#lib/components/ui/responsive-dialog/index.js';
	import { Skeleton } from '#lib/components/ui/skeleton/index.js';
	import { Spinner } from '#lib/components/ui/spinner/index.js';
	import { ANDROID_APP_DOWNLOAD, DESKTOP_APP_DOWNLOAD } from '#lib/config/downloads.js';
	import { IsMobile } from '#lib/hooks/is-mobile.svelte.js';
	import { AddIcon, ComputerIcon, EditIcon, InfoIcon, MoonIcon, PowerIcon, RestartIcon, TrashIcon } from '#lib/icons/index.js';
	import { m } from '#lib/paraglide/messages.js';
	import { queryKeys } from '#lib/query/query-keys.js';
	import { computerService } from '#lib/services/computer-service.js';
	import type { ComputerInput, ComputerOrder, ComputerState, NetworkDevice } from '#lib/types/computer.js';
	import { extractApiErrorMessage } from '#lib/utils/api.js';
	import { desktopApp } from '#lib/utils/desktop-app.svelte.js';

	// A PC just woken shows « Démarrage… » for up to two minutes, until it answers on the network.
	const WAKE_WINDOW_MS = 120_000;

	const STOP_WINDOW_MS = 20_000;

	type Status = 'online' | 'waking' | 'offline' | 'unknown';

	const queryClient = useQueryClient();
	const isMobile = new IsMobile();
	const waking = new SvelteMap<string, number>();
	const stopping = new SvelteMap<string, number>();
	let liveConnected = $state(false);

	const computersQuery = createQuery(() => ({
		queryKey: queryKeys.computers,
		queryFn: () => computerService.list(),
		refetchInterval: () => {
			if (liveConnected) return false;
			return waking.size > 0 || stopping.size > 0 ? 1_000 : 3_000;
		}
	}));
	const computers = $derived(computersQuery.data ?? []);

	// Keep PC statuses live via SSE while the page is visible; pause in background to save battery/CPU.
	onMount(() => {
		if (typeof EventSource === 'undefined') return;
		let source: EventSource | null = null;

		const disconnect = () => {
			source?.close();
			source = null;
			liveConnected = false;
		};

		const connect = () => {
			if (source || document.hidden) return;
			const es = new EventSource(computerService.streamUrl(), { withCredentials: true });
			source = es;
			es.onopen = () => {
				if (source === es) liveConnected = true;
			};
			es.onmessage = (event) => {
				if (source !== es) return;
				try {
					const payload = JSON.parse(event.data) as { type?: string; computers?: ComputerState[] };
					if (payload.type === 'snapshot' && Array.isArray(payload.computers)) {
						queryClient.setQueryData(queryKeys.computers, payload.computers);
					}
				} catch {
					// Ignore malformed keepalive frames.
				}
			};
			es.onerror = () => {
				if (source === es) liveConnected = false;
			};
		};

		const onVisibilityChange = () => {
			if (document.hidden) {
				disconnect();
			} else {
				connect();
				void refresh();
			}
		};

		connect();
		document.addEventListener('visibilitychange', onVisibilityChange);
		return () => {
			document.removeEventListener('visibilitychange', onVisibilityChange);
			disconnect();
		};
	});

	function status(computer: ComputerState): Status {
		if (computer.online) return 'online';
		const since = waking.get(computer.id);
		if (since && Date.now() - since < WAKE_WINDOW_MS) return 'waking';
		return computer.online === false ? 'offline' : 'unknown';
	}

	// A wake-up or shutdown watch ends once the PC changes state or its window expires.
	$effect(() => {
		const now = Date.now();
		for (const computer of computers) {
			const wakeSince = waking.get(computer.id);
			if (wakeSince && (computer.online || now - wakeSince >= WAKE_WINDOW_MS)) waking.delete(computer.id);
			const stopSince = stopping.get(computer.id);
			if (stopSince && (computer.online === false || now - stopSince >= STOP_WINDOW_MS)) stopping.delete(computer.id);
		}
	});

	const STATUS = {
		online: { label: m.computers_online, dot: 'bg-success', text: 'text-success', pill: 'bg-success/12 text-success' },
		waking: {
			label: m.computers_waking,
			dot: 'bg-primary animate-pulse',
			text: 'text-primary',
			pill: 'bg-primary/15 text-primary'
		},
		offline: {
			label: m.computers_offline,
			dot: 'bg-muted-foreground/50',
			text: 'text-muted-foreground',
			pill: 'bg-muted/80 text-muted-foreground'
		},
		unknown: {
			label: m.computers_unknown,
			dot: 'bg-muted-foreground/30',
			text: 'text-muted-foreground',
			pill: 'bg-muted/60 text-muted-foreground'
		}
	} as const;

	// Installed on a phone's home screen, Nestor opens full screen: the hint is only for the browser.
	let installed = $state(true);
	onMount(() => {
		const standalone = ['standalone', 'fullscreen'].some((mode) => window.matchMedia(`(display-mode: ${mode})`).matches);
		installed = standalone || (navigator as Navigator & { standalone?: boolean }).standalone === true;
	});

	let editorOpen = $state(false);
	let editing = $state<ComputerState | null>(null);
	let form = $state<ComputerInput>({ name: '', mac: '', address: '' });

	// Typing the addresses is for a PC the map does not show: it is off, or asleep.
	let manual = $state(false);

	function openEditor(computer: ComputerState | null) {
		editing = computer;
		form = { name: computer?.name ?? '', mac: computer?.mac ?? '', address: computer?.address ?? '' };
		manual = false;
		dialogPick = null;
		editorOpen = true;
	}

	// The map of the home network: the devices found, and the PCs of « Mes PC », found or not. The search runs when
	// the page opens and is kept five minutes; the button of the map runs it again.
	const scanQuery = createQuery(() => ({
		queryKey: queryKeys.networkScan,
		queryFn: () => computerService.scan(),
		staleTime: 5 * 60_000,
		retry: false,
		refetchOnWindowFocus: false
	}));
	const devices = $derived(scanQuery.data ?? []);

	interface MapEntry {
		node: MapNode;
		device?: NetworkDevice;
		computer?: ComputerState;
	}

	const MAP_STATUS = { online: 'online', waking: 'waking', offline: 'offline', unknown: undefined } as const;

	function computerNode(computer: ComputerState, device?: NetworkDevice): MapNode {
		return {
			id: `pc-${computer.id}`,
			label: computer.name,
			detail: STATUS[status(computer)].label(),
			kind: device?.kind && kindInfo(device.kind).pc ? device.kind : 'computer',
			saved: true,
			status: MAP_STATUS[status(computer)]
		};
	}

	const mapEntries = $derived.by((): MapEntry[] => {
		const saved = new Map(computers.map((computer) => [macKey(computer.mac), computer]));
		const shown = new Set<string>();
		const entries: MapEntry[] = devices.map((device) => {
			const computer = device.router || device.self ? undefined : saved.get(macKey(device.mac));
			if (computer) {
				shown.add(computer.id);
				return { device, computer, node: computerNode(computer, device) };
			}
			return {
				device,
				node: {
					id: `device-${macKey(device.mac) || device.ip}`,
					label: deviceLabel(device),
					detail: deviceDetail(device),
					kind: device.kind,
					router: device.router,
					self: device.self
				}
			};
		});
		for (const computer of computers) {
			if (!shown.has(computer.id)) entries.push({ computer, node: computerNode(computer) });
		}
		return entries;
	});
	const entryOf = (id: string) => mapEntries.find((entry) => entry.node.id === id);

	// On the page, everything is on the map; to add a PC, only the devices found, the PCs already added greyed.
	// On a phone the map stays calm: the box, the server and your PCs, nothing else of the network.
	const pageNodes = $derived(
		mapEntries
			.filter((entry) => !isMobile.current || entry.computer || entry.node.router || entry.node.self)
			.map((entry) => entry.node)
	);
	const pickNodes = $derived(
		mapEntries
			.filter((entry) => entry.device)
			.map((entry) =>
				entry.computer
					? { ...entry.node, detail: m.computers_scan_known(), status: undefined, disabled: true }
					: { ...entry.node, disabled: entry.node.self }
			)
	);
	let pageSelected = $state<string | null>(null);
	let dialogPick = $state<string | null>(null);

	// The name of the device picked, ready to change before adding it.
	let pickName = $state('');
	let namedFor = '';
	$effect(() => {
		const id = editorOpen ? dialogPick : pageSelected;
		const device = id ? entryOf(id)?.device : undefined;
		if (device && id !== namedFor) {
			namedFor = id ?? '';
			pickName = device.name || deviceLabel(device);
		}
	});

	function addDevice(device: NetworkDevice) {
		editing = null;
		saveMutation.mutate({ name: pickName.trim(), mac: device.mac, address: device.ip });
	}

	async function refresh() {
		await queryClient.invalidateQueries({ queryKey: queryKeys.computers });
	}

	const saveMutation = createMutation(() => ({
		mutationFn: (input: ComputerInput) => (editing ? computerService.update(editing.id, input) : computerService.create(input)),
		onSuccess: async () => {
			toast.success(m.computers_saved());
			editorOpen = false;
			pageSelected = null;
			await refresh();
		},
		onError: (error) => toast.error(m.computers_save_failed(), { description: extractApiErrorMessage(error) })
	}));

	const wakeMutation = createMutation(() => ({
		mutationFn: (computer: ComputerState) => computerService.wake(computer.id),
		onSuccess: async (_, computer) => {
			waking.set(computer.id, Date.now());
			toast.success(m.computers_woken({ name: computer.name }), { description: m.computers_woken_hint() });
			await refresh();
		},
		onError: (error) => toast.error(m.computers_wake_failed(), { description: extractApiErrorMessage(error) })
	}));

	const removeMutation = createMutation(() => ({
		mutationFn: (computer: ComputerState) => computerService.remove(computer.id),
		onSuccess: async () => {
			toast.success(m.computers_removed());
			await refresh();
		},
		onError: (error) => toast.error(m.computers_save_failed(), { description: extractApiErrorMessage(error) })
	}));

	// Turning off, restarting or sleep goes through the Nestor app linked on the PC: it is the only way a server can do it.
	const orderMutation = createMutation(() => ({
		mutationFn: ({ computer, order }: { computer: ComputerState; order: ComputerOrder }) =>
			computerService.order(computer.id, order),
		onSuccess: async (_, { computer, order }) => {
			if (order === 'shutdown' || order === 'sleep' || order === 'restart') {
				stopping.set(computer.id, Date.now());
			}
			let title: string;
			if (order === 'shutdown') {
				title = m.computers_shutdown_sent({ name: computer.name });
			} else if (order === 'restart') {
				title = m.computers_restart_sent({ name: computer.name });
			} else {
				title = m.computers_sleep_sent({ name: computer.name });
			}
			toast.success(title, {
				description: order === 'shutdown' || order === 'restart' ? m.computers_shutdown_sent_hint() : undefined
			});
			await refresh();
		},
		onError: (error) => toast.error(m.computers_order_failed(), { description: extractApiErrorMessage(error) })
	}));

	function confirmOrder(computer: ComputerState, order: ComputerOrder) {
		let title: string;
		let message: string;
		let label: string;
		if (order === 'shutdown') {
			title = m.computers_shutdown_title({ name: computer.name });
			message = m.computers_shutdown_message();
			label = m.computers_shutdown();
		} else if (order === 'restart') {
			title = m.computers_restart_title({ name: computer.name });
			message = m.computers_restart_message();
			label = m.computers_restart();
		} else {
			title = m.computers_sleep_title({ name: computer.name });
			message = m.computers_sleep_message();
			label = m.computers_sleep();
		}
		openConfirmDialog({
			title,
			message,
			confirm: {
				label,
				destructive: order === 'shutdown',
				button: order === 'shutdown' ? 'stop' : 'confirm',
				action: () => orderMutation.mutate({ computer, order })
			}
		});
	}

	const canOrder = (computer: ComputerState) => computer.agent?.connected === true;

	// This PC, when the page is shown by the Nestor app: it links itself with a one-time code, through the app's own
	// page, then comes back here.
	const thisPC = $derived(desktopApp.pc);
	const thisPCListed = $derived(!!thisPC?.id && computers.some((computer) => computer.id === thisPC.id));
	const linkMutation = createMutation(() => ({
		mutationFn: () => computerService.linkCode(),
		onSuccess: ({ code }) => {
			if (thisPC) window.location.href = thisPC.linkUrl + encodeURIComponent(code);
		},
		onError: (error) => toast.error(m.computers_link_failed(), { description: extractApiErrorMessage(error) })
	}));

	onMount(() => {
		const url = new URL(window.location.href);
		if (url.searchParams.has('relie')) {
			toast.success(m.computers_linked(), { description: m.computers_linked_hint() });
			url.searchParams.delete('relie');
			history.replaceState(history.state, '', url);
		}
	});

	const unlinkMutation = createMutation(() => ({
		mutationFn: (computer: ComputerState) => computerService.unlink(computer.id),
		onSuccess: async () => {
			toast.success(m.computers_unlinked());
			editorOpen = false;
			await refresh();
		},
		onError: (error) => toast.error(m.computers_save_failed(), { description: extractApiErrorMessage(error) })
	}));

	function confirmUnlink(computer: ComputerState) {
		openConfirmDialog({
			title: m.computers_unlink_title({ name: computer.name }),
			message: m.computers_unlink_message(),
			confirm: { label: m.computers_unlink(), destructive: true, action: () => unlinkMutation.mutate(computer) }
		});
	}

	function confirmRemove(computer: ComputerState) {
		openConfirmDialog({
			title: m.computers_delete_title({ name: computer.name }),
			message: m.computers_delete_message(),
			confirm: { label: m.computers_delete(), destructive: true, action: () => removeMutation.mutate(computer) }
		});
	}

	function save(event: SubmitEvent) {
		event.preventDefault();
		saveMutation.mutate({ name: form.name.trim(), mac: form.mac.trim(), address: form.address?.trim() || undefined });
	}
</script>

{#snippet power(computer: ComputerState)}
	{@const busy = wakeMutation.isPending && wakeMutation.variables?.id === computer.id}
	{#if status(computer) === 'online' && canOrder(computer)}
		{@const ordering = orderMutation.isPending && orderMutation.variables?.computer.id === computer.id}
		<Button
			class="flex-1 mobile-layout:h-11"
			variant="outline"
			disabled={ordering}
			onclick={() => confirmOrder(computer, 'shutdown')}
		>
			{#if ordering}<Spinner />{:else}<PowerIcon class="size-4" />{/if}
			{m.computers_shutdown()}
		</Button>
		{#if computer.agent?.restart && isMobile.current}
			<Button variant="secondary" class="h-11 flex-1" disabled={ordering} onclick={() => confirmOrder(computer, 'restart')}>
				<RestartIcon class="size-4" />{m.computers_restart()}
			</Button>
		{:else if computer.agent?.restart}
			<Button
				variant="outline"
				size="icon"
				title={m.computers_restart()}
				aria-label={m.computers_restart()}
				disabled={ordering}
				onclick={() => confirmOrder(computer, 'restart')}
			>
				<RestartIcon class="size-4" />
			</Button>
		{/if}
		{#if !isMobile.current}
			<Button
				variant="outline"
				size="icon"
				title={m.computers_sleep()}
				aria-label={m.computers_sleep()}
				disabled={ordering}
				onclick={() => confirmOrder(computer, 'sleep')}
			>
				<MoonIcon class="size-4" />
			</Button>
		{/if}
	{:else}
		{@const isWaking = status(computer) === 'waking'}
		<Button
			class="flex-1 mobile-layout:h-11"
			disabled={busy || isWaking || status(computer) === 'online'}
			title={status(computer) === 'online' && !computer.agent ? m.computers_shutdown_needs_app() : undefined}
			onclick={() => wakeMutation.mutate(computer)}
		>
			{#if busy || isWaking}<Spinner />{:else}<PowerIcon class="size-4" />{/if}
			{isWaking ? m.computers_waking() : m.computers_wake()}
		</Button>
	{/if}
{/snippet}

{#snippet addPanel(device: NetworkDevice)}
	{@const info = kindInfo(device.kind)}
	{@const Icon = info.icon}
	<form
		class="flex flex-col gap-2"
		onsubmit={(event) => {
			event.preventDefault();
			addDevice(device);
		}}
	>
		<div class="flex items-center gap-3">
			<span class="flex size-11 shrink-0 items-center justify-center rounded-xl bg-primary/10 text-primary">
				<Icon class="size-6" />
			</span>
			<div class="flex min-w-0 flex-1 flex-col gap-1">
				<Input bind:value={pickName} maxlength={60} aria-label={m.computers_name()} required />
				<p class="truncate font-mono text-xs text-muted-foreground">{device.ip} · {device.mac}</p>
			</div>
			<Button type="submit" disabled={saveMutation.isPending || !pickName.trim()}>
				{#if saveMutation.isPending}<Spinner />{:else}<AddIcon class="size-4" />{/if}
				{m.network_add()}
			</Button>
		</div>
		{#if !info.pc}
			<p class="text-xs text-muted-foreground">{m.network_not_pc({ kind: info.label().toLowerCase() })}</p>
		{/if}
	</form>
{/snippet}

{#snippet mapPanel(node: MapNode)}
	{@const entry = entryOf(node.id)}
	{#if entry?.computer}
		{@const computer = entry.computer}
		{@const Icon = kindInfo(node.kind).icon}
		<div class="flex flex-col gap-3 sm:flex-row sm:items-center">
			<div class="flex min-w-0 flex-1 items-center gap-3">
				<span class="flex size-11 shrink-0 items-center justify-center rounded-xl bg-primary/10 text-primary">
					<Icon class="size-6" />
				</span>
				<div class="min-w-0">
					<p class="truncate font-medium">{computer.name}</p>
					<p class="truncate text-xs {STATUS[status(computer)].text}">
						{STATUS[status(computer)].label()}{#if !isMobile.current}<span class="font-mono text-muted-foreground">
								· {computer.address || computer.mac}</span
							>{/if}
					</p>
				</div>
			</div>
			<div class="flex items-center gap-2">
				{@render power(computer)}
				{#if !isMobile.current}
					<Button
						variant="outline"
						size="icon"
						title={m.computers_edit()}
						aria-label={m.computers_edit()}
						onclick={() => openEditor(computer)}
					>
						<EditIcon class="size-4" />
					</Button>
				{/if}
			</div>
		</div>
	{:else if entry?.device?.self}
		<p class="text-sm">
			{m.network_self_text()}<span class="font-mono text-xs text-muted-foreground"> · {entry.device.ip}</span>
		</p>
	{:else if entry?.device}
		{@render addPanel(entry.device)}
	{/if}
{/snippet}

{#snippet tips()}
	<div
		class="flex flex-col gap-2 rounded-2xl border border-border/60 p-4 text-sm mobile-layout:rounded-3xl mobile-layout:border-0 mobile-layout:bg-(--m3-surface-container)"
	>
		<p class="font-medium">{m.computers_tips_title()}</p>
		<ul class="flex list-disc flex-col gap-1.5 pl-5 text-muted-foreground">
			<li>{m.computers_tip_bios()}</li>
			<li>{m.computers_tip_card()}</li>
			<li>{m.computers_tip_fast_startup()}</li>
			<li>{m.computers_tip_cable()}</li>
			<li>
				{m.computers_tip_app()}
				<a
					class="text-primary underline-offset-4 hover:underline"
					href={DESKTOP_APP_DOWNLOAD}
					target="_blank"
					rel="noopener noreferrer">{m.computers_tip_app_link()}</a
				>
			</li>
		</ul>
	</div>
{/snippet}

<div class="flex flex-col gap-6 mobile-layout:gap-4">
	<header
		class="flex flex-col gap-4 sm:flex-row sm:items-center sm:justify-between mobile-layout:flex-row mobile-layout:items-center mobile-layout:gap-3"
	>
		<div class="flex min-w-0 flex-1 flex-col gap-1">
			<h1 class="text-2xl font-semibold tracking-tight md:text-3xl mobile-layout:hidden">{m.computers_title()}</h1>
			<p class="text-sm text-muted-foreground">{m.computers_subtitle()}</p>
		</div>
		{#if !isMobile.current}
			<Button class="shrink-0" onclick={() => openEditor(null)}>
				<AddIcon class="size-4" />{m.computers_add()}
			</Button>
		{/if}
	</header>

	{#if thisPC && (!thisPC.linked || !thisPCListed)}
		<div
			class="flex flex-col gap-3 rounded-2xl border border-primary/30 bg-primary/5 p-4 sm:flex-row sm:items-center mobile-layout:rounded-3xl"
		>
			<span
				class="flex size-11 shrink-0 items-center justify-center rounded-xl bg-primary/15 text-primary mobile-layout:rounded-full"
			>
				<ComputerIcon class="size-6" />
			</span>
			<div class="flex min-w-0 flex-1 flex-col gap-0.5">
				<p class="font-medium">{m.computers_this_pc_title()}</p>
				<p class="text-sm text-muted-foreground">{m.computers_this_pc_text()}</p>
			</div>
			<Button class="mobile-layout:h-11" disabled={linkMutation.isPending} onclick={() => linkMutation.mutate()}>
				{#if linkMutation.isPending}<Spinner />{/if}
				{m.computers_link()}
			</Button>
		</div>
	{/if}

	{#if thisPC?.wolUrl}
		<div
			class="flex flex-col gap-3 rounded-2xl border border-border/60 p-4 sm:flex-row sm:items-center mobile-layout:rounded-3xl"
		>
			<div class="flex min-w-0 flex-1 flex-col gap-0.5">
				<p class="font-medium">{m.computers_wol_setup_title()}</p>
				<p class="text-sm text-muted-foreground">{m.computers_wol_setup_text()}</p>
			</div>
			<Button
				variant="outline"
				class="shrink-0 mobile-layout:h-11"
				onclick={() => {
					if (thisPC?.wolUrl) window.location.href = thisPC.wolUrl;
				}}
			>
				{m.computers_wol_setup_button()}
			</Button>
		</div>
	{/if}

	{#if isMobile.current && !installed}
		<Alert.Root variant="info">
			<InfoIcon class="size-4" />
			<Alert.Title>{m.computers_install_title()}</Alert.Title>
			<Alert.Description>
				<p>
					{m.computers_install_text()}
					<a class="text-primary underline-offset-4 hover:underline" href={ANDROID_APP_DOWNLOAD}>{m.phone_app_download()}</a>
				</p>
			</Alert.Description>
		</Alert.Root>
	{/if}

	<div class="flex flex-col gap-6 mobile-layout:gap-4">
		<div class="mobile-layout:order-2">
			<NetworkMap
				title={m.network_title()}
				hint={isMobile.current ? m.network_hint_phone() : m.network_hint()}
				nodes={pageNodes}
				scanning={scanQuery.isFetching}
				error={scanQuery.isError ? m.computers_scan_failed() : undefined}
				bind:selected={pageSelected}
				onrescan={() => scanQuery.refetch()}
				selection={mapPanel}
			/>
		</div>

		<div class="flex flex-col gap-4 mobile-layout:order-1">
			{#if computersQuery.isPending}
				<div class="grid gap-4 sm:grid-cols-2 xl:grid-cols-3">
					<Skeleton class="h-36" />
					<Skeleton class="h-36" />
				</div>
			{:else if computersQuery.isError}
				<p class="text-sm text-destructive">{extractApiErrorMessage(computersQuery.error)}</p>
			{:else if computers.length === 0}
				<div
					class="flex flex-col items-center gap-3 rounded-3xl border border-dashed p-8 text-center mobile-layout:border-0 mobile-layout:bg-(--m3-surface-container)"
				>
					<Nestor pose="idle" size={96} animate="hover" />
					<p class="font-medium">{m.computers_empty_title()}</p>
					{#if isMobile.current}
						<p class="max-w-md text-sm text-muted-foreground">{m.computers_empty_phone()}</p>
					{:else}
						<p class="max-w-md text-sm text-muted-foreground">{m.computers_empty_text()}</p>
						<Button onclick={() => openEditor(null)}>
							<AddIcon class="size-4" />{m.computers_add()}
						</Button>
					{/if}
				</div>
			{:else}
				<div class="grid gap-4 sm:grid-cols-2 xl:grid-cols-3 mobile-layout:gap-3">
					{#each computers as computer (computer.id)}
						{@const state = STATUS[status(computer)]}
						<article
							class="flex flex-col gap-4 rounded-2xl border bg-card p-4 mobile-layout:rounded-3xl mobile-layout:border-0 mobile-layout:bg-(--m3-surface-container)"
						>
							<div class="flex items-start gap-3">
								<span
									class="flex size-11 shrink-0 items-center justify-center rounded-xl bg-primary/12 text-primary mobile-layout:rounded-2xl"
								>
									<ComputerIcon class="size-6" />
								</span>
								<div class="min-w-0 flex-1">
									<div class="flex min-w-0 items-center gap-2">
										<h2 class="truncate font-medium">{computer.name}</h2>
										{#if thisPC?.id === computer.id}
											<span class="shrink-0 rounded-full bg-primary/15 px-2 py-0.5 text-xs text-primary"
												>{m.computers_this_pc()}</span
											>
										{/if}
									</div>
									{#if !isMobile.current}
										<p class="truncate font-mono text-xs text-muted-foreground">
											{computer.address ? `${computer.address} · ${computer.mac}` : computer.mac}
										</p>
									{/if}
									{#if computer.agent}
										<p class="truncate text-xs text-muted-foreground">{m.computers_app_linked()}</p>
									{/if}
								</div>
								<span
									class="flex shrink-0 items-center gap-1.5 rounded-full px-2.5 py-1 text-xs font-medium {state.pill}"
									title={status(computer) === 'unknown' ? m.computers_unknown_hint() : undefined}
								>
									<span class="size-2 rounded-full {state.dot}"></span>
									{state.label()}
								</span>
							</div>
							<div class="flex items-center gap-2">
								{@render power(computer)}
								{#if !isMobile.current}
									<Button
										variant="outline"
										size="icon"
										title={m.computers_edit()}
										aria-label={m.computers_edit()}
										onclick={() => openEditor(computer)}
									>
										<EditIcon class="size-4" />
									</Button>
									<Button
										variant="outline"
										size="icon"
										title={m.computers_delete()}
										aria-label={m.computers_delete()}
										onclick={() => confirmRemove(computer)}
									>
										<TrashIcon class="size-4" />
									</Button>
								{/if}
							</div>
						</article>
					{/each}
				</div>
			{/if}
		</div>
	</div>

	{#if !isMobile.current}
		{@render tips()}
	{/if}
</div>

<ResponsiveDialog.Root
	bind:open={editorOpen}
	title={editing ? m.computers_edit_title({ name: editing.name }) : m.computers_add()}
	contentClass={editing ? 'sm:max-w-120' : 'sm:max-w-2xl'}
>
	{#if !editing}
		<div class="flex flex-col gap-3 pt-4">
			<NetworkMap
				hint={m.network_pick_hint()}
				nodes={pickNodes}
				scanning={scanQuery.isFetching}
				error={scanQuery.isError ? m.computers_scan_failed() : undefined}
				bind:selected={dialogPick}
				onrescan={() => scanQuery.refetch()}
				selection={mapPanel}
			/>
			{#if !manual}
				<Button variant="link" onclick={() => (manual = true)}>{m.network_manual()}</Button>
			{/if}
		</div>
	{/if}
	{#if editing || manual}
		<form id="computer-form" onsubmit={save} class="grid gap-4 py-4">
			<div class="grid gap-2">
				<Label for="computer-name">{m.computers_name()}</Label>
				<Input id="computer-name" bind:value={form.name} placeholder={m.computers_name_placeholder()} maxlength={60} required />
			</div>
			<div class="grid gap-2">
				<Label for="computer-mac">{m.computers_mac()}</Label>
				<Input
					id="computer-mac"
					bind:value={form.mac}
					placeholder="AA:BB:CC:DD:EE:FF"
					autocomplete="off"
					spellcheck={false}
					required
				/>
				<p class="text-xs text-muted-foreground">{m.computers_mac_hint()}</p>
			</div>
			{#if editing?.agent}
				{@const linked = editing}
				<div class="flex items-center justify-between gap-3 rounded-2xl border p-3 text-sm">
					<span class="text-muted-foreground">{m.computers_app_linked()}</span>
					<Button type="button" variant="destructive" size="sm" onclick={() => confirmUnlink(linked)}>
						{m.computers_unlink()}
					</Button>
				</div>
			{/if}
			<div class="grid gap-2">
				<Label for="computer-address">{m.computers_address()}</Label>
				<Input id="computer-address" bind:value={form.address} placeholder="192.168.1.50" autocomplete="off" spellcheck={false} />
				<p class="text-xs text-muted-foreground">{m.computers_address_hint()}</p>
			</div>
		</form>
	{/if}

	{#snippet footer()}
		<div class="flex justify-end gap-2">
			<Button variant="ghost" onclick={() => (editorOpen = false)}>{m.common_cancel()}</Button>
			{#if editing || manual}
				<Button type="submit" form="computer-form" disabled={saveMutation.isPending}>
					{#if saveMutation.isPending}<Spinner />{/if}
					{m.computers_save()}
				</Button>
			{/if}
		</div>
	{/snippet}
</ResponsiveDialog.Root>

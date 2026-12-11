<script lang="ts">
	import { createMutation, createQuery, useQueryClient } from '@tanstack/svelte-query';
	import { onMount } from 'svelte';
	import { toast } from 'svelte-sonner';
	import { SvelteMap } from 'svelte/reactivity';

	import { openConfirmDialog } from '#lib/components/confirm-dialog/index.js';
	import * as Alert from '#lib/components/ui/alert/index.js';
	import { Button } from '#lib/components/ui/button/index.js';
	import { Input } from '#lib/components/ui/input/index.js';
	import { Label } from '#lib/components/ui/label/index.js';
	import * as ResponsiveDialog from '#lib/components/ui/responsive-dialog/index.js';
	import { Skeleton } from '#lib/components/ui/skeleton/index.js';
	import { Spinner } from '#lib/components/ui/spinner/index.js';
	import { IsMobile } from '#lib/hooks/is-mobile.svelte.js';
	import { AddIcon, ComputerIcon, EditIcon, InfoIcon, PowerIcon, SearchIcon, TrashIcon } from '#lib/icons/index.js';
	import { m } from '#lib/paraglide/messages.js';
	import { queryKeys } from '#lib/query/query-keys.js';
	import { computerService } from '#lib/services/computer-service.js';
	import type { ComputerInput, ComputerState, NetworkDevice } from '#lib/types/computer.js';
	import { extractApiErrorMessage } from '#lib/utils/api.js';

	// A PC just woken shows « Démarrage… » for up to two minutes, until it answers on the network.
	const WAKE_WINDOW_MS = 120_000;

	type Status = 'online' | 'waking' | 'offline' | 'unknown';

	const queryClient = useQueryClient();
	const isMobile = new IsMobile();
	const waking = new SvelteMap<string, number>();

	const computersQuery = createQuery(() => ({
		queryKey: queryKeys.computers,
		queryFn: () => computerService.list(),
		refetchInterval: waking.size > 0 ? 3_000 : 15_000
	}));
	const computers = $derived(computersQuery.data ?? []);

	function status(computer: ComputerState): Status {
		if (computer.online) return 'online';
		const since = waking.get(computer.id);
		if (since && Date.now() - since < WAKE_WINDOW_MS) return 'waking';
		return computer.online === false ? 'offline' : 'unknown';
	}

	// A wake-up is forgotten once the PC answers or its window is over.
	$effect(() => {
		for (const computer of computers) {
			const since = waking.get(computer.id);
			if (since && (computer.online || Date.now() - since >= WAKE_WINDOW_MS)) waking.delete(computer.id);
		}
	});

	const STATUS = {
		online: { label: m.computers_online, dot: 'bg-success', text: 'text-success' },
		waking: { label: m.computers_waking, dot: 'bg-primary animate-pulse', text: 'text-primary' },
		offline: { label: m.computers_offline, dot: 'bg-muted-foreground/50', text: 'text-muted-foreground' },
		unknown: { label: m.computers_unknown, dot: 'bg-muted-foreground/30', text: 'text-muted-foreground' }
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

	function openEditor(computer: ComputerState | null) {
		editing = computer;
		form = { name: computer?.name ?? '', mac: computer?.mac ?? '', address: computer?.address ?? '' };
		devices = null;
		editorOpen = true;
	}

	// Network search: the devices of the home network, to fill the form with one click.
	let devices = $state<NetworkDevice[] | null>(null);
	const scanMutation = createMutation(() => ({
		mutationFn: () => computerService.scan(),
		onSuccess: (found) => (devices = found),
		onError: (error) => toast.error(m.computers_scan_failed(), { description: extractApiErrorMessage(error) })
	}));

	// A MAC address with the "locally administered" bit is a private address, which phones and tablets use.
	const privateMAC = (mac: string) => /^.[26AE]/i.test(mac);

	function pick(device: NetworkDevice) {
		form = { name: device.name ?? form.name, mac: device.mac, address: device.ip };
		devices = null;
	}

	async function refresh() {
		await queryClient.invalidateQueries({ queryKey: queryKeys.computers });
	}

	const saveMutation = createMutation(() => ({
		mutationFn: (input: ComputerInput) => (editing ? computerService.update(editing.id, input) : computerService.create(input)),
		onSuccess: async () => {
			toast.success(m.computers_saved());
			editorOpen = false;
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

{#snippet tips()}
	<div class="flex flex-col gap-2 rounded-2xl border border-border/60 p-4 text-sm">
		<p class="font-medium">{m.computers_tips_title()}</p>
		<ul class="flex list-disc flex-col gap-1.5 pl-5 text-muted-foreground">
			<li>{m.computers_tip_bios()}</li>
			<li>{m.computers_tip_card()}</li>
			<li>{m.computers_tip_cable()}</li>
		</ul>
	</div>
{/snippet}

<div class="flex flex-col gap-6">
	<header class="flex flex-col gap-4 sm:flex-row sm:items-center sm:justify-between">
		<div class="flex flex-col gap-1">
			<h1 class="text-2xl font-semibold tracking-tight md:text-3xl">{m.computers_title()}</h1>
			<p class="text-sm text-muted-foreground">{m.computers_subtitle()}</p>
		</div>
		<Button onclick={() => openEditor(null)}>
			<AddIcon class="size-4" />{m.computers_add()}
		</Button>
	</header>

	{#if isMobile.current && !installed}
		<Alert.Root variant="info">
			<InfoIcon class="size-4" />
			<Alert.Title>{m.computers_install_title()}</Alert.Title>
			<Alert.Description>{m.computers_install_text()}</Alert.Description>
		</Alert.Root>
	{/if}

	{#if computersQuery.isPending}
		<div class="grid gap-4 sm:grid-cols-2 xl:grid-cols-3">
			<Skeleton class="h-36" />
			<Skeleton class="h-36" />
		</div>
	{:else if computersQuery.isError}
		<p class="text-sm text-destructive">{extractApiErrorMessage(computersQuery.error)}</p>
	{:else if computers.length === 0}
		<div class="flex flex-col items-center gap-3 rounded-2xl border border-dashed p-8 text-center">
			<span class="flex size-14 items-center justify-center rounded-2xl bg-primary/10 text-primary">
				<ComputerIcon class="size-7" />
			</span>
			<p class="font-medium">{m.computers_empty_title()}</p>
			<p class="max-w-md text-sm text-muted-foreground">{m.computers_empty_text()}</p>
			<Button onclick={() => openEditor(null)}>
				<AddIcon class="size-4" />{m.computers_add()}
			</Button>
		</div>
		{@render tips()}
	{:else}
		<div class="grid gap-4 sm:grid-cols-2 xl:grid-cols-3">
			{#each computers as computer (computer.id)}
				{@const state = STATUS[status(computer)]}
				{@const busy = wakeMutation.isPending && wakeMutation.variables?.id === computer.id}
				<article class="flex flex-col gap-4 rounded-2xl border bg-card p-4">
					<div class="flex items-start gap-3">
						<span class="flex size-11 shrink-0 items-center justify-center rounded-xl bg-primary/10 text-primary">
							<ComputerIcon class="size-6" />
						</span>
						<div class="min-w-0 flex-1">
							<h2 class="truncate font-medium">{computer.name}</h2>
							<p class="truncate font-mono text-xs text-muted-foreground">{computer.address || computer.mac}</p>
						</div>
						<span
							class="flex shrink-0 items-center gap-1.5 text-xs font-medium {state.text}"
							title={status(computer) === 'unknown' ? m.computers_unknown_hint() : undefined}
						>
							<span class="size-2 rounded-full {state.dot}"></span>
							{state.label()}
						</span>
					</div>
					<div class="flex items-center gap-2">
						<Button
							class="flex-1"
							disabled={busy || status(computer) === 'online' || status(computer) === 'waking'}
							onclick={() => wakeMutation.mutate(computer)}
						>
							{#if busy}<Spinner />{:else}<PowerIcon class="size-4" />{/if}
							{m.computers_wake()}
						</Button>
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
					</div>
				</article>
			{/each}
		</div>
		{@render tips()}
	{/if}
</div>

<ResponsiveDialog.Root
	bind:open={editorOpen}
	title={editing ? m.computers_edit_title({ name: editing.name }) : m.computers_add()}
	contentClass="sm:max-w-120"
>
	<form id="computer-form" onsubmit={save} class="grid gap-4 py-4">
		{#if !editing}
			<div class="flex flex-col gap-2 rounded-2xl border border-primary/30 bg-primary/5 p-3">
				<Button type="button" variant="outline" disabled={scanMutation.isPending} onclick={() => scanMutation.mutate()}>
					{#if scanMutation.isPending}<Spinner />{:else}<SearchIcon class="size-4" />{/if}
					{scanMutation.isPending ? m.computers_scanning() : m.computers_scan()}
				</Button>
				{#if devices !== null}
					{#if devices.length === 0}
						<p class="text-sm text-muted-foreground">{m.computers_scan_none()}</p>
					{:else}
						<p class="text-xs text-muted-foreground">{m.computers_scan_pick()}</p>
						<ul class="flex max-h-64 flex-col gap-1 overflow-y-auto">
							{#each devices as device (device.mac)}
								<li>
									<button
										type="button"
										class="flex w-full items-center gap-3 rounded-xl px-3 py-2 text-left hover:bg-muted/60 disabled:opacity-50"
										disabled={device.known}
										onclick={() => pick(device)}
									>
										<span class="min-w-0 flex-1">
											<span class="block truncate text-sm font-medium">{device.name || m.computers_scan_unnamed()}</span>
											<span class="block truncate font-mono text-xs text-muted-foreground">{device.ip} · {device.mac}</span>
										</span>
										{#if device.known}
											<span class="shrink-0 text-xs text-muted-foreground">{m.computers_scan_known()}</span>
										{:else if device.router}
											<span class="shrink-0 text-xs text-muted-foreground">{m.computers_scan_router()}</span>
										{:else if privateMAC(device.mac)}
											<span class="shrink-0 text-xs text-muted-foreground" title={m.computers_scan_phone_hint()}
												>{m.computers_scan_phone()}</span
											>
										{/if}
									</button>
								</li>
							{/each}
						</ul>
					{/if}
				{/if}
			</div>
		{/if}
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
		<div class="grid gap-2">
			<Label for="computer-address">{m.computers_address()}</Label>
			<Input id="computer-address" bind:value={form.address} placeholder="192.168.1.50" autocomplete="off" spellcheck={false} />
			<p class="text-xs text-muted-foreground">{m.computers_address_hint()}</p>
		</div>
	</form>

	{#snippet footer()}
		<div class="flex justify-end gap-2">
			<Button variant="ghost" onclick={() => (editorOpen = false)}>{m.common_cancel()}</Button>
			<Button type="submit" form="computer-form" disabled={saveMutation.isPending}>
				{#if saveMutation.isPending}<Spinner />{/if}
				{m.computers_save()}
			</Button>
		</div>
	{/snippet}
</ResponsiveDialog.Root>

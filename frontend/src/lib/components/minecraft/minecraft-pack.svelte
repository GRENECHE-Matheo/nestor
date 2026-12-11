<script lang="ts">
	import { createMutation, createQuery, useQueryClient } from '@tanstack/svelte-query';
	import { toast } from 'svelte-sonner';

	import { openConfirmDialog } from '#lib/components/confirm-dialog/index.js';
	import TakeoverDialog from '#lib/components/takeover/takeover-dialog.svelte';
	import { Button } from '#lib/components/ui/button/index.js';
	import { Skeleton } from '#lib/components/ui/skeleton/index.js';
	import { Spinner } from '#lib/components/ui/spinner/index.js';
	import { Switch } from '#lib/components/ui/switch/index.js';
	import { InfoIcon, RestartIcon, TrashIcon, UploadIcon } from '#lib/icons/index.js';
	import { m } from '#lib/paraglide/messages.js';
	import { queryKeys } from '#lib/query/query-keys.js';
	import { minecraftService } from '#lib/services/minecraft-service.js';
	import { extractApiErrorMessage } from '#lib/utils/api.js';
	import { bytes } from '#lib/utils/formatting.js';

	import MinecraftPackSharing from './minecraft-pack-sharing.svelte';

	// The resource pack of a server: drop or pick a .zip, Nestor keeps it, offers it to the players and sets the server.
	// When another tool sets the pack, Nestor offers to take the server over, pack included.
	let {
		serverId,
		serverName,
		running,
		onRestart,
		onTakenOver
	}: {
		serverId: string;
		serverName: string;
		running: boolean;
		onRestart: () => void;
		onTakenOver?: (id: string) => void;
	} = $props();
	let takeoverOpen = $state(false);
	// The server's name when it is handed over: the page refreshes meanwhile and sees the old container renamed.
	let handedName = $state('');

	const queryClient = useQueryClient();
	const packQuery = createQuery(() => ({
		queryKey: queryKeys.minecraft.pack(serverId),
		queryFn: () => minecraftService.pack(serverId)
	}));
	const packState = $derived(packQuery.data);
	// A change applies at the next start of the server.
	let changed = $state(false);

	function done(next: Awaited<ReturnType<typeof minecraftService.pack>>) {
		queryClient.setQueryData(queryKeys.minecraft.pack(serverId), next);
		changed = true;
	}

	const uploadMutation = createMutation(() => ({
		mutationFn: (file: File) => minecraftService.uploadPack(serverId, file),
		onSuccess: (next, file) => {
			done(next);
			toast.success(m.minecraft_pack_added({ name: file.name }), {
				description: running ? m.minecraft_pack_restart_hint() : undefined
			});
		},
		onError: (error) => {
			// Said plainly rather than in the server's words.
			const message = extractApiErrorMessage(error);
			if (message.includes('not a resource pack')) toast.error(m.minecraft_pack_not_a_pack());
			else if (message.includes('at most 250 MB')) toast.error(m.minecraft_pack_too_big());
			else toast.error(m.minecraft_pack_failed(), { description: message });
		}
	}));

	const removeMutation = createMutation(() => ({
		mutationFn: () => minecraftService.removePack(serverId),
		onSuccess: (next) => {
			done(next);
			toast.success(m.minecraft_pack_removed());
		},
		onError: (error) => toast.error(m.minecraft_pack_failed(), { description: extractApiErrorMessage(error) })
	}));

	const requiredMutation = createMutation(() => ({
		mutationFn: (required: boolean) =>
			minecraftService.saveSettings(serverId, { 'require-resource-pack': required ? 'true' : 'false' }),
		onSuccess: async () => {
			changed = true;
			await queryClient.invalidateQueries({ queryKey: queryKeys.minecraft.pack(serverId) });
		},
		onError: (error) => toast.error(m.minecraft_pack_failed(), { description: extractApiErrorMessage(error) })
	}));

	let input = $state<HTMLInputElement | null>(null);
	let over = $state(false);

	function send(files: FileList | null | undefined) {
		const file = files?.[0];
		if (!file) return;
		if (!file.name.toLowerCase().endsWith('.zip')) {
			toast.error(m.minecraft_pack_not_zip());
			return;
		}
		uploadMutation.mutate(file);
	}

	function confirmRemove() {
		openConfirmDialog({
			title: m.minecraft_pack_remove_title(),
			message: m.minecraft_pack_remove_message(),
			confirm: { label: m.minecraft_pack_remove(), destructive: true, action: () => removeMutation.mutate() }
		});
	}

	const fileName = (url?: string) => (url ? decodeURIComponent(url.split('/').pop() ?? url) : '');
</script>

{#if packQuery.isPending}
	<Skeleton class="h-48" />
{:else if packQuery.isError || !packState}
	<p class="text-sm text-destructive">{packQuery.error ? extractApiErrorMessage(packQuery.error) : ''}</p>
{:else if packState.managedElsewhere}
	{@const where = packState.project
		? packState.manager === 'portainer'
			? m.minecraft_pack_where_portainer({ project: packState.project })
			: m.minecraft_pack_where_project({ project: packState.project })
		: m.minecraft_pack_where_container()}
	<section class="flex flex-col gap-3 rounded-2xl border p-4">
		<div class="flex flex-col gap-0.5">
			<p class="font-medium">{fileName(packState.url)}</p>
			<p class="text-sm text-muted-foreground">{m.minecraft_pack_elsewhere({ where })}</p>
		</div>
		<div
			class="flex flex-col gap-3 rounded-xl border border-primary/30 bg-primary/5 p-3 sm:flex-row sm:items-center sm:justify-between"
		>
			<p class="text-sm">{m.minecraft_pack_takeover()}</p>
			<Button
				class="shrink-0"
				onclick={() => {
					handedName = serverName;
					takeoverOpen = true;
				}}>{m.takeover_button()}</Button
			>
		</div>
	</section>
	<TakeoverDialog
		containerId={serverId}
		bind:open={takeoverOpen}
		onDone={(result) => {
			const next = result.containers?.[handedName] ?? Object.values(result.containers ?? {})[0];
			if (next) onTakenOver?.(next);
		}}
	/>
{:else}
	<div class="flex flex-col gap-4">
		{#if packState.pack || packState.url}
			<section class="flex flex-col gap-3 rounded-2xl border p-4">
				<div class="flex items-start justify-between gap-3">
					<div class="flex min-w-0 flex-col gap-0.5">
						<p class="truncate font-medium">{packState.pack?.name ?? fileName(packState.url)}</p>
						<p class="text-xs text-muted-foreground">
							{packState.pack ? bytes.format(packState.pack.size, { decimalPlaces: 1 }) : m.minecraft_pack_external()}
						</p>
					</div>
					{#if packState.pack}
						<Button variant="outline" size="sm" disabled={removeMutation.isPending} onclick={confirmRemove}>
							<TrashIcon class="size-4" />{m.minecraft_pack_remove()}
						</Button>
					{/if}
				</div>
				<label class="flex items-center justify-between gap-4 rounded-xl bg-muted/30 p-3">
					<span class="flex flex-col gap-0.5">
						<span class="text-sm font-medium">{m.minecraft_setting_require_pack()}</span>
						<span class="text-xs text-muted-foreground">{m.minecraft_setting_require_pack_hint()}</span>
					</span>
					<Switch
						checked={packState.required}
						disabled={requiredMutation.isPending}
						onCheckedChange={(required) => requiredMutation.mutate(required)}
					/>
				</label>
			</section>
		{/if}

		<div
			role="region"
			aria-label={m.minecraft_pack_drop()}
			ondragover={(event) => {
				event.preventDefault();
				over = true;
			}}
			ondragleave={() => (over = false)}
			ondrop={(event) => {
				event.preventDefault();
				over = false;
				send(event.dataTransfer?.files);
			}}
			class="flex flex-col items-center gap-3 rounded-2xl border-2 border-dashed p-8 text-center transition-colors {over
				? 'border-primary bg-primary/10'
				: 'border-border'}"
		>
			{#if uploadMutation.isPending}
				<Spinner class="size-6" />
				<p class="text-sm font-medium">{m.minecraft_pack_sending()}</p>
			{:else}
				<span class="flex size-12 items-center justify-center rounded-2xl bg-primary/15 text-primary">
					<UploadIcon class="size-6" />
				</span>
				<p class="font-medium">{packState.pack || packState.url ? m.minecraft_pack_replace() : m.minecraft_pack_drop()}</p>
				<p class="text-xs text-muted-foreground">{m.minecraft_pack_or()}</p>
				<Button onclick={() => input?.click()}>{m.minecraft_pack_choose()}</Button>
			{/if}
			<input
				bind:this={input}
				type="file"
				accept=".zip,application/zip"
				class="hidden"
				onchange={(event) => {
					send(event.currentTarget.files);
					event.currentTarget.value = '';
				}}
			/>
		</div>

		<p class="flex items-start gap-2 text-xs text-muted-foreground">
			<InfoIcon class="mt-0.5 size-3.5 shrink-0" />
			{packState.fromInternet ? m.minecraft_pack_internet({ address: packState.address }) : m.minecraft_pack_home_only()}
		</p>

		<MinecraftPackSharing />

		{#if changed && running}
			<Button class="w-fit" variant="outline" onclick={onRestart}>
				<RestartIcon class="size-4" />{m.minecraft_restart_now()}
			</Button>
		{/if}
	</div>
{/if}

<script lang="ts">
	import { createMutation, createQuery, useQueryClient } from '@tanstack/svelte-query';
	import { toast } from 'svelte-sonner';

	import { openConfirmDialog } from '#lib/components/confirm-dialog/index.js';
	import { Button } from '#lib/components/ui/button/index.js';
	import { Input } from '#lib/components/ui/input/index.js';
	import { Label } from '#lib/components/ui/label/index.js';
	import { Spinner } from '#lib/components/ui/spinner/index.js';
	import { Switch } from '#lib/components/ui/switch/index.js';
	import { AlertIcon, GlobeIcon, InfoIcon } from '#lib/icons/index.js';
	import { m } from '#lib/paraglide/messages.js';
	import { queryKeys } from '#lib/query/query-keys.js';
	import { minecraftService } from '#lib/services/minecraft-service.js';
	import { extractApiErrorMessage } from '#lib/utils/api.js';

	// Sharing the packs on the Internet: Nestor serves them on a port of their own, and nothing else.
	const queryClient = useQueryClient();
	const sharingQuery = createQuery(() => ({
		queryKey: queryKeys.minecraft.packSharing,
		queryFn: () => minecraftService.packSharing()
	}));
	const sharing = $derived(sharingQuery.data);

	let editing = $state(false);
	let address = $state('');
	let port = $state(8091);
	const suggested = $derived(!!sharing && !sharing.address && !!sharing.suggestedAddress && address === sharing.suggestedAddress);

	function startEditing() {
		if (!sharing) return;
		address = sharing.address || sharing.suggestedAddress || '';
		port = sharing.enabled ? sharing.port : sharing.suggestedPort || sharing.port || 8091;
		editing = true;
	}

	type SharingInput = Parameters<typeof minecraftService.setPackSharing>[0];
	const saveMutation = createMutation(() => ({
		mutationFn: (input: SharingInput) => minecraftService.setPackSharing(input),
		onSuccess: async (next, input) => {
			queryClient.setQueryData(queryKeys.minecraft.packSharing, next);
			editing = false;
			toast.success(input.enabled ? m.minecraft_sharing_done() : m.minecraft_sharing_stopped(), {
				description: m.minecraft_sharing_restart()
			});
			await queryClient.invalidateQueries({ queryKey: ['minecraft', 'pack'] });
		},
		onError: (error, input) => {
			const message = extractApiErrorMessage(error);
			// Another container serves this port: Nestor offers to stop it, never to delete it.
			const taken = /another container uses this port: (.+)$/.exec(message);
			if (taken && !input.stopOther) {
				openConfirmDialog({
					title: m.minecraft_sharing_taken_title({ port: String(input.port ?? 8091) }),
					message: m.minecraft_sharing_taken_message({ container: taken[1] ?? '' }),
					confirm: {
						label: m.minecraft_sharing_taken_confirm(),
						action: () => saveMutation.mutate({ ...input, stopOther: true })
					}
				});
				return;
			}
			toast.error(m.minecraft_sharing_failed(), { description: message });
		}
	}));

	function share(event: SubmitEvent) {
		event.preventDefault();
		saveMutation.mutate({ address: address.trim(), port: Number(port) || 8091, enabled: true });
	}

	function turnOff() {
		if (!sharing) return;
		saveMutation.mutate({ address: sharing.address, port: sharing.port, enabled: false });
	}
</script>

{#if sharing?.available}
	<section class="flex flex-col gap-3 rounded-2xl border p-4">
		<div class="flex items-center justify-between gap-4">
			<span class="flex min-w-0 items-center gap-3">
				<span class="flex size-9 shrink-0 items-center justify-center rounded-xl bg-primary/15 text-primary">
					<GlobeIcon class="size-5" />
				</span>
				<span class="flex min-w-0 flex-col gap-0.5">
					<span class="text-sm font-medium">{m.minecraft_sharing_title()}</span>
					<span class="truncate text-xs text-muted-foreground">
						{sharing.enabled
							? m.minecraft_sharing_on({ address: `${sharing.address}:${sharing.port}` })
							: m.minecraft_sharing_off_hint()}
					</span>
				</span>
			</span>
			{#if saveMutation.isPending}
				<Spinner class="size-5" />
			{:else}
				<Switch
					checked={sharing.enabled || editing}
					onCheckedChange={(on) => {
						if (on) startEditing();
						else if (sharing.enabled) turnOff();
						else editing = false;
					}}
				/>
			{/if}
		</div>

		{#if editing}
			<form class="flex flex-col gap-3 rounded-xl bg-muted/30 p-3" onsubmit={share}>
				<div class="grid gap-3 sm:grid-cols-4">
					<div class="grid gap-1.5 sm:col-span-3">
						<Label for="pack-sharing-address">{m.minecraft_sharing_address()}</Label>
						<Input
							id="pack-sharing-address"
							bind:value={address}
							placeholder="monserveur.example.com"
							autocomplete="off"
							spellcheck={false}
							required
						/>
					</div>
					<div class="grid gap-1.5">
						<Label for="pack-sharing-port">{m.minecraft_sharing_port()}</Label>
						<Input id="pack-sharing-port" type="number" min={1} max={65535} bind:value={port} required />
					</div>
				</div>
				<p class="text-xs text-muted-foreground">
					{suggested ? m.minecraft_sharing_suggested() : m.minecraft_sharing_address_hint()}
				</p>
				<div class="flex justify-end gap-2">
					<Button type="button" variant="ghost" size="sm" onclick={() => (editing = false)}>{m.common_cancel()}</Button>
					<Button type="submit" size="sm" disabled={saveMutation.isPending || !address.trim()}
						>{m.minecraft_sharing_save()}</Button
					>
				</div>
			</form>
		{:else if sharing.enabled}
			{#if !sharing.running}
				<p class="flex items-start gap-2 text-xs text-warning">
					<AlertIcon class="mt-0.5 size-3.5 shrink-0" />{m.minecraft_sharing_not_running()}
				</p>
			{/if}
			<div class="flex items-start justify-between gap-3">
				<p class="flex items-start gap-2 text-xs text-muted-foreground">
					<InfoIcon class="mt-0.5 size-3.5 shrink-0" />
					{sharing.localAddress
						? m.minecraft_sharing_box({ port: String(sharing.port), local: sharing.localAddress })
						: m.minecraft_sharing_box_server({ port: String(sharing.port) })}
				</p>
				<Button variant="outline" size="sm" class="shrink-0" onclick={startEditing}>{m.minecraft_sharing_change()}</Button>
			</div>
		{/if}
	</section>
{/if}

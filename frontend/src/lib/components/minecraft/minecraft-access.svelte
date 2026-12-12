<script lang="ts">
	import { createMutation, createQuery, useQueryClient } from '@tanstack/svelte-query';
	import { toast } from 'svelte-sonner';

	import { Button } from '#lib/components/ui/button/index.js';
	import { Input } from '#lib/components/ui/input/index.js';
	import { Skeleton } from '#lib/components/ui/skeleton/index.js';
	import { Spinner } from '#lib/components/ui/spinner/index.js';
	import { AddIcon, CloseIcon, CrownIcon, ShieldUserIcon } from '#lib/icons/index.js';
	import { m } from '#lib/paraglide/messages.js';
	import { queryKeys } from '#lib/query/query-keys.js';
	import { minecraftService } from '#lib/services/minecraft-service.js';
	import type { MinecraftList } from '#lib/types/minecraft.js';
	import { extractApiErrorMessage } from '#lib/utils/api.js';

	// Who may join a server (the whitelist) and who may run its commands (operators). Changes apply live.
	let { serverId }: { serverId: string } = $props();

	const queryClient = useQueryClient();
	let newName = $state<Record<MinecraftList, string>>({ whitelist: '', operators: '' });

	const accessQuery = createQuery(() => ({
		queryKey: queryKeys.minecraft.access(serverId),
		queryFn: () => minecraftService.access(serverId)
	}));

	const changeMutation = createMutation(() => ({
		mutationFn: ({ list, name, add }: { list: MinecraftList; name: string; add: boolean }) =>
			add ? minecraftService.add(serverId, list, name) : minecraftService.remove(serverId, list, name),
		onSuccess: async (_, { list, name, add }) => {
			if (add) newName[list] = '';
			const messages = {
				whitelist: add ? m.minecraft_whitelist_added : m.minecraft_whitelist_removed,
				operators: add ? m.minecraft_operator_added : m.minecraft_operator_removed
			};
			toast.success(messages[list]({ name }));
			await queryClient.invalidateQueries({ queryKey: queryKeys.minecraft.access(serverId) });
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

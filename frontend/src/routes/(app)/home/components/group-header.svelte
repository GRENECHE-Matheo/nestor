<script lang="ts">
	import { cpu, memory } from '#lib/components/hosting/amounts.js';
	import { Button } from '#lib/components/ui/button/index.js';
	import * as DropdownMenu from '#lib/components/ui/dropdown-menu/index.js';
	import { Spinner } from '#lib/components/ui/spinner/index.js';
	import { ArrowDownIcon, ArrowUpIcon, EditIcon, EllipsisIcon, MemoryStickIcon, TrashIcon } from '#lib/icons/index.js';
	import { m } from '#lib/paraglide/messages.js';
	import { DEFAULT_SECTION_ID, type HomeGroup } from '#lib/utils/home-board.svelte.js';

	let {
		group,
		first,
		last,
		busy,
		editable,
		onToggle,
		onEdit,
		onMove,
		onRemove
	}: {
		group: HomeGroup;
		first: boolean;
		last: boolean;
		/** The server is changing the group. */
		busy: boolean;
		/** The user can rename the group, choose its apps and delete it. */
		editable: boolean;
		onToggle: () => void;
		onEdit: () => void;
		onMove: (step: -1 | 1) => void;
		onRemove: () => void;
	} = $props();

	const share = $derived(
		group.space?.cpuNano
			? m.spaces_app_part({ memory: memory(group.space.memoryBytes), cpu: cpu(group.space.cpuNano) })
			: undefined
	);
</script>

{#snippet shareLabel()}
	<MemoryStickIcon class="size-3.5 shrink-0" aria-hidden="true" />
	<span class="truncate tabular-nums">{share}</span>
{/snippet}

<div class="flex min-w-0 items-center gap-1.5">
	<button
		type="button"
		class="flex min-h-8 min-w-0 items-center gap-1.5 text-sm font-semibold tracking-wide text-muted-foreground uppercase transition-colors hover:text-foreground mobile-layout:min-h-10"
		aria-expanded={!group.collapsed}
		onclick={onToggle}
	>
		<ArrowDownIcon class="size-3.5 shrink-0 transition-transform {group.collapsed ? '-rotate-90' : ''}" />
		<span class="truncate">{group.name}</span>
		<span class="text-xs font-normal">{group.tiles.length}</span>
	</button>

	{#if share}
		{@const shareClass =
			'inline-flex min-w-0 items-center gap-1 rounded-full bg-primary/12 px-2.5 py-1 text-xs font-medium text-primary-text'}
		{#if editable}
			<button
				type="button"
				class="{shareClass} transition-colors hover:bg-primary/20"
				title={m.spaces_share()}
				aria-label="{m.spaces_share()} · {share}"
				onclick={onEdit}>{@render shareLabel()}</button
			>
		{:else}
			<span class={shareClass} title={m.spaces_share()}>{@render shareLabel()}</span>
		{/if}
	{/if}

	{#if busy}
		<Spinner tone="primary" class="shrink-0" />
	{/if}

	{#if editable || !first || !last}
		<DropdownMenu.Root>
			<DropdownMenu.Trigger>
				{#snippet child({ props })}
					<Button
						{...props}
						variant="ghost"
						size="icon"
						class="size-8 shrink-0 mobile-layout:size-10"
						disabled={busy}
						aria-label={m.home_group_options({ name: group.name })}
					>
						<EllipsisIcon class="size-4" />
					</Button>
				{/snippet}
			</DropdownMenu.Trigger>
			<DropdownMenu.Content align="start">
				{#if editable}
					<DropdownMenu.Item onclick={onEdit}><EditIcon class="size-4" />{m.edit_group()}</DropdownMenu.Item>
				{/if}
				<DropdownMenu.Item disabled={first} onclick={() => onMove(-1)}>
					<ArrowUpIcon class="size-4" />{m.home_move_group_up()}
				</DropdownMenu.Item>
				<DropdownMenu.Item disabled={last} onclick={() => onMove(1)}>
					<ArrowDownIcon class="size-4" />{m.home_move_group_down()}
				</DropdownMenu.Item>
				{#if editable && group.id !== DEFAULT_SECTION_ID}
					<DropdownMenu.Separator />
					<DropdownMenu.Item variant="destructive" onclick={onRemove}>
						<TrashIcon class="size-4" />{m.home_delete_group()}
					</DropdownMenu.Item>
				{/if}
			</DropdownMenu.Content>
		</DropdownMenu.Root>
	{/if}
</div>

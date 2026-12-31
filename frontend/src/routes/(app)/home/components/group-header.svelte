<script lang="ts">
	import { cpu, memory } from '#lib/components/hosting/amounts.js';
	import { Button } from '#lib/components/ui/button/index.js';
	import * as DropdownMenu from '#lib/components/ui/dropdown-menu/index.js';
	import { Spinner } from '#lib/components/ui/spinner/index.js';
	import {
		ArrowDownIcon,
		ArrowUpIcon,
		BackupIcon,
		ClockIcon,
		EditIcon,
		EllipsisIcon,
		MemoryStickIcon,
		TrashIcon
	} from '#lib/icons/index.js';
	import { m } from '#lib/paraglide/messages.js';
	import { formatElapsedTime } from '#lib/utils/formatting.js';
	import { DEFAULT_SECTION_ID, type HomeGroup } from '#lib/utils/home-board.svelte.js';

	let {
		group,
		first,
		last,
		busy,
		editable,
		backupsHref,
		onToggle,
		onEdit,
		onTrial,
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
		/** Where its apps are backed up together, for a group with several of them. */
		backupsHref?: string;
		onToggle: () => void;
		onEdit: () => void;
		/** Opens what can be done of a group that stops by itself. */
		onTrial: () => void;
		onMove: (step: -1 | 1) => void;
		onRemove: () => void;
	} = $props();

	// For someone who cannot change it, the group only arranges their page: it may show other apps than those it limits.
	const share = $derived(
		editable && group.space?.cpuNano
			? m.spaces_app_part({ memory: memory(group.space.memoryBytes), cpu: cpu(group.space.cpuNano) })
			: undefined
	);
	const trial = $derived.by(() => {
		if (!editable || !group.space?.trialEndsAt) return undefined;
		if (group.space.trialEndedAt) return m.trial_ended();
		return m.trial_left({ time: formatElapsedTime(group.space.trialEndsAt) });
	});
</script>

<div class="flex min-w-0 items-center gap-1.5 {trial ? 'mobile-layout:flex-wrap' : ''}">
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

	{#if share || trial}
		<!-- On a phone, the two of them go under the name. -->
		<div class="flex min-w-0 items-center gap-1.5 {trial ? 'mobile-layout:order-last mobile-layout:w-full' : ''}">
			{#if share}
				<button
					type="button"
					class="inline-flex min-w-0 items-center gap-1 rounded-full bg-primary/12 px-2.5 py-1 text-xs font-medium text-primary-text transition-colors hover:bg-primary/20"
					title={m.spaces_share()}
					aria-label="{m.spaces_share()} · {share}"
					onclick={onEdit}
				>
					<MemoryStickIcon class="size-3.5 shrink-0" aria-hidden="true" />
					<span class="truncate tabular-nums">{share}</span>
				</button>
			{/if}

			{#if trial}
				<button
					type="button"
					class="inline-flex min-w-0 items-center gap-1 rounded-full bg-warning/12 px-2.5 py-1 text-xs font-medium transition-colors hover:bg-warning/20"
					onclick={onTrial}
				>
					<ClockIcon class="size-3.5 shrink-0 text-warning" aria-hidden="true" />
					<span class="truncate">{trial}</span>
				</button>
			{/if}
		</div>
	{/if}

	{#if busy}
		<Spinner tone="primary" class="shrink-0" />
	{/if}

	{#if editable || backupsHref || !first || !last}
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
				{#if backupsHref}
					<DropdownMenu.Item>
						{#snippet child({ props })}
							<a {...props} href={backupsHref}><BackupIcon class="size-4" />{m.backups()}</a>
						{/snippet}
					</DropdownMenu.Item>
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

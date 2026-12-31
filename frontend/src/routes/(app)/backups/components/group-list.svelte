<script lang="ts">
	import AppIcon from '#lib/components/app-icon.svelte';
	import { Spinner } from '#lib/components/ui/spinner/index.js';
	import { ArrowRightIcon } from '#lib/icons/index.js';
	import { m } from '#lib/paraglide/messages.js';
	import { isWorking } from '#lib/utils/app-backups.js';

	import type { GroupMember } from './group-sheet.svelte';

	let {
		groups,
		onOpen
	}: {
		groups: { id: string; name: string; members: GroupMember[] }[];
		onOpen: (id: string) => void;
	} = $props();
</script>

<section class="grid gap-3" aria-labelledby="group-backups">
	<div class="px-1">
		<h2 id="group-backups" class="font-semibold">{m.group_backups_title()}</h2>
		<p class="text-sm text-muted-foreground">{m.group_backups_text()}</p>
	</div>
	<ul
		class="divide-y overflow-hidden rounded-2xl border bg-card mobile-layout:rounded-3xl mobile-layout:border-0 mobile-layout:bg-(--m3-surface-container)"
	>
		{#each groups as group (group.id)}
			<li>
				<button
					type="button"
					class="flex w-full items-center gap-3 px-4 py-3 text-left transition-colors outline-none hover:bg-accent/40 focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-inset"
					onclick={() => onOpen(group.id)}
				>
					<span class="grid size-10 shrink-0 grid-cols-2 place-content-center gap-1 rounded-xl bg-muted p-1" aria-hidden="true">
						{#each group.members.slice(0, 4) as { app, face } (app.projectId)}
							<AppIcon name={face.name} icon={face.icon} class="size-3.5 rounded-sm text-4xs" />
						{/each}
					</span>
					<span class="grid min-w-0 flex-1 gap-0.5">
						<span class="truncate font-medium">{group.name}</span>
						<span class="truncate text-sm text-muted-foreground">{group.members.map(({ face }) => face.name).join(', ')}</span>
					</span>
					{#if group.members.some(({ app }) => isWorking(app))}<Spinner tone="primary" class="size-4 shrink-0" />{/if}
					<ArrowRightIcon class="size-4 shrink-0 text-muted-foreground" />
				</button>
			</li>
		{/each}
	</ul>
</section>

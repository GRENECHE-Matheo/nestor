<script lang="ts">
	import { BugIcon, RocketIcon, StarsIcon } from '#lib/icons/index.js';
	import { m } from '#lib/paraglide/messages.js';
	import type { ReleaseNoteItem } from '#lib/types/version.js';

	let { items }: { items: ReleaseNoteItem[] } = $props();

	const KINDS = [
		{ kind: 'new', label: m.release_kind_new, icon: StarsIcon, tone: 'bg-primary/15 text-primary' },
		{ kind: 'improved', label: m.release_kind_improved, icon: RocketIcon, tone: 'bg-info/15 text-info' },
		{ kind: 'fixed', label: m.release_kind_fixed, icon: BugIcon, tone: 'bg-warning/15 text-warning' }
	] as const;

	const groups = $derived(
		KINDS.map((entry) => ({ ...entry, items: items.filter((item) => item.kind === entry.kind) })).filter(
			(group) => group.items.length > 0
		)
	);
</script>

{#if groups.length === 0}
	<p class="text-sm text-muted-foreground">{m.release_no_details()}</p>
{:else}
	<div class="flex flex-col gap-5">
		{#each groups as group (group.kind)}
			{@const Icon = group.icon}
			<section class="flex flex-col gap-2">
				<h4 class="flex items-center gap-2 text-sm font-semibold">
					<span class="flex size-7 items-center justify-center rounded-lg {group.tone}">
						<Icon class="size-4" />
					</span>
					{group.label()}
				</h4>
				<ul class="flex flex-col gap-2 pl-9">
					{#each group.items as item, index (index)}
						<li class="list-disc text-sm leading-relaxed text-foreground/90 marker:text-muted-foreground">{item.text}</li>
					{/each}
				</ul>
			</section>
		{/each}
	</div>
{/if}

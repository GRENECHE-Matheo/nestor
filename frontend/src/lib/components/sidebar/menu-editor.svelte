<script lang="ts">
	import { flip } from 'svelte/animate';

	import { Button } from '#lib/components/ui/button/index.js';
	import * as ResponsiveDialog from '#lib/components/ui/responsive-dialog/index.js';
	import { arrangeMainItems, filterByModules, flattenItems, type NavigationItem } from '#lib/config/navigation-config.js';
	import { AddIcon, CloseIcon, GripIcon, ResetIcon } from '#lib/icons/index.js';
	import { m } from '#lib/paraglide/messages.js';
	import { interfaceMode } from '#lib/utils/interface-mode.svelte.js';
	import { SortableList } from '#lib/utils/sortable.svelte.js';
	import { saveUserPreferences } from '#lib/utils/user-preferences.js';

	// Arranges « Mon serveur »: its pages, their order, and pages of the other sections pinned there. Each change is saved
	// at once, so the menu behind follows.
	let {
		mainItems,
		sections
	}: {
		/** The usual « Mon serveur » entries the user may see. */
		mainItems: NavigationItem[];
		/** The other sections, with the pages the user may see. */
		sections: { label: string; items: NavigationItem[] }[];
	} = $props();

	const usual = $derived(filterByModules(mainItems, interfaceMode.disabledModules));
	const others = $derived(sections.flatMap((section) => section.items));
	const shown = $derived(arrangeMainItems(usual, others, interfaceMode.menuLayout));
	const shownUrls = $derived(new Set(shown.map((item) => item.url)));
	const addable = $derived(
		[
			{ label: m.sidebar_main(), items: usual },
			...sections.map((section) => ({ label: section.label, items: flattenItems(section.items) }))
		]
			.map((section) => ({ ...section, items: section.items.filter((item) => !shownUrls.has(item.url)) }))
			.filter((section) => section.items.length > 0)
	);

	function save(order: string[]) {
		// The usual entries left out are the removed ones; a module added later still shows up.
		const hidden = usual.map((item) => item.url).filter((url) => !order.includes(url));
		void saveUserPreferences({ menuLayout: { order, hidden } });
	}

	// Pages are moved by dragging their handle; the order is saved when the page is dropped.
	const sortable = new SortableList(() => shown.map((item) => item.url), save);
	const byUrl = $derived(new Map(shown.map((item) => [item.url as string, item])));
	const ordered = $derived(sortable.order.flatMap((url) => byUrl.get(url) ?? []));
	let list = $state<HTMLUListElement | null>(null);

	const remove = (url: string) => save(shown.map((item) => item.url).filter((entry) => entry !== url));
	const add = (url: string) => save([...shown.map((item) => item.url), url]);
	const reset = () => void saveUserPreferences({ menuLayout: { order: [], hidden: [] } });
</script>

{#snippet icon(item: NavigationItem)}
	{@const Icon = item.icon}
	<span class="flex size-8 shrink-0 items-center justify-center rounded-lg bg-primary/10 text-primary"
		><Icon class="size-4" /></span
	>
{/snippet}

<ResponsiveDialog.Root
	bind:open={interfaceMode.menuEditor}
	title={m.menu_customize_title()}
	description={m.menu_customize_text()}
	contentClass="sm:max-w-lg"
>
	<div class="flex flex-col gap-6 py-4">
		<section class="flex flex-col gap-2">
			<h3 class="text-xs font-semibold tracking-widest text-muted-foreground uppercase">{m.sidebar_main()}</h3>
			<ul class="flex flex-col gap-1" bind:this={list}>
				{#each ordered as item (item.url)}
					<li
						data-sort-id={item.url}
						animate:flip={{ duration: 150 }}
						class="flex items-center gap-3 rounded-xl border bg-background px-2 py-1.5 {sortable.dragging === item.url
							? 'border-primary shadow-lg'
							: ''}"
					>
						<button
							type="button"
							class="flex size-8 shrink-0 cursor-grab touch-none items-center justify-center rounded-lg text-muted-foreground hover:bg-muted hover:text-foreground active:cursor-grabbing"
							title={m.menu_drag()}
							aria-label={m.menu_drag_label({ page: item.title })}
							onpointerdown={(event) => sortable.start(event, item.url, list)}
							onkeydown={(event) => sortable.key(event, item.url)}
						>
							<GripIcon class="size-4" />
						</button>
						{@render icon(item)}
						<span class="min-w-0 flex-1 truncate text-sm font-medium select-none">{item.title}</span>
						<Button
							variant="ghost"
							size="icon"
							class="size-8"
							title={m.menu_remove({ page: item.title })}
							aria-label={m.menu_remove({ page: item.title })}
							disabled={shown.length === 1}
							onclick={() => remove(item.url)}
						>
							<CloseIcon class="size-4" />
						</Button>
					</li>
				{/each}
			</ul>
		</section>

		{#if addable.length > 0}
			<section class="flex flex-col gap-3">
				<h3 class="text-xs font-semibold tracking-widest text-muted-foreground uppercase">{m.menu_add_title()}</h3>
				{#each addable as section (section.label)}
					<div class="flex flex-col gap-1">
						<p class="text-xs text-muted-foreground">{section.label}</p>
						<ul class="flex flex-col gap-1">
							{#each section.items as item (item.url)}
								<li class="flex items-center gap-3 rounded-xl px-2 py-1.5 hover:bg-muted/40">
									{@render icon(item)}
									<span class="min-w-0 flex-1 truncate text-sm">{item.title}</span>
									<Button variant="outline" size="sm" onclick={() => add(item.url)}>
										<AddIcon class="size-4" />{m.menu_add()}
									</Button>
								</li>
							{/each}
						</ul>
					</div>
				{/each}
			</section>
		{/if}
	</div>

	{#snippet footer()}
		<div class="flex justify-between gap-2">
			<Button variant="ghost" onclick={reset}><ResetIcon class="size-4" />{m.menu_reset()}</Button>
			<Button onclick={() => (interfaceMode.menuEditor = false)}>{m.menu_done()}</Button>
		</div>
	{/snippet}
</ResponsiveDialog.Root>

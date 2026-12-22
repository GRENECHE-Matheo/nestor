<script lang="ts">
	import { goto } from '$app/navigation';
	import { resolve } from '$app/paths';

	import RowActionsMenu from '#lib/components/arcane-table/row-actions-menu.svelte';
	import IconImage from '#lib/components/icon-image.svelte';
	import IfPermitted from '#lib/components/if-permitted.svelte';
	import { Badge } from '#lib/components/ui/badge/index.js';
	import { Button } from '#lib/components/ui/button/index.js';
	import * as DropdownMenu from '#lib/components/ui/dropdown-menu/index.js';
	import { Spinner } from '#lib/components/ui/spinner/index.js';
	import {
		AddIcon,
		InspectIcon,
		FolderOpenIcon,
		GlobeIcon,
		TrashIcon,
		DownloadIcon,
		MoveToFolderIcon
	} from '#lib/icons/index.js';
	import { m } from '#lib/paraglide/messages.js';
	import type { Template } from '#lib/types/template.js';
	import { hasShownPermission } from '#lib/utils/environments.js';
	import { interfaceMode } from '#lib/utils/interface-mode.svelte.js';

	let {
		template,
		downloading = false,
		deleting = false,
		onDownload,
		onDelete,
		onInstall
	}: {
		template: Template;
		downloading?: boolean;
		deleting?: boolean;
		onDownload: (template: Template) => void;
		onDelete: (template: Template) => void;
		/** « Ajouter »: Nestor installs the app in one click. */
		onInstall?: (template: Template) => void;
	} = $props();

	const MAX_TAGS = 4;

	const canCreateTemplate = $derived(hasShownPermission('templates:create'));
	const canDeleteTemplate = $derived(hasShownPermission('templates:delete'));
	const canInstall = $derived(!!onInstall && hasShownPermission('projects:create'));
	const registryName = $derived(
		template.registry?.name ?? (template.isRemote ? m.templates_unknown_registry() : m.templates_local_templates())
	);
	const tags = $derived(template.metadata?.tags ?? []);
	// The simple interface keeps a card to one gesture: a click adds the app, with no catalogue or file details.
	const simple = $derived(interfaceMode.simple && canInstall);
</script>

<div
	class="group relative flex h-full flex-col gap-3 rounded-xl border border-border/70 bg-card/10 p-4 transition-colors hover:bg-muted/40"
>
	<div class="flex items-start gap-3">
		<IconImage
			src={template.metadata?.iconUrl}
			alt={template.name}
			fallback={template.isRemote ? GlobeIcon : FolderOpenIcon}
			class="size-5"
			containerClass="size-9"
		/>
		<div class="min-w-0 flex-1">
			{#if simple}
				<button
					type="button"
					onclick={() => onInstall?.(template)}
					class="block w-full cursor-pointer truncate text-left font-medium after:absolute after:inset-0 hover:underline"
				>
					{template.name}
				</button>
			{:else}
				<a
					href={resolve('/(app)/projects/templates/[id]', { id: template.id })}
					class="block truncate font-medium after:absolute after:inset-0 hover:underline"
				>
					{template.name}
				</a>
				<p class="truncate text-xs text-muted-foreground">
					{template.isRemote ? m.templates_remote() : m.local()} · {registryName}
				</p>
			{/if}
		</div>
		<div class="relative z-10 -mt-1 -mr-1 shrink-0" hidden={simple}>
			<RowActionsMenu name={template.name}>
				<DropdownMenu.Item onclick={() => goto(resolve('/(app)/projects/templates/[id]', { id: template.id }))}>
					<InspectIcon class="size-4" />
					{m.common_view_details()}
				</DropdownMenu.Item>

				<IfPermitted perm="projects:create">
					<DropdownMenu.Item onclick={() => goto(resolve(`/(app)/projects/new?templateId=${encodeURIComponent(template.id)}`))}>
						<MoveToFolderIcon class="size-4" />
						{m.compose_create_project()}
					</DropdownMenu.Item>
				</IfPermitted>

				{#if (template.isRemote && canCreateTemplate) || (!template.isRemote && canDeleteTemplate)}
					<DropdownMenu.Separator />
				{/if}

				{#if template.isRemote && canCreateTemplate}
					<DropdownMenu.Item onclick={() => onDownload(template)} disabled={downloading}>
						{#if downloading}
							<Spinner class="size-4" />
						{:else}
							<DownloadIcon class="size-4" />
						{/if}
						{m.templates_download()}
					</DropdownMenu.Item>
				{:else if !template.isRemote && canDeleteTemplate}
					<DropdownMenu.Item variant="destructive" onclick={() => onDelete(template)} disabled={deleting}>
						{#if deleting}
							<Spinner class="size-4" />
						{:else}
							<TrashIcon class="size-4" />
						{/if}
						{m.templates_delete_template()}
					</DropdownMenu.Item>
				{/if}
			</RowActionsMenu>
		</div>
	</div>

	{#if template.description}
		<p class="line-clamp-3 text-sm text-muted-foreground">{template.description}</p>
	{:else}
		<p class="text-sm text-muted-foreground italic">{m.common_no_description()}</p>
	{/if}

	{#if tags.length > 0 || canInstall}
		<div class="mt-auto flex items-end justify-between gap-2">
			<div class="flex flex-wrap gap-1">
				{#each simple ? [] : tags.slice(0, MAX_TAGS) as tag (tag)}
					<Badge variant="outline">{tag}</Badge>
				{/each}
				{#if !simple && tags.length > MAX_TAGS}
					<Badge variant="outline">+{tags.length - MAX_TAGS}</Badge>
				{/if}
			</div>
			{#if canInstall}
				<!-- Above the link that covers the card. -->
				<div class="relative z-10 shrink-0">
					<Button size="sm" onclick={() => onInstall?.(template)}>
						<AddIcon class="size-4" />{m.install_button()}
					</Button>
				</div>
			{/if}
		</div>
	{/if}
</div>

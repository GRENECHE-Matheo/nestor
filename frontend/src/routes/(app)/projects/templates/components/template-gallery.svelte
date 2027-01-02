<script lang="ts">
	import { resolve } from '$app/paths';
	import { createQuery, useQueryClient } from '@tanstack/svelte-query';
	import { untrack } from 'svelte';
	import { toast } from 'svelte-sonner';

	import ArcaneTablePagination from '#lib/components/arcane-table/arcane-table-pagination.svelte';
	import { templateTypeFilters } from '#lib/components/arcane-table/data.js';
	import { openConfirmDialog } from '#lib/components/confirm-dialog/index.js';
	import AppChange from '#lib/components/install/app-change.svelte';
	import InstallDialog from '#lib/components/install/install-dialog.svelte';
	import InstallNews from '#lib/components/install/install-news.svelte';
	import { catalogueSource } from '#lib/components/install/install.js';
	import RepositoryInstall from '#lib/components/repository/repository-install.svelte';
	import SiteDrop from '#lib/components/site/site-drop.svelte';
	import { canShowSites } from '#lib/components/site/site.js';
	import EmptyState from '#lib/components/states/empty-state.svelte';
	import { Button } from '#lib/components/ui/button/index.js';
	import * as InputGroup from '#lib/components/ui/input-group/index.js';
	import * as Select from '#lib/components/ui/select/index.js';
	import { BackupIcon, GithubIcon, GlobeIcon, SearchIcon, TemplateIcon, TrashIcon } from '#lib/icons/index.js';
	import { m } from '#lib/paraglide/messages.js';
	import { appReferencesQuery } from '#lib/query/projects.js';
	import { queryKeys } from '#lib/query/query-keys.js';
	import { templateService } from '#lib/services/template-service.js';
	import { LOCAL_DOCKER_ENVIRONMENT_ID } from '#lib/stores/environment.store.svelte.js';
	import userStore from '#lib/stores/user-store.svelte.js';
	import type { Paginated } from '#lib/types/base.js';
	import type { AppReference } from '#lib/types/install.js';
	import type { Template } from '#lib/types/template.js';
	import type { SearchPaginationSortRequest } from '#lib/types/ui/pagination.js';
	import { handleApiResultWithCallbacks } from '#lib/utils/api.js';
	import { hasShownPermission } from '#lib/utils/environments.js';
	import { tryCatch } from '#lib/utils/try-catch.js';
	import { tablePreferencesState } from '#lib/utils/user-preferences.js';
	import { debounced } from '#lib/utils/ws.js';

	import TemplateCard from './template-card.svelte';
	import TemplatePreview from './template-preview.svelte';

	let {
		templates,
		requestOptions = $bindable()
	}: {
		templates: Paginated<Template>;
		requestOptions: SearchPaginationSortRequest;
	} = $props();

	const queryClient = useQueryClient();

	let deletingId = $state<string | null>(null);
	let downloadingId = $state<string | null>(null);
	let searchValue = $state(untrack(() => requestOptions.search ?? ''));
	let typeFilter = $state(untrack(() => (requestOptions.filters?.['type'] as string) ?? 'all'));

	const currentPage = $derived(templates.pagination?.currentPage ?? requestOptions.pagination?.page ?? 1);
	const totalPages = $derived(templates.pagination?.totalPages ?? 1);
	const totalItems = $derived(templates.pagination?.totalItems ?? 0);
	const pageSize = $derived(requestOptions.pagination?.limit ?? templates.pagination?.itemsPerPage ?? 20);
	const hasActiveQuery = $derived(!!requestOptions.search || requestOptions.filters?.['type'] !== undefined);
	const canCreateTemplate = $derived(hasShownPermission('templates:create'));

	const typeFilterLabel = $derived(templateTypeFilters.find((f) => f.value === typeFilter)?.label ?? m.common_all());

	const prefs = tablePreferencesState('arcane-template-gallery', {
		hiddenColumns: [],
		filters: {},
		search: '',
		limit: untrack(() => pageSize)
	});

	function applySearch(value: string) {
		const search = value.trim();
		requestOptions = {
			...requestOptions,
			search: search || undefined,
			pagination: { page: 1, limit: pageSize }
		};
		prefs.current = { ...prefs.current, search };
	}

	const debouncedSearch = debounced(applySearch, 300);

	function applyTypeFilter(value: string) {
		typeFilter = value;
		const filters = { ...requestOptions.filters };
		if (value === 'all') {
			delete filters['type'];
		} else {
			filters['type'] = value;
		}
		requestOptions = {
			...requestOptions,
			filters,
			pagination: { page: 1, limit: pageSize }
		};
		prefs.current = { ...prefs.current, filters: value === 'all' ? {} : { type: value } };
	}

	function setPage(page: number) {
		if (page < 1) page = 1;
		if (totalPages > 0 && page > totalPages) page = totalPages;
		requestOptions = { ...requestOptions, pagination: { page, limit: pageSize } };
	}

	async function handleDeleteTemplate(template: Template) {
		openConfirmDialog({
			title: m.common_delete_title({ resource: m.resource_template() }),
			message: m.common_delete_confirm({ resource: `${m.resource_template()} "${template.name}"` }),
			confirm: {
				label: m.templates_delete_template(),
				destructive: true,
				action: async () => {
					deletingId = template.id;

					const result = await tryCatch(templateService.deleteTemplate(template.id));
					await handleApiResultWithCallbacks({
						result,
						message: m.common_delete_failed({ resource: `${m.resource_template()} "${template.name}"` }),
						setLoadingState: (value) => (value ? null : (deletingId = null)),
						onSuccess: async () => {
							toast.success(m.common_delete_success({ resource: `${m.resource_template()} "${template.name}"` }));
							await queryClient.invalidateQueries({ queryKey: queryKeys.templates.all });
							deletingId = null;
						}
					});
				}
			}
		});
	}

	async function handleDownloadTemplate(template: Template) {
		downloadingId = template.id;

		const result = await tryCatch(templateService.download(template.id));
		await handleApiResultWithCallbacks({
			result,
			message: m.templates_download_failed(),
			setLoadingState: (value) => (value ? null : (downloadingId = null)),
			onSuccess: async () => {
				toast.success(m.templates_downloaded_success({ name: template.name }));
				await queryClient.invalidateQueries({ queryKey: queryKeys.templates.all });
				downloadingId = null;
			}
		});
	}

	const refs = createQuery(() => appReferencesQuery(LOCAL_DOCKER_ENVIRONMENT_ID));
	const saved = $derived((refs.data ?? []).filter((project) => project.isArchived));
	const installed = $derived(
		(refs.data ?? []).filter((p) => !p.isArchived && !['nestor', 'nestor-packs'].includes(p.composeProjectName || p.name))
	);
	let selected = $state<AppReference>();
	let changeOpen = $state(false);
	function review(app: AppReference) {
		selected = app;
		changeOpen = true;
	}

	// The app whose window is open: what it does first, then its installation.
	let chosen = $state<Template | null>(null);
	let adding = $state(false);
	let installOpen = $state(false);
	function openApp(template: Template, add: boolean) {
		chosen = template;
		adding = add;
		installOpen = true;
	}
	let repositoryOpen = $state(false);
	let siteOpen = $state(false);
	const canInstall = $derived(hasShownPermission('projects:create'));
</script>

<div class="space-y-4">
	<InstallNews />
	{#if userStore.current?.isGlobalAdmin && refs.isError}
		<div
			role="alert"
			class="flex flex-wrap items-center justify-between gap-2 rounded-2xl border border-warning/40 bg-card p-3 text-sm"
		>
			<p>{m.installed_list_unavailable()}</p>
			<Button size="sm" variant="outline" onclick={() => void refs.refetch()}>{m.common_retry()}</Button>
		</div>
	{:else if userStore.current?.isGlobalAdmin && installed.length}
		<details class="rounded-2xl border bg-card px-4 py-3">
			<summary class="cursor-pointer text-sm font-medium">{m.installed_list({ count: installed.length })}</summary>
			<p class="mt-1 mb-2 text-xs text-muted-foreground">{m.installed_list_hint()}</p>
			<div class="max-h-72 divide-y overflow-y-auto">
				{#each installed as app (app.id)}
					<div class="flex min-w-0 flex-wrap items-center gap-2 py-2">
						<span class="mr-auto min-w-0 text-sm font-medium break-all">{app.name}</span>
						<div class="flex flex-wrap gap-2">
							<Button
								size="sm"
								variant="outline"
								href={resolve(`/(app)/projects/[projectId]?env=${LOCAL_DOCKER_ENVIRONMENT_ID}&tab=compose`, {
									projectId: app.id
								})}>{m.installation_settings()}</Button
							>
							<Button size="sm" variant="ghost" onclick={() => review(app)}
								><TrashIcon class="size-4 text-destructive" />{m.uninstall()}</Button
							>
						</div>
					</div>
				{/each}
			</div>
		</details>
	{/if}
	{#if userStore.current?.isGlobalAdmin && saved.length}
		<section class="grid gap-3 rounded-2xl border bg-card p-4">
			<div class="flex items-center gap-3">
				<BackupIcon class="size-5 shrink-0 text-primary" />
				<div class="grid gap-1">
					<h2 class="text-sm font-semibold">{m.reinstall_saved()}</h2>
					<p class="text-xs text-muted-foreground">{m.saved_apps_hint()}</p>
				</div>
			</div>
			<div class="flex flex-wrap gap-2">
				{#each saved as app (app.id)}
					<Button variant="outline" class="max-w-full" onclick={() => review(app)}
						><span class="truncate">{app.name}</span></Button
					>
				{/each}
			</div>
		</section>
	{/if}
	<div class="flex flex-wrap items-center gap-2">
		<InputGroup.Root class="min-w-0 flex-1 md:w-64 md:flex-none">
			<InputGroup.Addon>
				<SearchIcon aria-hidden="true" />
			</InputGroup.Addon>
			<InputGroup.Input
				placeholder={m.templates_search_placeholder()}
				bind:value={searchValue}
				oninput={(e) => debouncedSearch(e.currentTarget.value)}
				onchange={(e) => applySearch(e.currentTarget.value)}
				onkeydown={(e) => {
					if (e.key === 'Enter') applySearch((e.currentTarget as HTMLInputElement).value);
				}}
			/>
		</InputGroup.Root>

		<Select.Root allowDeselect={false} type="single" value={typeFilter} onValueChange={applyTypeFilter}>
			<Select.Trigger class="h-9 w-35">
				{typeFilterLabel}
			</Select.Trigger>
			<Select.Content>
				<Select.Item value="all">{m.common_all()}</Select.Item>
				{#each templateTypeFilters as option (String(option.value))}
					<Select.Item value={String(option.value)}>{option.label}</Select.Item>
				{/each}
			</Select.Content>
		</Select.Root>
		<div class="flex flex-wrap gap-2 max-sm:w-full max-sm:flex-col sm:ml-auto">
			{#if canShowSites()}
				<Button variant="outline" onclick={() => (siteOpen = true)}>
					<GlobeIcon class="size-4" />{m.site_put_online()}
				</Button>
			{/if}
			{#if canInstall}
				<Button variant="outline" onclick={() => (repositoryOpen = true)}>
					<GithubIcon class="size-4" />{m.repository_install()}
				</Button>
			{/if}
		</div>
	</div>

	{#if templates.data.length > 0}
		<div class="grid grid-cols-1 gap-3 sm:grid-cols-2 xl:grid-cols-3 2xl:grid-cols-4">
			{#each templates.data as template (template.id)}
				<TemplateCard
					{template}
					downloading={downloadingId === template.id}
					deleting={deletingId === template.id}
					onDownload={handleDownloadTemplate}
					onDelete={handleDeleteTemplate}
					onPreview={(template) => openApp(template, false)}
					onInstall={(template) => openApp(template, true)}
				/>
			{/each}
		</div>

		<div class="flex justify-end">
			<ArcaneTablePagination
				shown={templates.data.length}
				{currentPage}
				{totalPages}
				{totalItems}
				{pageSize}
				canPrev={currentPage > 1}
				canNext={currentPage < totalPages}
				{setPage}
			/>
		</div>
	{:else if hasActiveQuery}
		<EmptyState icon={SearchIcon} title={m.common_no_results_found()} description={m.common_no_results_hint()} />
	{:else}
		<EmptyState
			icon={TemplateIcon}
			title={m.templates_no_templates()}
			actionLabel={canCreateTemplate ? m.templates_create_template() : undefined}
			actionHref={canCreateTemplate ? '/projects/templates/create' : undefined}
		/>
	{/if}
</div>

{#if chosen && installOpen}
	{@const template = chosen}
	<InstallDialog
		source={adding ? catalogueSource(template) : undefined}
		title={template.name}
		bind:open={installOpen}
		onRestore={review}
	>
		{#snippet choose()}
			<TemplatePreview
				{template}
				onInstall={canInstall ? () => (adding = true) : undefined}
				onClose={() => (installOpen = false)}
			/>
		{/snippet}
	</InstallDialog>
{/if}
<SiteDrop bind:open={siteOpen} />
{#if repositoryOpen}
	<RepositoryInstall bind:open={repositoryOpen} onRestore={review} />
{/if}
{#if selected && changeOpen}
	<AppChange app={selected} bind:open={changeOpen} onDone={() => (selected = undefined)} />
{/if}

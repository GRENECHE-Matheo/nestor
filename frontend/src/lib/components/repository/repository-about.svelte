<script lang="ts">
	import { Label } from '#lib/components/ui/label/index.js';
	import { m } from '#lib/paraglide/messages.js';
	import type { RepositorySource } from '#lib/types/install.js';
	import { interfaceMode } from '#lib/utils/interface-mode.svelte.js';
	import { toSafeHref } from '#lib/utils/navigation.js';

	import RepositoryRisks from './repository-risks.svelte';
	import { shownAddress, versionName } from './repository.js';

	let {
		repository,
		disabled = false,
		onFile
	}: { repository: RepositorySource; disabled?: boolean; onFile?: (file: string) => Promise<unknown> } = $props();

	async function pick(select: HTMLSelectElement) {
		await onFile?.(select.value);
		// The app keeps its former file when the other cannot be used.
		select.value = repository.file ?? '';
	}

	const href = $derived(repository.page ? toSafeHref(repository.page) : undefined);
</script>

<section class="grid min-w-0 gap-3 rounded-xl border bg-card p-3 text-sm">
	<div class="grid min-w-0 gap-1">
		{#if href}
			<a {href} target="_blank" rel="external noopener noreferrer" class="font-medium wrap-anywhere text-primary hover:underline">
				{shownAddress(repository)}
			</a>
		{:else}
			<p class="font-medium wrap-anywhere">{shownAddress(repository)}</p>
		{/if}
		<p class="text-xs wrap-anywhere text-muted-foreground">{versionName(repository.commit)}</p>
	</div>
	<p>{m.repository_unchecked()}</p>
	{#if onFile && repository.files.length > 1}
		<div class="grid gap-1.5">
			<Label for="repository-file">{m.repository_file()}</Label>
			<select
				id="repository-file"
				value={repository.file}
				{disabled}
				onchange={(event) => pick(event.currentTarget)}
				class="h-10 w-full min-w-0 rounded-md border border-input bg-background/60 px-3 text-sm shadow-xs outline-none focus-visible:ring-2 focus-visible:ring-ring"
			>
				{#each repository.files as file (file)}<option value={file}>{file}</option>{/each}
			</select>
			<p class="text-xs text-muted-foreground">{m.repository_file_hint()}</p>
		</div>
	{:else if repository.file && !interfaceMode.simple}
		<p class="text-xs text-muted-foreground">{m.repository_file()} <span class="font-mono">{repository.file}</span></p>
	{/if}
</section>
<RepositoryRisks risks={repository.risks} title={m.repository_risks()} />

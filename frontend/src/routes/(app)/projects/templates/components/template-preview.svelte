<script lang="ts">
	import { resolve } from '$app/paths';

	import IconImage from '#lib/components/icon-image.svelte';
	import Nestor from '#lib/components/nestor/nestor.svelte';
	import { Button } from '#lib/components/ui/button/index.js';
	import { AddIcon, ExternalLinkIcon, FolderOpenIcon, GlobeIcon } from '#lib/icons/index.js';
	import { m } from '#lib/paraglide/messages.js';
	import type { Template } from '#lib/types/template.js';
	import { interfaceMode } from '#lib/utils/interface-mode.svelte.js';
	import { toSafeHref } from '#lib/utils/navigation.js';
	import { templateAbout } from '#lib/utils/template-about.js';

	let {
		template,
		onInstall,
		onClose
	}: {
		template: Template;
		/** Missing for a person who may not add apps. */
		onInstall?: () => void;
		onClose: () => void;
	} = $props();

	const about = $derived(templateAbout(template));
	const website = $derived(template.metadata?.website);
	const link = $derived(website ?? (interfaceMode.simple ? undefined : template.metadata?.documentationUrl));
</script>

<div class="grid gap-5">
	<div class="flex items-start gap-4">
		<IconImage
			src={template.metadata?.iconUrl}
			alt=""
			fallback={template.isRemote ? GlobeIcon : FolderOpenIcon}
			class="size-10"
			containerClass="size-16 shrink-0 rounded-2xl"
		/>
		<div class="grid min-w-0 justify-items-start gap-2">
			<p class="text-base text-pretty">{about || m.common_no_description()}</p>
			{#if link}
				<a
					href={toSafeHref(link)}
					target="_blank"
					rel="external noopener noreferrer"
					class="inline-flex items-center gap-1.5 text-sm font-medium text-primary hover:underline"
				>
					<ExternalLinkIcon class="size-4" />{website ? m.official_website() : m.common_documentation()}
				</a>
			{/if}
		</div>
	</div>
	{#if onInstall}
		<div class="flex items-center gap-3 rounded-2xl border border-primary/30 bg-primary/5 p-3">
			<Nestor pose="idle" size={64} class="shrink-0" />
			<p class="text-sm">{m.app_preview_hint()}</p>
		</div>
	{/if}
	<div class="flex flex-wrap items-center justify-end gap-2">
		{#if !interfaceMode.simple}
			<Button variant="link" size="inline" class="mr-auto" href={resolve('/(app)/projects/templates/[id]', { id: template.id })}>
				{m.common_view_details()}
			</Button>
		{/if}
		<Button variant="ghost" onclick={onClose}>{m.common_close()}</Button>
		{#if onInstall}
			<Button onclick={onInstall}><AddIcon class="size-4" />{m.install_button()}</Button>
		{/if}
	</div>
</div>

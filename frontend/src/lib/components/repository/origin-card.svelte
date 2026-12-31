<script lang="ts">
	import { createQuery, useQueryClient } from '@tanstack/svelte-query';
	import { toast } from 'svelte-sonner';

	import { Button } from '#lib/components/ui/button/index.js';
	import { Spinner } from '#lib/components/ui/spinner/index.js';
	import { GithubIcon, GitBranchIcon } from '#lib/icons/index.js';
	import { m } from '#lib/paraglide/messages.js';
	import { installService } from '#lib/services/install-service.js';
	import { extractApiErrorMessage } from '#lib/utils/api.js';
	import { toSafeHref } from '#lib/utils/navigation.js';

	import { canChangeVersion, originQuery, repositoryHost, shownAddress, versionName } from './repository.js';

	let {
		projectId,
		onChange
	}: {
		projectId: string;
		/** Opens the window of versions, on one of them or on all. */
		onChange: (commit?: string) => void;
	} = $props();

	const client = useQueryClient();
	const query = createQuery(() => originQuery(projectId));
	const origin = $derived(query.data);
	const newer = $derived(origin?.latest && origin.latest !== origin.current.hash ? origin.latest : undefined);
	const status = $derived.by(() => {
		if (!origin) return '';
		if (origin.job) return m.origin_changing();
		if (origin.error) return m.origin_unreachable();
		if (!newer) return m.origin_up_to_date();
		return origin.built ? m.origin_newer() : m.origin_newer_file();
	});

	let looking = $state(false);
	async function look() {
		looking = true;
		try {
			const read = await installService.origin(projectId, true);
			client.setQueryData(originQuery(projectId).queryKey, read);
			return read;
		} catch (error) {
			toast.error(m.origin_unreachable(), { description: extractApiErrorMessage(error) });
		} finally {
			looking = false;
		}
	}

	// The version found some time ago may have been replaced since, often because it did not work.
	async function seeNewest() {
		const read = await look();
		if (read?.latest && read.latest !== read.current.hash) onChange(read.latest);
	}
</script>

{#if origin}
	{@const Icon = repositoryHost(origin) === 'GitHub' ? GithubIcon : GitBranchIcon}
	<section class="grid min-w-0 gap-3 rounded-xl border p-3 text-sm">
		<div class="flex min-w-0 items-start gap-3">
			<Icon class="mt-0.5 size-5 shrink-0" aria-hidden="true" />
			<div class="grid min-w-0 gap-1">
				<h3 class="font-semibold">{m.origin_title({ host: repositoryHost(origin) })}</h3>
				<a
					href={toSafeHref(origin.page || origin.url)}
					target="_blank"
					rel="external noopener noreferrer"
					class="wrap-anywhere text-primary hover:underline">{shownAddress(origin)}</a
				>
				<p class="text-xs wrap-anywhere text-muted-foreground">{versionName(origin.current)}</p>
			</div>
		</div>
		<p class="flex items-center gap-2" role="status">
			{#if origin.job}<Spinner class="size-4 shrink-0" />{/if}{status}
		</p>
		{#if canChangeVersion()}
			<div class="flex flex-wrap gap-2">
				{#if newer && !origin.job}
					<Button size="sm" disabled={looking} onclick={seeNewest}>
						{#if looking}<Spinner class="size-4" />{/if}{m.origin_see_new()}
					</Button>
				{:else}
					<Button size="sm" variant="outline" disabled={looking || !!origin.job} onclick={look}>
						{#if looking}<Spinner class="size-4" />{/if}{m.origin_look()}
					</Button>
				{/if}
				<Button size="sm" variant="ghost" onclick={() => onChange()}>{m.origin_versions()}</Button>
			</div>
			{#if origin.built}<p class="text-xs text-muted-foreground">{m.origin_not_alone()}</p>{/if}
		{/if}
	</section>
{/if}

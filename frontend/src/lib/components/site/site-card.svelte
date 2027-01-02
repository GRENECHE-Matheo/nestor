<script lang="ts">
	import { createMutation, useQueryClient } from '@tanstack/svelte-query';
	import { toast } from 'svelte-sonner';

	import { installContext } from '#lib/components/install/install.js';
	import { Button } from '#lib/components/ui/button/index.js';
	import { CopyButton } from '#lib/components/ui/copy-button/index.js';
	import { Spinner } from '#lib/components/ui/spinner/index.js';
	import { GlobeIcon, RestartIcon, UploadIcon } from '#lib/icons/index.js';
	import { m } from '#lib/paraglide/messages.js';
	import { installsQuery } from '#lib/query/installs.js';
	import { installService } from '#lib/services/install-service.js';
	import type { InstallJob } from '#lib/types/install.js';
	import { extractApiErrorMessage } from '#lib/utils/api.js';

	import { canChangeSites, versionDate, type SiteVersions } from './site.js';

	let {
		projectId,
		versions,
		url,
		onNewVersion,
		onStarted
	}: {
		projectId: string;
		versions: SiteVersions;
		url: string | null;
		onNewVersion: () => void;
		/** The site is going back to its former version. */
		onStarted: (job: InstallJob) => void;
	} = $props();

	const client = useQueryClient();
	const back = createMutation(() => ({
		mutationFn: () => installService.takeSiteBack(projectId, installContext()),
		onSuccess: (job) => {
			void client.invalidateQueries({ queryKey: installsQuery().queryKey });
			onStarted(job);
		},
		onError: (error) => toast.error(m.site_back_failed(), { description: extractApiErrorMessage(error) })
	}));
</script>

<section class="grid min-w-0 gap-3 rounded-xl border p-3 text-sm">
	<div class="flex min-w-0 items-start gap-3">
		<GlobeIcon class="mt-0.5 size-5 shrink-0 text-primary" aria-hidden="true" />
		<div class="grid min-w-0 gap-1">
			<h3 class="font-semibold">{m.site_yours()}</h3>
			<p class="text-xs text-muted-foreground">{m.site_since({ date: versionDate(versions.current) })}</p>
		</div>
	</div>
	{#if url}
		<div class="flex min-w-0 items-center gap-2 rounded-lg border bg-muted/40 px-3 py-1.5">
			<span class="min-w-0 flex-1 truncate font-mono text-xs select-all">{url}</span>
			<CopyButton text={url} />
		</div>
	{/if}
	{#if canChangeSites()}
		<div class="flex flex-wrap gap-2">
			<Button size="sm" disabled={back.isPending} onclick={onNewVersion}>
				<UploadIcon class="size-4" />{m.site_new_version()}
			</Button>
			{#if versions.before}
				<Button size="sm" variant="outline" disabled={back.isPending} onclick={() => back.mutate()}>
					{#if back.isPending}<Spinner class="size-4" />{:else}<RestartIcon class="size-4" />{/if}{m.site_go_back()}
				</Button>
			{/if}
		</div>
		<p class="text-xs text-muted-foreground pointer-coarse:hidden">{m.site_card_hint()}</p>
	{/if}
</section>

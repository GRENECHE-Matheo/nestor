<script lang="ts">
	import { AlertIcon } from '#lib/icons/index.js';
	import { m } from '#lib/paraglide/messages.js';
	import type { RepositoryRisk } from '#lib/types/install.js';

	let { risks, title }: { risks: RepositoryRisk[]; title: string } = $props();

	const words: Record<RepositoryRisk, () => string> = {
		docker: m.repository_risk_docker,
		privileged: m.repository_risk_privileged,
		network: m.repository_risk_network,
		folders: m.repository_risk_folders
	};
</script>

{#if risks.length}
	<div class="flex gap-3 rounded-xl border border-warning/40 bg-warning/5 p-3 text-sm">
		<AlertIcon class="mt-0.5 size-4 shrink-0 text-warning" aria-hidden="true" />
		<div class="grid min-w-0 gap-1">
			<p class="font-medium">{title}</p>
			<ul class="grid list-disc gap-0.5 pl-4">
				{#each risks as risk (risk)}<li>{words[risk]()}</li>{/each}
			</ul>
		</div>
	</div>
{/if}

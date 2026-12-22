<script lang="ts">
	import { resolve } from '$app/paths';

	import { ContainersIcon, UpdateIcon } from '#lib/icons/index.js';
	import { m } from '#lib/paraglide/messages.js';
	import type { ContainerSummary } from '#lib/types/container.js';

	let { containers, loading }: { containers: ContainerSummary[]; loading: boolean } = $props();

	const running = $derived(containers.filter((container) => container.state === 'running').length);
	const stopped = $derived(containers.length - running);
	const updates = $derived(containers.filter((container) => container.updateInfo?.hasUpdate).length);
</script>

{#if loading}
	<div class="h-full animate-pulse rounded-lg bg-muted/30"></div>
{:else}
	<div class="flex h-full flex-col justify-between gap-3">
		<a href={resolve('/(app)/containers')} class="group flex items-center gap-3">
			<ContainersIcon class="size-10 text-primary transition-transform group-hover:scale-105" />
			<div>
				<div class="text-3xl font-semibold tabular-nums">
					{running}<span class="text-lg text-muted-foreground">/{containers.length}</span>
				</div>
				<div class="text-xs text-muted-foreground">
					{m.home_containers_running()}{#if stopped > 0}{' · '}<span class="text-destructive"
							>{stopped} {m.home_containers_stopped()}</span
						>{/if}
				</div>
			</div>
		</a>
		<a
			href={resolve('/(app)/updates')}
			class="flex items-center gap-2 rounded-lg px-2 py-1.5 text-xs transition-colors hover:bg-accent/40 {updates > 0
				? 'bg-primary/10 text-primary'
				: 'bg-muted/30 text-muted-foreground'}"
		>
			<UpdateIcon class="size-4" />
			{updates > 0 ? m.home_containers_updates({ count: updates }) : m.home_containers_up_to_date()}
		</a>
	</div>
{/if}

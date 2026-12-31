<script lang="ts">
	import { createQuery } from '@tanstack/svelte-query';

	import Nestor from '#lib/components/nestor/nestor.svelte';
	import OriginDialog from '#lib/components/repository/origin-dialog.svelte';
	import { Button } from '#lib/components/ui/button/index.js';
	import { m } from '#lib/paraglide/messages.js';
	import { installsQuery } from '#lib/query/installs.js';
	import type { InstallJob } from '#lib/types/install.js';

	import InstallDialog from './install-dialog.svelte';

	const query = createQuery(() => installsQuery());
	const jobs = $derived(query.data ?? []);

	let seen = $state.raw<InstallJob>();
	let open = $state(false);

	function see(job: InstallJob) {
		seen = job;
		open = true;
	}

	function pose(job: InstallJob) {
		switch (job.state) {
			case 'done':
				return 'happy';
			case 'failed':
				return 'oops';
			default:
				return 'work';
		}
	}

	function told({ name, state, moving, restored }: InstallJob): string {
		switch (state) {
			case 'done':
				return moving ? m.install_moved({ name }) : m.install_done({ name });
			case 'failed':
				if (restored) return m.origin_restored_of({ name });
				return moving ? m.origin_failed({ name }) : m.install_failed({ name });
			default:
				return moving ? m.install_moving({ name }) : m.install_working({ name });
		}
	}
</script>

{#each jobs as job (job.id)}
	<div
		class={[
			'flex items-center gap-3 rounded-xl border p-3 text-sm',
			job.state === 'failed' ? 'border-warning/40 bg-warning/5' : 'border-primary/30 bg-primary/5'
		]}
		role="status"
	>
		<Nestor pose={pose(job)} size={44} class="shrink-0" />
		<p class="min-w-0 flex-1 font-medium wrap-anywhere">{told(job)}</p>
		<Button size="sm" variant="outline" class="shrink-0" onclick={() => see(job)}>{m.activity_toast_view()}</Button>
	</div>
{/each}

{#if open && seen}
	{#if seen.moving && seen.projectId}
		<OriginDialog bind:open projectId={seen.projectId} name={seen.name} started={seen.id} />
	{:else}
		<InstallDialog bind:open started={seen} />
	{/if}
{/if}

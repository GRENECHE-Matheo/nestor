<script lang="ts">
	import AppIcon from '#lib/components/app-icon.svelte';
	import { Spinner } from '#lib/components/ui/spinner/index.js';
	import type { AppFace } from '#lib/hooks/use-app-faces.svelte.js';
	import { ArrowRightIcon } from '#lib/icons/index.js';
	import type { ProjectBackupStatus } from '#lib/types/project.js';
	import { appBackupLabel, appBackupState } from '#lib/utils/app-backups.js';

	let { app, face, onOpen }: { app: ProjectBackupStatus; face: AppFace; onOpen: () => void } = $props();

	const state = $derived(appBackupState(app));
	const DOTS = {
		restoring: '',
		copying: '',
		lost: 'bg-warning',
		stuck: 'bg-destructive',
		asleep: 'bg-destructive',
		failed: 'bg-warning',
		late: 'bg-warning',
		partial: 'bg-warning',
		never: 'bg-muted-foreground/50',
		saved: 'bg-success'
	};
	// A copy that suddenly holds far less is worth a look, even though it went well.
	const dot = $derived(state === 'saved' && app.fuller ? 'bg-warning' : DOTS[state]);
</script>

<button
	type="button"
	onclick={onOpen}
	class="flex w-full items-center gap-3 px-4 py-3 text-left transition-colors outline-none hover:bg-accent/40 focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-inset"
>
	<AppIcon name={face.name} icon={face.icon} class="size-10 shrink-0 text-lg" />
	<span class="grid min-w-0 flex-1 gap-0.5">
		<span class="truncate font-medium">{face.name}</span>
		{#if face.parts.length > 0}
			<span class="truncate text-xs text-muted-foreground">{face.parts.join(', ')}</span>
		{/if}
		<span class="flex items-center gap-2 text-sm text-muted-foreground">
			{#if dot}
				<span class="size-2 shrink-0 rounded-full {dot}"></span>
			{:else}
				<Spinner tone="primary" class="size-3.5 shrink-0" />
			{/if}
			<span class="min-w-0 wrap-anywhere">{appBackupLabel(app)}</span>
		</span>
	</span>
	<ArrowRightIcon class="size-4 shrink-0 text-muted-foreground" />
</button>

<script lang="ts">
	import Nestor from '#lib/components/nestor/nestor.svelte';
	import { Button } from '#lib/components/ui/button/index.js';
	import { Spinner } from '#lib/components/ui/spinner/index.js';
	import type { AppBackups } from '#lib/hooks/use-app-backups.svelte.js';
	import type { AppFace } from '#lib/hooks/use-app-faces.svelte.js';
	import { HistoryIcon } from '#lib/icons/index.js';
	import { m } from '#lib/paraglide/messages.js';
	import { LOCAL_DOCKER_ENVIRONMENT_ID } from '#lib/stores/environment.store.svelte.js';
	import userStore from '#lib/stores/user-store.svelte.js';
	import type { ProjectBackupStatus } from '#lib/types/project.js';
	import { isWorking } from '#lib/utils/app-backups.js';
	import { userHasPermission } from '#lib/utils/auth.js';

	// A server that lost its disk has Nestor's settings back; its apps come back from here.
	let {
		apps,
		searching,
		backups
	}: { apps: { app: ProjectBackupStatus; face: AppFace }[]; searching: boolean; backups: AppBackups } = $props();

	const lost = $derived(apps.filter(({ app }) => app.lost));
	const coming = $derived(lost.filter(({ app }) => isWorking(app)));
	const ready = $derived(
		lost.flatMap(({ app, face }) => {
			const allowed = ['projects:restore', 'projects:update', 'projects:deploy'].every((permission) =>
				userHasPermission(userStore.current, permission, LOCAL_DOCKER_ENVIRONMENT_ID, { type: 'project', id: app.projectId })
			);
			return app.lastGood && allowed && !isWorking(app)
				? { projectId: app.projectId, name: face.name, backupId: app.lastGood.id }
				: [];
		})
	);
	const waiting = $derived(lost.filter(({ app }) => app.lastGood && !isWorking(app)));
	const without = $derived(lost.filter(({ app }) => !app.lastGood).map(({ face }) => face.name));
	const title = $derived(coming.length > 0 ? m.recovery_coming_title() : m.recovery_title());
	const pose = $derived.by(() => {
		if (searching) return 'search';
		return coming.length > 0 ? 'work' : 'take';
	});
	const text = $derived.by(() => {
		if (searching) return m.recovery_searching();
		if (coming.length > 0) return m.recovery_coming_text({ count: coming.length });
		return m.recovery_text({ count: waiting.length });
	});
</script>

<section
	class="flex flex-col gap-4 rounded-2xl border border-primary/20 bg-linear-to-r from-primary/10 to-card/60 p-4 sm:flex-row sm:items-center mobile-layout:rounded-3xl mobile-layout:border-0"
	aria-labelledby="recovery"
>
	<div class="flex min-w-0 flex-1 items-center gap-4">
		<Nestor {pose} size={76} animate={searching || coming.length > 0 ? true : 'hover'} class="shrink-0" />
		<div class="grid min-w-0 gap-1" role="status">
			<h2 id="recovery" class="font-semibold">{title}</h2>
			<p class="text-sm text-muted-foreground">{text}</p>
			{#if without.length > 0 && !searching}
				<p class="text-sm text-muted-foreground">{m.recovery_without({ names: without.join(', ') })}</p>
			{/if}
		</div>
	</div>
	{#if searching || coming.length > 0 || ready.length > 0}
		<Button
			class="shrink-0 mobile-layout:h-11"
			disabled={searching || backups.askingAll || ready.length === 0}
			onclick={() => backups.goBackAll(ready)}
		>
			{#if searching || backups.askingAll || coming.length > 0}<Spinner />{:else}<HistoryIcon class="size-4" />{/if}
			{m.recovery_bring_all()}
		</Button>
	{/if}
</section>

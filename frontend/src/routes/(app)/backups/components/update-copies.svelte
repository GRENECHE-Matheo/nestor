<script lang="ts">
	import { toast } from 'svelte-sonner';

	import { Label } from '#lib/components/ui/label/index.js';
	import { Switch } from '#lib/components/ui/switch/index.js';
	import { m } from '#lib/paraglide/messages.js';
	import settingsStore from '#lib/stores/config-store.svelte.js';
	import { LOCAL_DOCKER_ENVIRONMENT_ID } from '#lib/stores/environment.store.svelte.js';
	import { extractApiErrorMessage } from '#lib/utils/api.js';
	import { hasPermission } from '#lib/utils/auth.js';
	import { tryCatch } from '#lib/utils/try-catch.js';

	const wanted = $derived(settingsStore.current?.backupBeforeUpdate);
	const allowed = $derived(hasPermission('environment-settings:update', LOCAL_DOCKER_ENVIRONMENT_ID));
	const locked = $derived(settingsStore.readOnly || !!settingsStore.lock('backupBeforeUpdate'));
	let saving = $state(false);

	async function change(backupBeforeUpdate: boolean) {
		saving = true;
		const { error } = await tryCatch(settingsStore.save({ backupBeforeUpdate }));
		saving = false;
		if (error) toast.error(m.manage_action_failed(), { description: extractApiErrorMessage(error) });
	}
</script>

{#if allowed && wanted !== undefined}
	<section
		class="flex items-center gap-4 rounded-2xl border bg-card p-4 mobile-layout:rounded-3xl mobile-layout:border-0 mobile-layout:bg-(--m3-surface-container)"
	>
		<div class="min-w-0 flex-1">
			<Label for="update-copies">{m.update_backup_title()}</Label>
			<p class="mt-1 text-sm text-muted-foreground">{m.update_backup_text()}</p>
		</div>
		<Switch id="update-copies" disabled={saving || locked} bind:checked={() => wanted, (next) => void change(next)} />
	</section>
{/if}

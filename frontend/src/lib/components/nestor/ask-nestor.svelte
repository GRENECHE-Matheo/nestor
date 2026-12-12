<script lang="ts">
	import * as ResponsiveDialog from '#lib/components/ui/responsive-dialog/index.js';
	import { m } from '#lib/paraglide/messages.js';
	import type { PermissionsManifest } from '#lib/types/role.js';
	import type { User } from '#lib/types/user.js';

	import AssistantPanel from './assistant-panel.svelte';
	import Nestor from './nestor.svelte';

	let {
		user,
		permissionsManifest,
		mobile = false
	}: {
		user: User;
		permissionsManifest?: PermissionsManifest | null;
		mobile?: boolean;
	} = $props();
	let open = $state(false);
</script>

<button
	type="button"
	aria-label={m.ask_nestor()}
	aria-haspopup="dialog"
	onclick={() => (open = true)}
	class={mobile
		? 'fixed right-4 bottom-(--mobile-floating-nav-offset,6rem) z-(--arcane-z-app-chrome) mb-3 flex size-12 items-center justify-center rounded-full border bg-card shadow-lg'
		: 'flex h-8 items-center gap-2 rounded-full px-3 text-xs font-medium hover:bg-muted'}
>
	<Nestor size={mobile ? 34 : 26} />
	{#if !mobile}{m.ask_nestor()}{/if}
</button>

<ResponsiveDialog.Root bind:open title={m.ask_nestor()} contentClass="sm:max-w-lg">
	{#if open}
		<div data-nestor-guide class="flex flex-col gap-4 sm:pb-5">
			<AssistantPanel {user} {permissionsManifest} close={() => (open = false)} />
		</div>
	{/if}
</ResponsiveDialog.Root>

<style>
	:global(html.nestor-personal-chat [data-slot='dialog-content']:has([data-nestor-guide])) {
		visibility: hidden;
	}
</style>

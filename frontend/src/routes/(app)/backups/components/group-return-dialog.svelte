<script lang="ts">
	import AppIcon from '#lib/components/app-icon.svelte';
	import { Button } from '#lib/components/ui/button/index.js';
	import { Checkbox } from '#lib/components/ui/checkbox/index.js';
	import * as ResponsiveDialog from '#lib/components/ui/responsive-dialog/index.js';
	import type { AppBackups } from '#lib/hooks/use-app-backups.svelte.js';
	import { m } from '#lib/paraglide/messages.js';
	import type { ProjectBackup } from '#lib/types/project.js';
	import { appVersion } from '#lib/utils/app-backups.js';
	import { formatDateTimeShort } from '#lib/utils/formatting.js';
	import type { GroupMoment } from '#lib/utils/group-backups.js';

	import type { GroupMember } from './group-sheet.svelte';

	let {
		open = $bindable(false),
		moment,
		members,
		backups
	}: {
		open?: boolean;
		moment: GroupMoment;
		/** Those the user may bring back. */
		members: GroupMember[];
		backups: AppBackups;
	} = $props();

	// Each opening starts again with every app that has a copy.
	let picked = $derived(
		open ? members.filter(({ app }) => moment.copies.has(app.projectId)).map(({ app }) => app.projectId) : []
	);
	const chosen = $derived(members.filter(({ app }) => picked.includes(app.projectId)));

	function about(copy: ProjectBackup | undefined, service: string | undefined): string {
		if (!copy) return m.group_backups_not_copied();
		const version = appVersion(copy.images, service);
		const made = m.group_backups_copy_of({ time: formatDateTimeShort(copy.createdAt) });
		const notes = [
			made,
			version ? m.app_backups_version({ version }) : undefined,
			copy.unread ? m.app_backups_copy_incomplete() : undefined
		];
		return notes.filter(Boolean).join(' · ');
	}

	function pick(projectId: string, on: boolean) {
		picked = on ? [...picked, projectId] : picked.filter((id) => id !== projectId);
	}

	function goBack() {
		backups.goBackAll(
			chosen.map(({ app, face }) => ({
				projectId: app.projectId,
				name: face.name,
				backupId: moment.copies.get(app.projectId)!.id
			}))
		);
		open = false;
	}
</script>

<ResponsiveDialog.Root
	bind:open
	title={m.group_backups_go_back_title({ date: formatDateTimeShort(moment.at) })}
	contentClass="z-(--arcane-z-critical-surface) sm:max-w-lg"
	overlayClass="z-(--arcane-z-critical-surface)"
>
	<div class="grid gap-4 py-4">
		<p class="text-sm text-muted-foreground">{m.group_backups_go_back_text()}</p>
		<ul class="divide-y rounded-xl border">
			{#each members as { app, face } (app.projectId)}
				{@const copy = moment.copies.get(app.projectId)}
				<li>
					<label class="flex items-center gap-3 p-3 {copy ? 'cursor-pointer' : 'opacity-60'}" for="return-{app.projectId}">
						<Checkbox
							id="return-{app.projectId}"
							disabled={!copy}
							bind:checked={() => picked.includes(app.projectId), (on) => pick(app.projectId, on)}
						/>
						<AppIcon name={face.name} icon={face.icon} class="size-8 shrink-0" />
						<span class="grid min-w-0 flex-1">
							<span class="truncate text-sm font-medium">{face.name}</span>
							<span class="text-xs text-muted-foreground">{about(copy, face.service)}</span>
						</span>
					</label>
				</li>
			{/each}
		</ul>
		{#if chosen.some(({ face }) => face.minecraft)}
			<p class="text-sm text-muted-foreground">{m.app_backups_players()}</p>
		{/if}
	</div>
	{#snippet footer()}
		<Button variant="outline" onclick={() => (open = false)}>{m.common_cancel()}</Button>
		<Button disabled={chosen.length === 0} onclick={goBack}>{m.group_backups_bring_back({ count: chosen.length })}</Button>
	{/snippet}
</ResponsiveDialog.Root>

<script lang="ts">
	import { Switch } from '#lib/components/ui/switch/index.js';
	import { m } from '#lib/paraglide/messages.js';
	import type {
		ProjectBackupChoices,
		ProjectBackupFolder,
		ProjectBackupStatus,
		ProjectBackupVolume
	} from '#lib/types/project.js';
	import { leftAside, pathEnd, skipText } from '#lib/utils/app-backups.js';
	import { bytes } from '#lib/utils/formatting.js';
	import { prettyName } from '#lib/utils/home-board.svelte.js';

	let {
		app,
		choices,
		canChoose,
		onChoose
	}: {
		app: ProjectBackupStatus;
		/** What someone decided, the change being saved included. */
		choices: ProjectBackupChoices;
		canChoose: boolean;
		onChoose: (choices: ProjectBackupChoices) => void;
	} = $props();

	type Part = {
		id: string;
		name: string;
		path?: string;
		details: string;
		on: boolean;
		/** Missing for what nobody can change. */
		choose?: (on: boolean) => void;
	};

	const latest = $derived(app.lastGood ?? app.lastRun);
	const folders = $derived(latest?.folders ?? []);
	const volumes = $derived(latest?.volumes ?? []);
	const parts = $derived([...folders.map(folderPart), ...volumes.map(volumePart)]);

	// Two folders with the same name are told apart by the one that holds them.
	function folderName(folder: ProjectBackupFolder): string {
		const name = pathEnd(folder.path);
		return folders.filter((other) => pathEnd(other.path) === name).length > 1 ? pathEnd(folder.path, 2) : name;
	}

	// What the next copy does: a choice wins, and data left out by a choice taken back returns.
	function goesIn(part: ProjectBackupFolder | ProjectBackupVolume, choice: boolean | undefined): boolean {
		return choice ?? (part.included || part.skipped === 'excluded');
	}

	function details(part: ProjectBackupFolder | ProjectBackupVolume, on: boolean, more?: string): string {
		const reason = on ? undefined : skipText(part.skipped);
		return [part.size ? bytes.format(part.size) : undefined, reason, more].filter(Boolean).join(' · ');
	}

	function folderPart(folder: ProjectBackupFolder): Part {
		const fixed = folder.skipped === 'protected' || folder.skipped === 'missing';
		const on = goesIn(folder, choices.folders?.[folder.path]) && !fixed;
		const shared = folder.sharedWith?.length ? m.app_backups_shared_with({ names: folder.sharedWith.join(', ') }) : undefined;
		return {
			id: `folder:${folder.key}`,
			name: folderName(folder),
			path: folder.projectPath ? undefined : folder.path,
			details: details(folder, on, shared),
			on,
			choose: fixed ? undefined : (next) => onChoose({ ...choices, folders: { ...choices.folders, [folder.path]: next } })
		};
	}

	function volumePart(volume: ProjectBackupVolume): Part {
		const gone = volume.skipped === 'missing';
		const on = goesIn(volume, choices.volumes?.[volume.key]) && !gone;
		const inside = m.app_backups_data_inside();
		const elsewhere = !!volume.kind && volume.kind !== 'named';
		return {
			id: `volume:${volume.key}`,
			name: volumes.length === 1 ? inside : `${inside} (${prettyName(volume.key)})`,
			details: elsewhere ? m.app_backups_data_elsewhere() : details(volume, on),
			on,
			choose:
				elsewhere || gone ? undefined : (next) => onChoose({ ...choices, volumes: { ...choices.volumes, [volume.key]: next } })
		};
	}
</script>

<details class="rounded-xl border p-3" open={leftAside(app) > 0}>
	<summary class="cursor-pointer text-sm font-semibold">{m.app_backups_data()}</summary>
	{#if !latest || parts.length + (latest.files ? 1 : 0) === 0}
		<p class="mt-3 text-sm text-muted-foreground">{m.app_backups_data_unknown()}</p>
	{:else}
		<ul class="mt-2 divide-y">
			{#if latest.files}
				<li class="py-2.5 text-sm">{m.app_backups_data_files()}</li>
			{/if}
			{#each parts as part (part.id)}
				<li class="flex items-center gap-3 py-2.5">
					<div class="min-w-0 flex-1">
						<p id={part.id} class="text-sm wrap-anywhere">{part.name}</p>
						{#if part.details}<p class="text-xs text-muted-foreground">{part.details}</p>{/if}
						{#if part.path}<p class="truncate text-xs text-muted-foreground/70" title={part.path}>{part.path}</p>{/if}
					</div>
					{#if part.choose}
						<Switch bind:checked={() => part.on, part.choose} disabled={!canChoose} aria-labelledby={part.id} />
					{/if}
				</li>
			{/each}
		</ul>
		{#if parts.some((part) => part.choose)}
			<p class="mt-2 text-xs text-muted-foreground">{m.app_backups_data_later()}</p>
		{/if}
	{/if}
</details>

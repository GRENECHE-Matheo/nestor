<script lang="ts">
	import { page } from '$app/state';
	import { createQuery } from '@tanstack/svelte-query';
	import { toast } from 'svelte-sonner';

	import { openConfirmDialog } from '#lib/components/confirm-dialog/index.js';
	import PassOnCard from '#lib/components/pass-on-card.svelte';
	import { Button } from '#lib/components/ui/button/index.js';
	import { Input } from '#lib/components/ui/input/index.js';
	import { Label } from '#lib/components/ui/label/index.js';
	import * as RadioGroup from '#lib/components/ui/radio-group/index.js';
	import * as ResponsiveDialog from '#lib/components/ui/responsive-dialog/index.js';
	import { Spinner } from '#lib/components/ui/spinner/index.js';
	import { ArrowLeftIcon, FolderOpenIcon } from '#lib/icons/index.js';
	import { m } from '#lib/paraglide/messages.js';
	import { serverFoldersQuery } from '#lib/query/file-sharing.js';
	import userStore from '#lib/stores/user-store.svelte.js';
	import type { FileShare, FileSharing, FileSharingChange, ServerFolder } from '#lib/types/file-sharing.js';
	import { accountName, easyPassword, loginFrom } from '#lib/utils/account-access.js';
	import {
		isPersonName,
		isShareName,
		isTakenPerson,
		levelOf,
		MIN_SHARE_PASSWORD,
		shareAddresses,
		shareNameFrom,
		type ShareLevel
	} from '#lib/utils/file-sharing.js';
	import { prettyName } from '#lib/utils/home-board.svelte.js';

	import FolderPicker from './folder-picker.svelte';
	import WhoPicker, { type NewPerson } from './who-picker.svelte';

	let {
		open = $bindable(false),
		sharing,
		share,
		save
	}: {
		open?: boolean;
		sharing: FileSharing;
		/** The share to change; without one, a folder is about to be shared. */
		share?: FileShare;
		save: (change: FileSharingChange) => Promise<string>;
	} = $props();

	/** What is on screen stays as it was when it opened: the server refuses the change if someone else made one meanwhile. */
	const atOpening = () => sharing;
	const { shares, people, revision } = atOpening();

	function firstLevels(): Record<string, ShareLevel> {
		const alone = people.length === 1 ? 'write' : 'none';
		return Object.fromEntries(people.map((person) => [person, share ? levelOf(share, person) : alone]));
	}

	/** The first folder is for whoever shares it, most of the time. */
	function firstPerson(): NewPerson | undefined {
		if (people.length > 0) return undefined;
		const name = userStore.current ? accountName(userStore.current) : '';
		return { name, password: easyPassword(MIN_SHARE_PASSWORD), level: 'write' };
	}

	let source = $state<'new' | 'existing'>('new');
	let folder = $state<ServerFolder>();
	let typedName = $state<string>();
	let levels = $state(firstLevels());
	let added = $state(firstPerson());

	let picking = $state(false);
	let trail = $state<ServerFolder[]>([]);
	let saving = $state(false);
	let problem = $state('');
	let given = $state<{ login: string; password: string }>();

	const folders = createQuery(() => ({ ...serverFoldersQuery(trail.at(-1)?.path ?? ''), enabled: picking }));
	const inside = $derived(trail.at(-1));

	const suggestedName = $derived.by(() => {
		if (share) return share.name;
		return source === 'existing' && folder ? shareNameFrom(folder.path) : '';
	});
	const name = $derived((typedName ?? suggestedName).trim());
	const nameProblem = $derived.by(() => {
		if (!name) return '';
		if (!isShareName(name)) return m.sharing_name_invalid();
		const taken = shares.some((other) => other.name !== share?.name && other.name.toLowerCase() === name.toLowerCase());
		return taken ? m.sharing_name_taken() : '';
	});
	const login = $derived(loginFrom(added?.name ?? ''));
	const personProblem = $derived.by(() => {
		if (!login) return '';
		if (!isPersonName(login)) return m.sharing_person_invalid();
		return isTakenPerson(login, people) ? m.accounts_login_taken() : '';
	});
	const someone = $derived(!!added || Object.values(levels).some((level) => level !== 'none'));
	const newPersonReady = $derived(!added || (!!login && !personProblem && added.password.length >= MIN_SHARE_PASSWORD));
	const folderReady = $derived(!!share || source === 'new' || !!folder);
	const ready = $derived(folderReady && !!name && !nameProblem && someone && newPersonReady && !saving);
	/** The apps that keep files there: whoever can change them can also delete them. */
	const appsInside = $derived(source === 'existing' ? (folder?.usedBy ?? []).map((app) => prettyName(app)) : []);

	const lines = $derived.by(() => {
		if (!given) return [];
		const addresses = shareAddresses(page.url.hostname, sharing.port);
		return [
			...(addresses.here || addresses.doubtful
				? []
				: [
						{ label: m.sharing_address_windows(), value: addresses.windows },
						{ label: m.sharing_address_others(), value: addresses.others }
					]),
			{ label: m.accounts_login(), value: given.login },
			{ label: m.common_password(), value: given.password }
		];
	});

	function choose(chosen: ServerFolder) {
		folder = chosen;
		picking = false;
		if (!chosen.usedBy?.length) return;
		// Looking is enough to watch the photos or films of an app: changing them is a choice.
		levels = Object.fromEntries(Object.entries(levels).map(([person, level]) => [person, level === 'write' ? 'read' : level]));
		if (added) added.level = 'read';
	}

	async function submit(event: SubmitEvent) {
		event.preventDefault();
		if (!ready) return;
		const entries = Object.entries(levels);
		if (added) entries.push([login, added.level]);
		const having = (wanted: ShareLevel) => entries.filter(([, level]) => level === wanted).map(([person]) => person);
		const changed: FileShare = {
			name,
			folder: share?.folder ?? (source === 'existing' && folder ? folder.path : ''),
			writers: having('write'),
			readers: having('read')
		};
		const person = added && { login, password: added.password };
		saving = true;
		problem = await save({
			revision,
			shares: share ? shares.map((other) => (other.name === share.name ? changed : other)) : [...shares, changed],
			people: [
				...people.map((known) => ({ name: known })),
				...(person ? [{ name: person.login, password: person.password }] : [])
			]
		});
		saving = false;
		if (problem) return;
		if (person) {
			given = person;
			return;
		}
		toast.success(share ? m.sharing_saved() : m.sharing_shared({ name }));
		open = false;
	}

	function stopSharing() {
		if (!share) return;
		const gone = share.name;
		open = false;
		openConfirmDialog({
			title: m.sharing_remove_title({ name: gone }),
			message: m.sharing_remove_text(),
			confirm: {
				label: m.sharing_remove(),
				destructive: true,
				action: async () => {
					const failure = await save({
						revision,
						shares: shares.filter((other) => other.name !== gone),
						people: people.map((known) => ({ name: known }))
					});
					if (failure) toast.error(m.common_action_failed(), { description: failure });
				}
			}
		});
	}

	const title = $derived.by(() => {
		if (given) return m.sharing_ready_title();
		if (picking) return m.sharing_choose_folder();
		return share?.name ?? m.sharing_add();
	});
</script>

<ResponsiveDialog.Root bind:open {title} contentClass="sm:max-w-lg" dismissible={!saving && !given}>
	{#if given}
		<div class="flex flex-col gap-3 py-4">
			<PassOnCard title={m.sharing_title()} {lines} note={m.sharing_ready_text()} />
		</div>
	{:else if picking}
		<FolderPicker
			data={folders.data}
			error={folders.error}
			{inside}
			onEnter={(next) => (trail = [...trail, next])}
			onUp={() => (trail = trail.slice(0, -1))}
			onChoose={choose}
			onRetry={() => folders.refetch()}
		/>
	{:else}
		<form id="share-form" onsubmit={submit} class="flex flex-col gap-5 py-4">
			{#if share}
				{#if share.folder.startsWith('/')}
					<p class="font-mono text-xs break-all text-muted-foreground">{share.folder}</p>
				{/if}
			{:else}
				<div class="flex flex-col gap-2">
					<h3 id="share-folder" class="text-sm font-medium">{m.sharing_which_folder()}</h3>
					<RadioGroup.Root
						aria-labelledby="share-folder"
						disabled={saving}
						bind:value={() => source, (value) => (source = value === 'existing' ? 'existing' : 'new')}
					>
						{#each [{ value: 'new', title: m.sharing_folder_new(), text: m.sharing_folder_new_text() }, { value: 'existing', title: m.sharing_folder_existing(), text: m.sharing_folder_existing_text() }] as choice (choice.value)}
							<label
								class="flex cursor-pointer items-start gap-3 rounded-xl border p-3 transition-colors hover:border-primary/40 has-[[data-state=checked]]:border-primary has-[[data-state=checked]]:bg-primary/10"
							>
								<RadioGroup.Item value={choice.value} class="mt-0.5" aria-describedby="share-{choice.value}" />
								<span class="grid gap-0.5">
									<span class="text-sm font-medium">{choice.title}</span>
									<span id="share-{choice.value}" class="text-xs text-muted-foreground">{choice.text}</span>
								</span>
							</label>
						{/each}
					</RadioGroup.Root>
					{#if source === 'existing'}
						<div class="flex items-center gap-3 rounded-xl border p-3">
							<FolderOpenIcon class="size-5 shrink-0 text-primary-text" />
							<span class="min-w-0 flex-1 text-sm break-all">{folder?.path ?? m.sharing_no_folder()}</span>
							<Button
								type="button"
								size="sm"
								variant={folder ? 'outline' : 'default'}
								disabled={saving}
								onclick={() => (picking = true)}
							>
								{folder ? m.common_edit() : m.sharing_choose()}
							</Button>
						</div>
					{/if}
				</div>
			{/if}

			{#if source === 'new' || folder}
				<div class="flex flex-col gap-1.5">
					<Label for="share-name">{m.sharing_name()}</Label>
					<Input
						id="share-name"
						bind:value={() => typedName ?? suggestedName, (value) => (typedName = value)}
						maxlength={40}
						required
						placeholder={share ? undefined : m.sharing_name_example()}
						autocomplete="off"
						aria-invalid={!!nameProblem}
						aria-describedby={nameProblem ? 'share-name-problem' : undefined}
						disabled={saving}
					/>
					{#if nameProblem}
						<p id="share-name-problem" class="text-xs text-destructive" role="alert">{nameProblem}</p>
					{/if}
				</div>
			{/if}

			<WhoPicker {people} bind:levels bind:added {login} problem={personProblem} apps={appsInside} disabled={saving} />
		</form>
	{/if}

	{#snippet footer()}
		{#if given}
			<Button onclick={() => (open = false)}>{m.common_done()}</Button>
		{:else if picking}
			<Button variant="ghost" onclick={() => (picking = false)}><ArrowLeftIcon class="size-4" />{m.common_back()}</Button>
		{:else}
			<div class="flex w-full flex-col gap-3">
				{#if problem}
					<p class="text-sm text-destructive" role="alert">{problem}</p>
				{:else if name && !someone}
					<p class="text-sm text-muted-foreground">{m.sharing_someone_needed()}</p>
				{/if}
				<div class="flex flex-wrap justify-end gap-2">
					{#if share}
						<Button variant="outline" class="mr-auto" disabled={saving} onclick={stopSharing}>
							{m.sharing_remove()}
						</Button>
					{/if}
					<Button variant="ghost" disabled={saving} onclick={() => (open = false)}>{m.common_cancel()}</Button>
					<Button type="submit" form="share-form" disabled={!ready}>
						{#if saving}<Spinner />{/if}
						{share ? m.common_save() : m.sharing_submit()}
					</Button>
				</div>
			</div>
		{/if}
	{/snippet}
</ResponsiveDialog.Root>

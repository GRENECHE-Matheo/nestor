<script lang="ts">
	import Nestor from '#lib/components/nestor/nestor.svelte';
	import { Button } from '#lib/components/ui/button/index.js';
	import { Input } from '#lib/components/ui/input/index.js';
	import { Label } from '#lib/components/ui/label/index.js';
	import * as ResponsiveDialog from '#lib/components/ui/responsive-dialog/index.js';
	import { Spinner } from '#lib/components/ui/spinner/index.js';
	import { m } from '#lib/paraglide/messages.js';
	import { s3DestinationService } from '#lib/services/s3-destination-service.js';
	import { systemBackupService } from '#lib/services/system-backup-service.js';
	import { LOCAL_DOCKER_ENVIRONMENT_ID } from '#lib/stores/environment.store.svelte.js';
	import type { SystemBackupRun } from '#lib/types/backup.js';
	import {
		emptyStorage,
		expectOldServer,
		isOtherKey,
		isRecoveryKey,
		readRecoveryKey,
		sameStorage,
		storageErrorText,
		toDestination,
		type StorageForm
	} from '#lib/utils/away-copies.js';
	import { formatDateTimeShort, formatRelativeTime } from '#lib/utils/formatting.js';
	import { tryCatch } from '#lib/utils/try-catch.js';

	import StorageFields from './storage-fields.svelte';

	// Nestor becomes the one of a server that died, from the copies it had sent elsewhere. Its apps then come back from the page.
	let { open = $bindable(false) }: { open?: boolean } = $props();

	const PATIENCE = 15 * 60 * 1000;
	const PAUSE = 1_500;

	let step = $state<'where' | 'found' | 'working' | 'slow'>('where');
	let form = $state<StorageForm>({ ...emptyStorage });
	let typed = $state('');
	let copies = $state<SystemBackupRun[]>([]);
	let chosen = $state('');
	let error = $state('');
	let busy = $state(false);

	const key = $derived(readRecoveryKey(typed));
	const copy = $derived(copies.find(({ id }) => id === chosen));
	const title = $derived(
		{
			where: m.old_server_title(),
			found: m.old_server_found_title(),
			working: m.old_server_working_title(),
			slow: m.old_server_working_title()
		}[step]
	);

	async function attempt(work: () => Promise<void>) {
		error = '';
		busy = true;
		const { error: cause } = await tryCatch(work());
		busy = false;
		if (cause) error = isOtherKey(cause) ? m.old_server_wrong_key() : storageErrorText(cause);
	}

	function search(event: SubmitEvent) {
		event.preventDefault();
		if (!isRecoveryKey(key)) {
			error = m.away_key_shape();
			return;
		}
		void attempt(async () => {
			const wanted = toDestination(form);
			await s3DestinationService.testConfiguration(wanted);
			const known = sameStorage(await s3DestinationService.listAll(), wanted);
			const { id } = known ? await s3DestinationService.update(known.id, wanted) : await s3DestinationService.create(wanted);
			await systemBackupService.discover(id, key);
			const { data } = await systemBackupService.list({
				sort: { column: 'createdAt', direction: 'desc' },
				pagination: { page: 1, limit: 50 }
			});
			copies = data.filter((run) => run.s3DestinationId === id && run.remoteSnapshotId && run.status === 'succeeded');
			if (!copies[0]) {
				error = m.old_server_none();
				return;
			}
			chosen = copies[0].id;
			step = 'found';
		});
	}

	function bringBack() {
		void attempt(async () => {
			await systemBackupService.restore(LOCAL_DOCKER_ENVIRONMENT_ID, chosen, key);
			expectOldServer(true);
			step = 'working';
			void follow();
		});
	}

	/** Waits for Nestor to stop and come back: it knows this account no more once it is the former one. */
	async function follow() {
		const start = Date.now();
		let stopped = false;
		while (Date.now() - start < PATIENCE) {
			await new Promise((resume) => setTimeout(resume, PAUSE));
			const { data: answer } = await tryCatch(fetch('/api/auth/me', { cache: 'no-store', signal: AbortSignal.timeout(5_000) }));
			if (!answer || answer.status >= 500) {
				stopped = true;
				continue;
			}
			if (stopped && answer.status === 401) {
				window.location.replace(`/login?redirect=${encodeURIComponent('/backups')}`);
				return;
			}
			if (stopped && answer.ok) {
				expectOldServer(false);
				error = m.old_server_failed();
				step = 'found';
				return;
			}
		}
		step = 'slow';
	}
</script>

{#snippet problem()}
	{#if error}<p class="text-sm font-medium text-destructive" role="alert">{error}</p>{/if}
{/snippet}

<ResponsiveDialog.Root
	bind:open
	{title}
	contentClass="sm:max-w-xl"
	dismissible={!busy && step !== 'working'}
	showCloseButton={step !== 'working'}
>
	{#if step === 'where'}
		<form id="old-server" class="grid gap-4 py-4" onsubmit={search}>
			<p class="text-sm text-muted-foreground">{m.old_server_text()}</p>
			<StorageFields bind:form disabled={busy} />
			<div class="grid gap-1.5">
				<Label for="old-server-key">{m.system_backups_recovery_key()}</Label>
				<Input
					id="old-server-key"
					bind:value={typed}
					placeholder="XXXXXX-XXXXXX-…"
					mono
					required
					disabled={busy}
					autocomplete="off"
					autocapitalize="characters"
					spellcheck={false}
				/>
			</div>
			{@render problem()}
		</form>
	{:else if step === 'found'}
		<div class="grid gap-4 py-4 text-sm">
			{#if copies.length > 1}
				<div class="grid gap-1.5">
					<Label for="old-server-copy">{m.old_server_choose()}</Label>
					<select
						id="old-server-copy"
						bind:value={chosen}
						disabled={busy}
						class="h-11 w-full rounded-md border border-input bg-background/60 px-3 text-sm shadow-xs outline-none focus-visible:ring-2 focus-visible:ring-ring"
					>
						{#each copies as found (found.id)}
							<option value={found.id}>{formatRelativeTime(found.createdAt)} ({formatDateTimeShort(found.createdAt)})</option>
						{/each}
					</select>
				</div>
			{:else}
				<p>{m.old_server_found({ when: formatRelativeTime(copy?.createdAt), date: formatDateTimeShort(copy?.createdAt) })}</p>
			{/if}
			<p class="rounded-lg border border-warning/40 bg-warning/5 p-3">{m.old_server_warning()}</p>
			{@render problem()}
		</div>
	{:else}
		<div class="flex flex-col items-center gap-3 py-6 text-center text-sm" role="status">
			<Nestor pose="work" size={96} animate />
			<p>{step === 'working' ? m.old_server_working() : m.old_server_slow()}</p>
		</div>
	{/if}

	{#snippet footer()}
		{#if step === 'where'}
			<Button variant="outline" disabled={busy} onclick={() => (open = false)}>{m.common_cancel()}</Button>
			<Button type="submit" form="old-server" disabled={busy}>
				{#if busy}<Spinner />{/if}{m.old_server_search()}
			</Button>
		{:else if step === 'found'}
			<Button variant="outline" disabled={busy} onclick={() => (step = 'where')}>{m.common_back()}</Button>
			<Button disabled={busy} onclick={bringBack}>
				{#if busy}<Spinner />{/if}{m.old_server_bring_back()}
			</Button>
		{/if}
	{/snippet}
</ResponsiveDialog.Root>

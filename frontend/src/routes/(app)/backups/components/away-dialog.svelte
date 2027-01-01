<script lang="ts">
	import { untrack } from 'svelte';
	import { toast } from 'svelte-sonner';

	import Nestor from '#lib/components/nestor/nestor.svelte';
	import { Button } from '#lib/components/ui/button/index.js';
	import { CopyButton } from '#lib/components/ui/copy-button/index.js';
	import { Input } from '#lib/components/ui/input/index.js';
	import { Label } from '#lib/components/ui/label/index.js';
	import * as ResponsiveDialog from '#lib/components/ui/responsive-dialog/index.js';
	import { Spinner } from '#lib/components/ui/spinner/index.js';
	import type { AwayCopies } from '#lib/hooks/use-away-copies.svelte.js';
	import { DownloadIcon } from '#lib/icons/index.js';
	import { m } from '#lib/paraglide/messages.js';
	import { systemBackupService } from '#lib/services/system-backup-service.js';
	import type { S3Destination } from '#lib/types/backup.js';
	import {
		emptyStorage,
		isRecoveryKey,
		isThisServer,
		placeOf,
		readRecoveryKey,
		storageErrorText,
		type StorageForm
	} from '#lib/utils/away-copies.js';
	import { downloadBlob } from '#lib/utils/browser-download.js';
	import { tryCatch } from '#lib/utils/try-catch.js';

	import StorageFields from './storage-fields.svelte';

	/** Where the guide stands: the storage, the key the person has or is given, the proof that it was noted, and the end. */
	type Step = 'place' | 'known' | 'key' | 'proof' | 'done';

	// Checking or changing the key alone skips the storage and leaves the schedules as they are.
	let { open = $bindable(false), away, keyOnly }: { open?: boolean; away: AwayCopies; keyOnly: boolean } = $props();

	let step = $state<Step>(untrack(() => (keyOnly ? 'known' : 'place')));
	let form = $state<StorageForm>({ ...emptyStorage });
	let chosen = $state(untrack(() => away.destination?.id ?? away.destinations[0]?.id ?? ''));
	let movedId = $state<string>();
	let typed = $state('');
	let key = $state('');
	let error = $state('');
	let busy = $state(false);

	const title = $derived(
		{
			place: m.away_place_title(),
			known: m.away_known_title(),
			key: m.away_key_title(),
			proof: m.away_proof_title(),
			done: m.away_done_title()
		}[step]
	);
	const place = $derived(away.destinations.find(({ id }) => id === chosen));

	async function attempt(work: () => Promise<void>) {
		error = '';
		busy = true;
		const { error: cause } = await tryCatch(work());
		busy = false;
		if (cause) error = storageErrorText(cause);
	}

	/** Whether copies of Nestor are there that this key does not open. */
	async function closedBy(candidate: string, s3DestinationId?: string) {
		const { repositories } = await systemBackupService.verifyRecoveryKey(candidate);
		return repositories.some(
			(item) =>
				item.kind === 'system' && item.status === 'invalid' && (!s3DestinationId || item.s3DestinationId === s3DestinationId)
		);
	}

	async function makeKey() {
		const { recoveryKey } = await systemBackupService.generateRecoveryKey();
		if (!away.recoveryKeyStored && (await closedBy(recoveryKey, chosen))) throw new Error(m.away_taken());
		key = recoveryKey;
		step = 'key';
	}

	function keepPlace(event: SubmitEvent) {
		event.preventDefault();
		if (!chosen && isThisServer(form.address)) {
			error = m.away_same_server();
			return;
		}
		void attempt(async () => {
			chosen ||= await away.keepStorage(form, movedId);
			if (!away.recoveryKeyStored) return makeKey();
			// Copies that the key of this Nestor does not open belong to another one.
			await systemBackupService.discover(chosen, '');
			step = 'known';
		});
	}

	function changeShare(share: S3Destination) {
		form = { ...emptyStorage, address: placeOf(share), keyId: share.accessKeyId };
		movedId = share.id;
		chosen = '';
		error = '';
	}

	async function finish(recoveryKey: string) {
		await systemBackupService.setRecoveryKey(recoveryKey);
		if (keyOnly) {
			await away.refresh();
			toast.success(m.away_key_right());
			open = false;
			return;
		}
		await away.start(chosen);
		step = 'done';
	}

	function checkKnown(event: SubmitEvent) {
		event.preventDefault();
		const known = readRecoveryKey(typed);
		if (!isRecoveryKey(known)) {
			error = m.away_key_shape();
			return;
		}
		void attempt(async () => {
			if (await closedBy(known)) throw new Error(m.away_known_wrong());
			await finish(known);
		});
	}

	function checkProof(event: SubmitEvent) {
		event.preventDefault();
		if (readRecoveryKey(typed) !== key.slice(-6)) {
			error = m.away_proof_wrong();
			return;
		}
		void attempt(() => finish(key));
	}

	function goTo(next: Step) {
		typed = '';
		error = '';
		step = next;
	}

	function download() {
		const line = (label: string, value: string) => m.away_sheet_line({ label, value });
		const lines = [
			m.away_sheet_title(),
			'',
			line(m.system_backups_recovery_key(), key),
			...(place?.kind === 'share' ? [line(m.share_address(), placeOf(place)), line(m.common_username(), place.accessKeyId)] : []),
			...(place && !place.kind
				? [
						line(m.away_address(), `${place.useSsl ? 'https' : 'http'}://${place.endpoint}`),
						line(m.away_space(), place.bucket),
						line(m.away_key_id(), place.accessKeyId)
					]
				: []),
			'',
			m.away_done_how(),
			'',
			m.away_key_text()
		];
		downloadBlob(lines.join('\r\n'), m.away_sheet_file());
	}
</script>

{#snippet problem()}
	{#if error}<p class="text-sm font-medium text-destructive" role="alert">{error}</p>{/if}
{/snippet}

{#snippet keyInput(label: string, placeholder?: string)}
	<div class="grid gap-1.5">
		<Label for="recovery-key-typed">{label}</Label>
		<Input
			id="recovery-key-typed"
			bind:value={typed}
			{placeholder}
			mono
			disabled={busy}
			autocomplete="off"
			autocapitalize="characters"
			spellcheck={false}
			data-1p-ignore
			data-lpignore="true"
		/>
	</div>
{/snippet}

<ResponsiveDialog.Root bind:open {title} contentClass="sm:max-w-xl" dismissible={!busy}>
	{#if step === 'place'}
		<form id="away-step" class="grid gap-4 py-4" onsubmit={keepPlace}>
			{#if away.destinations.length > 0}
				<div class="grid gap-1.5">
					<Label for="away-place">{m.away_place()}</Label>
					<select
						id="away-place"
						bind:value={chosen}
						disabled={busy}
						class="h-11 w-full rounded-md border border-input bg-background/60 px-3 text-sm shadow-xs outline-none focus-visible:ring-2 focus-visible:ring-ring"
					>
						{#each away.destinations as known (known.id)}
							<option value={known.id}>{placeOf(known)}</option>
						{/each}
						<option value="">{m.away_another()}</option>
					</select>
					{#if place?.kind === 'share'}
						<Button variant="link" size="inline" class="justify-self-start" disabled={busy} onclick={() => changeShare(place)}>
							{m.share_changed()}
						</Button>
					{/if}
				</div>
			{/if}
			{#if !chosen}<StorageFields bind:form choosing disabled={busy} />{/if}
			<p class="text-sm text-muted-foreground">{m.away_private()}</p>
			{@render problem()}
		</form>
	{:else if step === 'known'}
		<form id="away-step" class="grid gap-4 py-4" onsubmit={checkKnown}>
			<p class="text-sm text-muted-foreground">{m.away_known_text()}</p>
			{@render keyInput(m.system_backups_recovery_key(), 'XXXXXX-XXXXXX-…')}
			{@render problem()}
			<Button variant="link" size="inline" class="justify-self-start" disabled={busy} onclick={() => attempt(makeKey)}>
				{m.away_known_lost()}
			</Button>
		</form>
	{:else if step === 'key'}
		<div class="grid gap-4 py-4 text-sm">
			<p class="rounded-lg border border-warning/40 bg-warning/5 p-3">{m.away_key_text()}</p>
			<div class="flex items-start gap-2 rounded-lg border bg-background/60 py-3 pr-2 pl-4">
				<code class="grid min-w-0 flex-1 grid-cols-2 gap-x-4 gap-y-1 text-base tracking-wider sm:grid-cols-4">
					{#each key.split('-') as group, index (index)}<span>{group}</span>{/each}
				</code>
				<CopyButton text={key} size="icon" class="size-8 shrink-0" />
			</div>
			<p class="text-muted-foreground">
				{m.away_key_where()}
				{#if away.recoveryKeyStored}{m.away_key_replaces()}{/if}
			</p>
			<Button variant="outline" class="justify-self-start" onclick={download}>
				<DownloadIcon class="size-4" />{m.away_key_download()}
			</Button>
		</div>
	{:else if step === 'proof'}
		<form id="away-step" class="grid gap-4 py-4" onsubmit={checkProof}>
			<p class="text-sm text-muted-foreground">{m.away_proof_text()}</p>
			{@render keyInput(m.away_proof_label())}
			{@render problem()}
		</form>
	{:else}
		<div class="flex flex-col items-center gap-3 py-4 text-center text-sm">
			<Nestor pose="happy" size={96} />
			<p>{m.away_done_text()}</p>
			<p class="text-muted-foreground">{m.away_done_how()}</p>
		</div>
	{/if}

	{#snippet footer()}
		{#if step === 'done'}
			<Button onclick={() => (open = false)}>{m.common_close()}</Button>
		{:else if step === 'key'}
			<Button onclick={() => goTo('proof')}>{m.away_key_noted()}</Button>
		{:else}
			{#if step === 'proof'}
				<Button variant="outline" disabled={busy} onclick={() => goTo('key')}>{m.away_key_again()}</Button>
			{:else}
				<Button variant="outline" disabled={busy} onclick={() => (open = false)}>{m.common_cancel()}</Button>
			{/if}
			<Button type="submit" form="away-step" disabled={busy || away.saving}>
				{#if busy}<Spinner />{/if}{step === 'place' ? m.away_check() : m.common_continue()}
			</Button>
		{/if}
	{/snippet}
</ResponsiveDialog.Root>

<script lang="ts">
	import { createMutation, createQuery } from '@tanstack/svelte-query';
	import { onDestroy } from 'svelte';
	import { toast } from 'svelte-sonner';

	import { openConfirmDialog } from '#lib/components/confirm-dialog/index.js';
	import QrCode from '#lib/components/qr-code.svelte';
	import { Button } from '#lib/components/ui/button/index.js';
	import { Spinner } from '#lib/components/ui/spinner/index.js';
	import { ANDROID_APP_DOWNLOAD } from '#lib/config/downloads.js';
	import { isTouchDevice } from '#lib/hooks/is-touch-device.svelte.js';
	import { AddIcon, SmartphoneIcon } from '#lib/icons/index.js';
	import { m } from '#lib/paraglide/messages.js';
	import { queryKeys } from '#lib/query/query-keys.js';
	import { phoneService } from '#lib/services/phone-service.js';
	import type { Phone } from '#lib/types/phone.js';
	import { extractApiErrorMessage } from '#lib/utils/api.js';
	import { onThisDevice } from '#lib/utils/file-sharing.js';
	import { formatRelativeTime } from '#lib/utils/formatting.js';

	// The address of this page is the one the phone will use: « localhost » means nothing to it.
	const unreachable = onThisDevice(window.location.hostname);

	/** The code on screen, and the phones that were already linked when it was made. */
	let linking = $state<{ code: string; expiresAt: number; before: Set<string> } | null>(null);
	/** The QR code on screen brings the app to the phone instead of linking it. */
	let installing = $state(false);
	let now = $state(Date.now());
	const secondsLeft = $derived(linking ? Math.max(0, Math.round((linking.expiresAt - now) / 1000)) : 0);
	const expired = $derived(linking !== null && secondsLeft === 0);
	const ticker = setInterval(() => (now = Date.now()), 1000);
	onDestroy(() => clearInterval(ticker));

	const query = createQuery(() => ({
		queryKey: queryKeys.phones,
		queryFn: () => phoneService.list(),
		refetchInterval: linking && !expired ? 2_000 : 60_000
	}));
	const phones = $derived(query.data ?? []);

	// The code closes by itself once the phone is there.
	$effect(() => {
		const linked = linking && phones.find((phone) => !linking?.before.has(phone.id));
		if (!linked) return;
		linking = null;
		toast.success(m.phone_linked({ name: linked.name }));
	});

	const codeMutation = createMutation(() => ({
		mutationFn: () => phoneService.linkCode(),
		onSuccess: ({ code, expiresAt }) => {
			installing = false;
			now = Date.now();
			linking = { code, expiresAt: new Date(expiresAt).getTime(), before: new Set(phones.map((phone) => phone.id)) };
		},
		onError: (error) => toast.error(m.phone_link_failed(), { description: extractApiErrorMessage(error) })
	}));

	const unlinkMutation = createMutation(() => ({
		mutationFn: (phone: Phone) => phoneService.unlink(phone.id),
		onSuccess: async (_, phone) => {
			toast.success(m.phone_removed({ name: phone.name }));
			await query.refetch();
		},
		onError: (error) => toast.error(m.phone_remove_failed(), { description: extractApiErrorMessage(error) })
	}));

	function confirmUnlink(phone: Phone) {
		openConfirmDialog({
			title: m.phone_remove_title({ name: phone.name }),
			message: m.phone_remove_message(),
			confirm: { label: m.phone_remove(), destructive: true, action: () => unlinkMutation.mutate(phone) }
		});
	}

	const spaced = (code: string) => `${code.slice(0, 4)}-${code.slice(4)}`;
	const link = (code: string) => `nestor://link?url=${encodeURIComponent(window.location.origin)}&code=${code}`;

	/** On the phone itself there is nothing to scan: the app opens with the code. */
	function openApp() {
		if (linking) window.location.href = link(linking.code);
	}
</script>

<section class="space-y-5" aria-labelledby="linked-phones">
	<div class="flex flex-wrap items-start justify-between gap-3">
		<div class="min-w-0">
			<h2 id="linked-phones" class="text-base font-semibold tracking-tight sm:text-lg">{m.phones_linked()}</h2>
			<p class="mt-1 text-xs text-muted-foreground sm:text-sm">{m.phones_description()}</p>
		</div>
		{#if !linking}
			<Button
				variant="outline"
				class="shrink-0 mobile-layout:h-11 mobile-layout:w-full"
				disabled={unreachable || codeMutation.isPending || !query.isSuccess}
				onclick={() => codeMutation.mutate()}
			>
				{#if codeMutation.isPending}<Spinner />{:else}<AddIcon class="size-4" />{/if}{m.phone_link()}
			</Button>
		{/if}
	</div>

	{#if unreachable}
		<p class="rounded-xl border border-warning/40 bg-warning/5 p-3 text-sm">{m.phone_link_localhost()}</p>
	{/if}

	{#if linking}
		<div class="flex flex-wrap items-center justify-between gap-6 rounded-2xl border bg-card p-5">
			<div class="grid min-w-56 flex-1 gap-4">
				<h3 class="font-semibold">{m.phone_link()}</h3>
				{#if expired}
					<p class="text-sm text-muted-foreground">{m.phone_code_expired()}</p>
				{:else}
					<ol class="list-decimal space-y-1.5 pl-5 text-sm">
						<li>
							{m.phone_step_install()}
							{#if isTouchDevice.current}
								<a class="text-primary-text underline-offset-4 hover:underline" href={ANDROID_APP_DOWNLOAD}
									>{m.phone_app_download()}</a
								>
							{:else}
								<button
									type="button"
									class="cursor-pointer text-primary-text underline-offset-4 hover:underline"
									onclick={() => (installing = !installing)}
									>{installing ? m.phone_app_installed() : m.phone_app_download()}</button
								>
							{/if}
						</li>
						<li>{m.phone_step_scan()}</li>
						<li>{m.phone_step_aim()}</li>
					</ol>
					<div>
						<p class="text-sm text-muted-foreground">{m.phone_type_code({ address: window.location.origin })}</p>
						<p class="mt-1 font-mono text-2xl font-semibold tracking-wider text-primary-text select-all">
							{spaced(linking.code)}
						</p>
					</div>
					<p class="text-xs text-muted-foreground tabular-nums">
						{m.phone_code_remaining({
							minutes: Math.floor(secondsLeft / 60),
							seconds: String(secondsLeft % 60).padStart(2, '0')
						})}
					</p>
				{/if}
				<div class="flex flex-wrap gap-2">
					{#if !expired && isTouchDevice.current}
						<Button size="sm" class="mobile-layout:h-11" onclick={openApp}>{m.phone_link_this_one()}</Button>
					{/if}
					{#if expired}
						<Button size="sm" class="mobile-layout:h-11" disabled={codeMutation.isPending} onclick={() => codeMutation.mutate()}>
							{#if codeMutation.isPending}<Spinner />{/if}{m.phone_new_code()}
						</Button>
					{/if}
					<Button size="sm" variant="ghost" class="mobile-layout:h-11" onclick={() => (linking = null)}>{m.common_close()}</Button
					>
				</div>
			</div>
			{#if !expired}
				<figure class="grid w-52 gap-3">
					{#if installing}
						<QrCode value={ANDROID_APP_DOWNLOAD} label={m.phone_app_qr_label()} size={208} />
					{:else}
						<QrCode value={link(linking.code)} label={m.phone_qr_label()} size={208} />
					{/if}
					<figcaption class="text-center text-xs text-muted-foreground">
						{installing ? m.phone_app_qr_hint() : m.phone_qr_hint()}
					</figcaption>
				</figure>
			{/if}
		</div>
	{/if}

	<div class="overflow-hidden rounded-xl border border-border/70 bg-card/10">
		{#if query.isPending}
			<div class="p-6 text-center text-sm text-muted-foreground">{m.common_loading()}</div>
		{:else if query.isError && phones.length === 0}
			<div class="p-6 text-center text-sm text-destructive">{extractApiErrorMessage(query.error)}</div>
		{:else if phones.length === 0}
			<div class="p-6 text-center text-sm text-muted-foreground">
				<SmartphoneIcon class="mx-auto mb-2 size-8 opacity-40" />
				{m.phones_empty()}
			</div>
		{:else}
			<ul class="divide-y divide-border/60">
				{#each phones as phone (phone.id)}
					<li class="flex items-center gap-3 px-4 py-3">
						<span class="grid size-10 shrink-0 place-items-center rounded-xl bg-primary/10 text-primary-text">
							<SmartphoneIcon class="size-5" />
						</span>
						<div class="min-w-0 flex-1">
							<p class="truncate text-sm font-medium">{phone.name}</p>
							<p class="text-xs text-muted-foreground">
								{phone.seenAt ? m.remote_device_seen({ when: formatRelativeTime(phone.seenAt) }) : m.phone_never_seen()}
							</p>
						</div>
						<Button
							variant="outline"
							size="sm"
							class="shrink-0 mobile-layout:h-11"
							disabled={unlinkMutation.isPending}
							onclick={() => confirmUnlink(phone)}
						>
							{m.phone_remove()}
						</Button>
					</li>
				{/each}
			</ul>
		{/if}
	</div>
</section>

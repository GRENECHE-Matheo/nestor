<script lang="ts">
	import { resolve } from '$app/paths';

	import Nestor from '#lib/components/nestor/nestor.svelte';
	import Problem from '#lib/components/plain-problem.svelte';
	import QrCode from '#lib/components/qr-code.svelte';
	import { Button, buttonVariants } from '#lib/components/ui/button/index.js';
	import { Label } from '#lib/components/ui/label/index.js';
	import { Spinner } from '#lib/components/ui/spinner/index.js';
	import { Switch } from '#lib/components/ui/switch/index.js';
	import { UseClipboard } from '#lib/hooks/use-clipboard.svelte.js';
	import { AlertIcon, CheckIcon, CopyIcon, ExternalLinkIcon, UsersIcon } from '#lib/icons/index.js';
	import { m } from '#lib/paraglide/messages.js';
	import type { RemoteAccess } from '#lib/types/remote-access.js';
	import { cn } from '#lib/utils.js';
	import { formatRelativeTime } from '#lib/utils/formatting.js';
	import { signInEndsSoon } from '#lib/utils/remote-access.js';

	import Devices from './devices.svelte';
	import OpenLink from './open-link.svelte';

	let {
		access,
		busy,
		onApps,
		onRenew,
		onTurnOff
	}: {
		access: RemoteAccess;
		busy: boolean;
		onApps: (apps: boolean) => void;
		onRenew: () => void;
		onTurnOff: () => void;
	} = $props();

	const machinesUrl = 'https://login.tailscale.com/admin/machines';

	const clipboard = new UseClipboard({ delay: 2000 });
	const address = $derived(access.address ?? '');
	const card = 'rounded-2xl border bg-card mobile-layout:rounded-3xl mobile-layout:border-0';
</script>

<section
	class="flex flex-col gap-5 rounded-2xl border border-primary/20 bg-linear-to-r from-primary/10 to-card/60 p-5 sm:flex-row sm:items-center mobile-layout:rounded-3xl mobile-layout:border-0"
	aria-labelledby="remote-ready"
>
	<div class="grid min-w-0 flex-1 gap-4">
		<div class="flex items-center gap-4">
			<Nestor pose="happy" size={76} animate="hover" class="shrink-0" />
			<div class="grid min-w-0 gap-1">
				<h2 id="remote-ready" class="text-lg font-semibold">{m.remote_ready_title()}</h2>
				<p class="text-sm text-muted-foreground">{m.remote_ready_text()}</p>
			</div>
		</div>
		<p class="rounded-xl border bg-background/60 px-3 py-2.5 font-mono text-sm break-all select-all">{address}</p>
		<div class="flex flex-wrap gap-2">
			<Button class="mobile-layout:h-11 mobile-layout:flex-1" onclick={() => clipboard.copy(address)}>
				{#if clipboard.status === 'success'}
					<CheckIcon class="size-4" />{m.common_copied()}
				{:else if clipboard.status === 'failure'}
					{m.common_copy_failed()}
				{:else}
					<CopyIcon class="size-4" />{m.remote_copy_address()}
				{/if}
			</Button>
			<a
				href={address}
				target="_blank"
				rel="external noopener noreferrer"
				class={cn(buttonVariants({ variant: 'outline' }), 'mobile-layout:h-11')}
			>
				{m.open()}<ExternalLinkIcon class="size-4" />
			</a>
		</div>
	</div>
	<div class="shrink-0 mobile-layout:hidden"><QrCode value={address} label={m.remote_address_code()} size={148} /></div>
</section>

{#if access.problem}<Problem text={m.remote_trouble()} details={access.problem} />{/if}

{#if signInEndsSoon(access) || access.actionUrl}
	<section class="grid gap-2 rounded-2xl border border-warning/40 bg-warning/10 p-4 sm:p-5">
		<h2 class="flex items-center gap-2 font-semibold">
			<AlertIcon class="size-5 shrink-0 text-warning" />
			{m.remote_expires({ when: formatRelativeTime(access.expiresAt) })}
		</h2>
		{#if access.actionUrl}
			<OpenLink url={access.actionUrl} label={m.remote_sign_in()} text={m.remote_expires_text()} />
		{:else}
			<p class="text-sm text-muted-foreground">{m.remote_expires_text()}</p>
			<Button class="mt-1 justify-self-start mobile-layout:h-11" disabled={busy} onclick={onRenew}>
				{#if busy}<Spinner />{/if}{m.remote_renew()}
			</Button>
		{/if}
		<p class="text-sm text-muted-foreground">
			{m.remote_expires_never()}
			<a
				class="text-primary-text underline underline-offset-4"
				href={machinesUrl}
				target="_blank"
				rel="external noopener noreferrer">{m.remote_machines()}</a
			>
		</p>
	</section>
{/if}

<Devices {access} />

<div class="divide-y {card}">
	<div class="grid gap-3 p-4 sm:p-5">
		<div class="flex items-center justify-between gap-4">
			<div class="grid gap-0.5">
				<Label for="remote-apps">{m.remote_apps()}</Label>
				<p id="remote-apps-text" class="text-sm text-muted-foreground">{m.remote_apps_text()}</p>
			</div>
			<Switch
				id="remote-apps"
				aria-describedby="remote-apps-text"
				checked={access.apps}
				disabled={busy}
				onCheckedChange={onApps}
			/>
		</div>
		{#if access.appsBlocked}
			<div class="flex gap-2 rounded-xl bg-warning/10 p-3 text-sm" role="status">
				<AlertIcon class="mt-0.5 size-4 shrink-0 text-warning" />
				<p><span class="font-medium">{m.remote_apps_blocked()}.</span> {m.remote_apps_blocked_text()}</p>
			</div>
		{/if}
	</div>
	<div class="flex flex-wrap items-center justify-between gap-4 p-4 sm:p-5">
		<div class="grid min-w-0 flex-1 basis-64 gap-0.5">
			<h2 class="text-sm font-medium">{m.remote_share()}</h2>
			<p class="text-sm text-muted-foreground">{m.remote_share_text()}</p>
			{#if access.apps}<p class="text-sm text-muted-foreground">{m.remote_share_apps()}</p>{/if}
		</div>
		<div class="flex gap-2">
			<a
				href={machinesUrl}
				target="_blank"
				rel="external noopener noreferrer"
				class={cn(buttonVariants({ variant: 'outline' }), 'mobile-layout:h-11')}
			>
				{m.remote_share_invite()}<ExternalLinkIcon class="size-4" />
			</a>
			<Button variant="outline" class="mobile-layout:h-11" href={resolve('/(app)/accounts')}>
				<UsersIcon class="size-4" />{m.accounts_title()}
			</Button>
		</div>
	</div>
	<div class="flex flex-wrap items-center justify-between gap-4 p-4 sm:p-5">
		<div class="grid min-w-0 flex-1 basis-64 gap-0.5">
			<h2 class="text-sm font-medium">{m.remote_turn_off()}</h2>
			<p class="text-sm text-muted-foreground">{m.remote_turn_off_text()}</p>
		</div>
		<Button variant="outline" class="mobile-layout:h-11" disabled={busy} onclick={onTurnOff}>{m.remote_turn_off()}</Button>
	</div>
</div>
<p class="text-center text-sm text-muted-foreground">{m.remote_public_name()}</p>

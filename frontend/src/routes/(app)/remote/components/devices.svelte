<script lang="ts">
	import Step from '#lib/components/guide-step.svelte';
	import QrCode from '#lib/components/qr-code.svelte';
	import { Button, buttonVariants } from '#lib/components/ui/button/index.js';
	import { AddIcon, ComputerIcon, ExternalLinkIcon, SmartphoneIcon, TvIcon } from '#lib/icons/index.js';
	import { m } from '#lib/paraglide/messages.js';
	import type { RemoteAccess, RemoteDevice } from '#lib/types/remote-access.js';
	import { cn } from '#lib/utils.js';
	import { formatRelativeTime } from '#lib/utils/formatting.js';

	let { access }: { access: RemoteAccess } = $props();

	const downloadPage = 'https://tailscale.com/download';
	const downloads = [
		{ label: 'iPhone, iPad', url: 'https://apps.apple.com/app/tailscale/id1470499037' },
		{ label: 'Android', url: 'https://play.google.com/store/apps/details?id=com.tailscale.ipn' },
		{ label: m.remote_computer(), url: downloadPage }
	];

	// The steps close by themselves once one more device is there.
	let askedWith = $state(0);
	const adding = $derived(askedWith === access.devices.length);

	function iconOf(device: RemoteDevice) {
		const os = device.os.toLowerCase();
		if (os === 'ios' || os === 'android') return SmartphoneIcon;
		return os === 'tvos' ? TvIcon : ComputerIcon;
	}

	function seen(device: RemoteDevice) {
		if (device.online) return m.common_online();
		return device.lastSeen ? m.remote_device_seen({ when: formatRelativeTime(device.lastSeen) }) : m.common_offline();
	}
</script>

<section class="flex flex-col gap-3" aria-labelledby="remote-devices">
	<div class="flex flex-wrap items-end justify-between gap-3">
		<div class="min-w-0">
			<h2 id="remote-devices" class="font-semibold">{m.remote_devices()}</h2>
			<p class="text-sm break-words text-muted-foreground">
				{access.devices.length > 0 ? m.remote_devices_account({ account: access.account ?? '' }) : m.remote_devices_none()}
			</p>
		</div>
		{#if !adding}
			<Button
				variant="outline"
				class="mobile-layout:h-11 mobile-layout:w-full"
				onclick={() => (askedWith = access.devices.length)}
			>
				<AddIcon class="size-4" />{m.remote_add_device()}
			</Button>
		{/if}
	</div>

	{#if adding}
		<ol class="divide-y overflow-hidden rounded-2xl border bg-card mobile-layout:rounded-3xl mobile-layout:border-0">
			<Step number={1} title={m.remote_add_install()} text={m.remote_add_install_text()}>
				<div class="mt-3 flex flex-wrap items-center gap-x-8 gap-y-4">
					<div class="flex flex-wrap gap-2">
						{#each downloads as { label, url } (url)}
							<a
								href={url}
								target="_blank"
								rel="external noopener noreferrer"
								class={cn(buttonVariants({ variant: 'outline' }), 'mobile-layout:h-11')}
							>
								{label}<ExternalLinkIcon class="size-4" />
							</a>
						{/each}
					</div>
					<div class="flex items-center gap-3 mobile-layout:hidden">
						<QrCode value={downloadPage} label={m.remote_link_code()} size={112} />
						<p class="max-w-36 text-sm text-muted-foreground">{m.remote_scan_instead()}</p>
					</div>
				</div>
			</Step>
			<Step number={2} title={m.remote_add_account()} text={access.account} />
			<Step number={3} title={m.remote_add_open()} text={m.remote_add_open_text()} />
		</ol>
	{/if}

	{#if access.devices.length > 0}
		<ul class="divide-y overflow-hidden rounded-2xl border bg-card mobile-layout:rounded-3xl mobile-layout:border-0">
			{#each access.devices as device, index (`${device.name}-${index}`)}
				{@const Icon = iconOf(device)}
				<li class="flex items-center gap-3 p-4">
					<span class="grid size-10 shrink-0 place-items-center rounded-xl bg-primary/10 text-primary-text">
						<Icon class="size-5" />
					</span>
					<div class="min-w-0 flex-1">
						<p class="truncate font-medium">{device.name}</p>
						<p class="text-sm text-muted-foreground">{seen(device)}</p>
					</div>
					<span class={cn('size-2.5 shrink-0 rounded-full', device.online ? 'bg-success' : 'bg-muted-foreground/40')}></span>
				</li>
			{/each}
		</ul>
	{/if}
</section>

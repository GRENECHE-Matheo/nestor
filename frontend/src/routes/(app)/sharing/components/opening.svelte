<script lang="ts">
	import { page } from '$app/state';

	import Step from '#lib/components/guide-step.svelte';
	import { Button } from '#lib/components/ui/button/index.js';
	import * as Tabs from '#lib/components/ui/tabs/index.js';
	import { UseClipboard } from '#lib/hooks/use-clipboard.svelte.js';
	import { CheckIcon, CopyIcon } from '#lib/icons/index.js';
	import { m } from '#lib/paraglide/messages.js';
	import { shareAddresses } from '#lib/utils/file-sharing.js';

	let { port }: { port: number } = $props();

	type Device = 'windows' | 'mac' | 'iphone' | 'android' | 'linux';
	const DEVICES: { id: Device; label: string }[] = [
		{ id: 'windows', label: 'Windows' },
		{ id: 'mac', label: 'Mac' },
		{ id: 'iphone', label: 'iPhone' },
		{ id: 'android', label: 'Android' },
		{ id: 'linux', label: 'Linux' }
	];

	function thisDevice(): Device {
		const agent = navigator.userAgent;
		// An iPad says it is a Mac.
		if (/iPhone|iPad/.test(agent) || (/Mac/.test(agent) && navigator.maxTouchPoints > 1)) return 'iphone';
		if (/Android/.test(agent)) return 'android';
		if (/Mac/.test(agent)) return 'mac';
		return /Linux/.test(agent) ? 'linux' : 'windows';
	}

	let device = $state<Device>(thisDevice());
	const clipboard = new UseClipboard({ delay: 2000 });
	const addresses = $derived(shareAddresses(page.url.hostname, port));

	const GUIDES: Record<Device, { open: string; openText?: string; signInText: string }> = {
		windows: { open: m.sharing_open_windows(), signInText: m.sharing_sign_in_windows() },
		mac: { open: m.sharing_open_mac(), signInText: m.sharing_sign_in_mac() },
		iphone: { open: m.sharing_open_iphone(), signInText: m.sharing_sign_in_iphone() },
		android: { open: m.sharing_open_android(), openText: m.sharing_open_android_text(), signInText: m.sharing_sign_in_android() },
		linux: { open: m.sharing_open_linux(), signInText: m.sharing_sign_in_linux() }
	};
</script>

<section class="flex flex-col gap-3" aria-labelledby="sharing-open">
	<h2 id="sharing-open" class="font-semibold">{m.sharing_open()}</h2>
	<Tabs.Root bind:value={() => device, (value) => (device = value as Device)}>
		<Tabs.List class="w-full sm:w-fit" aria-label={m.sharing_open()}>
			{#each DEVICES as { id, label } (id)}
				<Tabs.Trigger value={id} class="flex-1 mobile-layout:min-h-10">{label}</Tabs.Trigger>
			{/each}
		</Tabs.List>
		{#each DEVICES as { id } (id)}
			{@const guide = GUIDES[id]}
			{@const address = id === 'windows' ? addresses.windows : addresses.others}
			<Tabs.Content value={id} class="mt-3">
				<ol class="divide-y overflow-hidden rounded-2xl border bg-card mobile-layout:rounded-3xl mobile-layout:border-0">
					<Step number={1} title={guide.open} text={guide.openText}>
						<div class="mt-2 flex flex-wrap items-center gap-2">
							<code class="min-w-0 rounded-lg bg-muted px-3 py-2 text-sm break-all select-all">{address}</code>
							<Button variant="outline" class="mobile-layout:h-10" onclick={() => clipboard.copy(address)}>
								{#if clipboard.status === 'success'}
									<CheckIcon class="size-4" />{m.common_copied()}
								{:else if clipboard.status === 'failure'}
									{m.common_copy_failed()}
								{:else}
									<CopyIcon class="size-4" />{m.common_copy()}
								{/if}
							</Button>
						</div>
						{#if addresses.here}
							<p class="mt-1 text-sm text-muted-foreground">{m.sharing_address_here()}</p>
						{:else if addresses.doubtful}
							<p class="mt-1 text-sm text-muted-foreground">{m.sharing_address_doubtful()}</p>
						{/if}
						{#if id === 'windows' && port !== 445}
							<p class="mt-1 text-sm text-muted-foreground">{m.sharing_port_windows({ port })}</p>
						{/if}
					</Step>
					<Step number={2} title={m.sharing_sign_in()} text={guide.signInText} />
					{#if id === 'windows'}
						<Step number={3} title={m.sharing_keep_windows()} text={m.sharing_keep_windows_text()} />
					{/if}
				</ol>
			</Tabs.Content>
		{/each}
	</Tabs.Root>
</section>

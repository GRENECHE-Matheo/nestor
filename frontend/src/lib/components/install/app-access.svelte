<script lang="ts">
	import { createQuery } from '@tanstack/svelte-query';

	import Nestor from '#lib/components/nestor/nestor.svelte';
	import { Button, buttonVariants } from '#lib/components/ui/button/index.js';
	import { CopyButton } from '#lib/components/ui/copy-button/index.js';
	import { Input } from '#lib/components/ui/input/index.js';
	import { ExternalLinkIcon, SettingsIcon } from '#lib/icons/index.js';
	import { m } from '#lib/paraglide/messages.js';
	import { getLocale } from '#lib/paraglide/runtime.js';
	import { installService } from '#lib/services/install-service.js';
	import userStore from '#lib/stores/user-store.svelte.js';
	import type { InstallCredentials } from '#lib/types/install.js';
	import { interfaceMode } from '#lib/utils/interface-mode.svelte.js';

	import AppCredentials from './app-credentials.svelte';
	import AppPanel from './app-panel.svelte';

	let {
		name,
		url,
		setupUrl,
		containerId,
		dnsPort,
		pages = [],
		fresh = false
	}: {
		name: string;
		url?: string;
		setupUrl?: string;
		containerId?: string;
		dnsPort?: number;
		pages?: string[];
		fresh?: boolean;
	} = $props();

	function web(value?: string) {
		if (!value || !URL.canParse(value)) return;
		const address = new URL(value);
		if (
			!['https:', 'http:'].includes(address.protocol) ||
			address.username ||
			address.password ||
			address.origin === location.origin
		)
			return;
		return address.href;
	}

	let selected = $state('');
	let username = $state('admin');
	let credentials = $state<InstallCredentials>();
	let creating = $state(false);
	let created = $state(false);
	let failed = $state(false);

	const dashboard = $derived(web(url));
	const first = $derived(web(setupUrl));
	const quick = $derived(!!first && !!dashboard && first !== dashboard && !!containerId && !!userStore.current?.isGlobalAdmin);
	const adguard = createQuery(() => ({
		queryKey: ['install', 'adguard', containerId],
		queryFn: () => installService.adGuard(containerId!),
		enabled: quick && !created,
		retry: 1,
		retryDelay: 1200,
		refetchOnWindowFocus: false,
		staleTime: 0
	}));
	const configured = $derived(created || adguard.data?.configured === true);
	const wizard = $derived(!!first && !configured);
	const main = $derived(wizard ? first : dashboard);
	const others = $derived([
		...new Set([dashboard, ...pages.map(web)].filter((addr): addr is string => !!addr && addr !== main && addr !== first))
	]);
	const label = $derived.by(() => {
		if (wizard) return m.install_setup();
		return fresh ? m.finish_setup() : m.configure_here();
	});
	const desktop = typeof window !== 'undefined' && '__TAURI_INTERNALS__' in window;

	async function configure() {
		if (!quick || creating || !containerId || configured) return;
		creating = true;
		failed = false;
		try {
			const result = await installService.adGuard(containerId, { username, language: getLocale() === 'fr' ? 'fr' : 'en' });
			credentials = result.credentials;
			created = !!credentials;
			failed = !credentials;
		} catch {
			failed = true;
			await adguard.refetch();
		} finally {
			creating = false;
		}
	}
	function close() {
		selected = '';
		if (quick && !created) void adguard.refetch();
	}
</script>

{#if main}
	<section class="grid min-w-0 gap-3">
		{#if wizard && quick && adguard.data && !configured}
			<div class="grid gap-3 rounded-xl border border-primary/20 bg-primary/5 p-3">
				<div class="flex items-center gap-3">
					<Nestor size={50} pose="wave" />
					<div class="grid gap-1">
						<h3 class="text-sm font-semibold">{m.first_admin()}</h3>
						<p class="text-xs text-muted-foreground">{m.adguard_setup_hint()}</p>
					</div>
				</div>
				<form
					class="grid gap-2"
					onsubmit={(e) => {
						e.preventDefault();
						void configure();
					}}
				>
					<label class="grid gap-1.5 text-xs font-medium"
						>{m.install_username()}
						<Input required maxlength={32} autocomplete="off" disabled={creating} bind:value={username} />
					</label>
					<Button type="submit" disabled={creating || !/^[a-zA-Z0-9][a-zA-Z0-9_.-]{0,31}$/.test(username)}
						>{creating ? m.common_loading() : m.create_my_account()}</Button
					>
				</form>
			</div>
		{/if}
		{#if failed}<p class="text-sm text-warning" role="alert">{m.setup_unavailable()}</p>{/if}
		{#if credentials}
			<AppCredentials
				{credentials}
				onSaved={() => {
					credentials = undefined;
					void adguard.refetch();
				}}
			/>
		{/if}
		{#if first && dnsPort && dnsPort !== 53}
			<p class="text-xs text-warning">{m.dns_port_moved({ port: String(dnsPort) })}</p>
		{/if}
		<div class="flex min-w-0 gap-2">
			<Button
				class="min-w-0 flex-1"
				variant={wizard && quick && adguard.data ? 'outline' : 'default'}
				disabled={creating}
				onclick={() => (selected = main ?? '')}
			>
				<SettingsIcon class="size-4 shrink-0" />
				<span class="truncate">{label}</span>
			</Button>
			<a
				href={main}
				class={buttonVariants({ size: 'icon', variant: 'outline' })}
				target={desktop ? '_self' : '_blank'}
				rel="external noopener noreferrer"
				title={m.open_browser()}
				aria-label={m.open_browser()}
			>
				<ExternalLinkIcon class="size-4" />
			</a>
		</div>
		{#if !interfaceMode.simple || fresh}
			<div class="flex min-w-0 items-center gap-2 text-xs text-muted-foreground">
				<span class="min-w-0 flex-1 truncate font-mono select-all">{main}</span>
				<CopyButton text={main} size="icon" class="size-7" />
			</div>
		{/if}
		{#if others.length}
			<details class="text-xs">
				<summary class="cursor-pointer font-medium text-muted-foreground hover:text-foreground">{m.other_pages()}</summary>
				<div class="mt-1 grid min-w-0 gap-1">
					{#each others as other (other)}
						<Button variant="ghost" size="sm" class="min-w-0 justify-start" onclick={() => (selected = other)}>
							{other === dashboard ? m.install_dashboard() : ''}
							{new URL(other).host}
						</Button>
					{/each}
				</div>
			</details>
		{/if}
	</section>
{/if}
{#if selected}
	<AppPanel url={selected} {name} onClose={close} />
{/if}

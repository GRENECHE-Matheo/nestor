<script lang="ts">
	import { onMount } from 'svelte';
	import { toast } from 'svelte-sonner';

	import Nestor from '#lib/components/nestor/nestor.svelte';
	import { Badge } from '#lib/components/ui/badge/index.js';
	import { Button } from '#lib/components/ui/button/index.js';
	import { CopyButton } from '#lib/components/ui/copy-button/index.js';
	import { Input } from '#lib/components/ui/input/index.js';
	import * as ResponsiveDialog from '#lib/components/ui/responsive-dialog/index.js';
	import { GitBranchIcon, ExternalLinkIcon } from '#lib/icons/index.js';
	import { m } from '#lib/paraglide/messages.js';
	import { APIError } from '#lib/services/api-service.js';
	import { installService } from '#lib/services/install-service.js';
	import type { ForgeStatus, InstallCredentials, ForgeRepo } from '#lib/types/install.js';
	import { extractApiErrorMessage } from '#lib/utils/api.js';

	let status = $state<ForgeStatus>();
	let error = $state('');
	let problem = $state('');
	let loading = $state(false);
	let busy = $state(false);
	let setup = $state(false);
	let create = $state(false);
	let credentials = $state<InstallCredentials>();
	let installing = $state(false);
	let page = $state(1);
	let host = $state('');
	let domain = $state(false);
	let address = $state('');
	let https = $state(false);
	let name = $state('');
	let visible = $state(false);
	let reveal = $state(false);
	let created = $state<ForgeRepo>();
	let active = true;
	const base = $derived(
		address
			.trim()
			.toLowerCase()
			.replace(/^https:\/\//, '')
			.replace(/\/+$/, '')
	);
	const prefix = $derived(base.endsWith('/git'));
	const auto = $derived(domain && https && !prefix && !status?.webProxy);
	const target = typeof window !== 'undefined' && '__TAURI_INTERNALS__' in window ? '_self' : '_blank';
	const valid = $derived(
		/^[a-zA-Z0-9][a-zA-Z0-9._-]{0,63}$/.test(name.trim()) && !name.includes('..') && !name.trim().toLowerCase().endsWith('.git')
	);

	onMount(() => {
		const hostname = window.location.hostname;
		if (/^\d+\.\d+\.\d+\.\d+$/.test(hostname)) host = hostname;
		if (hostname === 'localhost') host = '127.0.0.1';
		void refresh(1);
		return () => {
			active = false;
		};
	});

	async function refresh(next: number) {
		loading = true;
		error = '';
		try {
			const result = await installService.forge(next);
			if (!active) return;
			if (result.job) {
				await follow(result.job);
				return;
			}
			status = result;
			page = next;
		} catch (e) {
			error = m.git_not_ready() + ' ' + extractApiErrorMessage(e);
		} finally {
			loading = false;
		}
	}

	async function follow(id: string) {
		installing = true;
		try {
			while (active) {
				await new Promise((resolve) => setTimeout(resolve, 1500));
				if (!active) return;
				const job = await installService.job(id);
				if (job.state === 'failed') {
					error = job.error || m.git_not_ready();
					return;
				}
				if (job.state === 'done') {
					reveal = false;
					credentials = job.credentials;
					await refresh(1);
					return;
				}
			}
		} catch (e) {
			error = extractApiErrorMessage(e);
		} finally {
			installing = false;
		}
	}

	async function install(event: SubmitEvent) {
		event.preventDefault();
		if (busy) return;
		problem = '';
		busy = true;
		try {
			const job = await installService.installForge({
				host: host.trim(),
				address: domain ? 'https://' + base : undefined,
				https: auto
			});
			setup = false;
			await follow(job.id);
		} catch (e) {
			if (e instanceof APIError && e.status === 409) problem = m.git_ports_busy();
			else if (e instanceof APIError && e.status === 400) problem = m.git_bad_address();
			else problem = extractApiErrorMessage(e);
		} finally {
			busy = false;
		}
	}

	async function submit(event: SubmitEvent) {
		event.preventDefault();
		if (!valid || busy) return;
		busy = true;
		problem = '';
		try {
			created = await installService.createHostedRepo(name.trim(), visible);
			create = false;
			toast.success(m.git_repo_created());
			await refresh(1);
		} catch (e) {
			if (e instanceof APIError && e.status === 409) problem = m.git_name_taken();
			else problem = extractApiErrorMessage(e);
		} finally {
			busy = false;
		}
	}
</script>

{#snippet row(repo: ForgeRepo)}
	<div
		class="flex min-w-0 flex-wrap items-center justify-between gap-2 rounded-xl border border-border/70 bg-background/30 px-3 py-2"
	>
		<div class="grid min-w-0 flex-1 gap-1">
			<div class="flex flex-wrap items-center gap-2">
				<a
					href={repo.url}
					{target}
					rel="external noopener noreferrer"
					class="inline-flex min-w-0 items-center gap-2 text-sm font-medium hover:text-primary"
					><GitBranchIcon class="size-4 shrink-0 text-primary" /><span class="truncate">{repo.name}</span><ExternalLinkIcon
						class="size-3 shrink-0"
					/></a
				>
				<Badge variant={repo.private ? 'gray' : 'default'}>{repo.private ? m.git_private() : m.git_public()}</Badge>
			</div>
			<span class="truncate font-mono text-xs text-muted-foreground select-all">{repo.url}.git</span>
		</div>
		<CopyButton text={repo.url + '.git'} size="icon" />
	</div>
{/snippet}

<section class="mb-6 grid min-w-0 gap-4 rounded-2xl border border-primary/20 bg-primary/5 p-4">
	<div class="flex flex-wrap items-center gap-3">
		<Nestor size={52} pose={installing ? 'work' : 'wave'} />
		<div class="min-w-0 flex-1 basis-52">
			<h2 class="font-semibold">{m.git_on_server()}</h2>
			{#if installing}<p role="status" class="text-sm">{m.git_admin_first()}</p>
			{:else if status?.address}
				<a
					class="inline-flex max-w-full items-center gap-2 text-sm text-primary hover:underline"
					href={status.address}
					title={m.git_open_site()}
					{target}
					rel="external noopener noreferrer"><span class="truncate">{status.address}</span><ExternalLinkIcon class="size-3" /></a
				>
			{:else if status}<p class="max-w-2xl text-sm text-muted-foreground">{m.git_install_intro()}</p>
			{:else if loading}<p role="status">{m.common_loading()}</p>{/if}
		</div>
		{#if !installing && !error && status}
			{#if status.address}
				<Button
					disabled={busy || loading}
					onclick={() => {
						name = '';
						visible = false;
						problem = '';
						create = true;
					}}>{m.git_new_repo()}</Button
				>
			{:else}
				<Button
					disabled={busy || loading}
					onclick={() => {
						problem = '';
						domain = false;
						https = false;
						setup = true;
					}}>{m.install_git_server()}</Button
				>
			{/if}
		{/if}
	</div>
	{#if credentials}
		<div class="grid gap-2 rounded-xl border bg-card p-3 text-sm">
			<strong>{m.install_credentials()}</strong>
			<div class="flex items-center gap-2">{m.common_username()} <code>{credentials.username}</code></div>
			<div class="flex flex-wrap items-center gap-2">
				{m.common_password()} <code class="break-all">{reveal ? credentials.password : '••••••••'}</code><Button
					size="sm"
					variant="ghost"
					onclick={() => (reveal = !reveal)}>{reveal ? m.common_hide() : m.common_show()}</Button
				><CopyButton text={credentials.password} />
			</div>
			<p class="text-muted-foreground">{m.install_credentials_hint()}</p>
			<Button class="justify-self-start" variant="outline" onclick={() => (credentials = undefined)}
				>{m.git_account_saved()}</Button
			>
		</div>
	{/if}
	{#if error}
		<div class="flex flex-wrap items-center gap-2">
			<p role="alert" class="flex-1 text-sm break-words">{error}</p>
			<Button variant="outline" disabled={loading || busy} onclick={() => refresh(page)}>{m.common_retry()}</Button>
		</div>
	{:else if status?.address && !installing}
		{#if status.address !== status.local && status.local}
			<div class="grid gap-1 rounded-xl bg-muted/50 p-3 text-xs">
				<div class="flex flex-wrap items-center gap-2">
					{m.git_local_target()} <code>{status.local}</code><CopyButton text={status.local} class="size-6" />
				</div>
				<p>{m.git_route_pending()}</p>
				{#if status.address.endsWith('/git')}<p>{m.git_prefix_note()}</p>{:else if !status.https && status.webProxy === 'nginx'}<p
					>
						{m.git_nginx_steps({ address: status.address, local: status.local })}
					</p>{:else if !status.https}<p>{m.git_proxy_note()}</p>{/if}
			</div>
		{/if}
		<div class="grid min-w-0 gap-2 md:grid-cols-2">
			{#if created && page === 1 && !status.projects.some((item) => item.url === created?.url)}{@render row(created)}{/if}
			{#each status.projects as repo (repo.url)}{@render row(repo)}{/each}
		</div>
		<div class="flex flex-wrap items-center gap-2">
			<p class="min-w-0 flex-1 basis-48 text-xs text-muted-foreground">{m.git_manage_help()}</p>
			{#if page > 1}<Button variant="outline" size="sm" disabled={loading} onclick={() => refresh(page - 1)}
					>{m.common_previous()}</Button
				>{/if}
			{#if status.projects.length === 20}<Button variant="outline" size="sm" disabled={loading} onclick={() => refresh(page + 1)}
					>{m.common_next()}</Button
				>{/if}
			<Button
				variant="ghost"
				size="sm"
				disabled={loading}
				onclick={() => {
					created = undefined;
					void refresh(page);
				}}>{m.common_refresh()}</Button
			>
		</div>
	{/if}
</section>
<h2 class="mb-3 text-base font-semibold">{m.git_linked()}</h2>

<ResponsiveDialog.Root bind:open={setup} title={m.install_git_server()} dismissible={!busy} contentClass="sm:max-w-lg">
	<form class="grid min-w-0 gap-4 pb-2 text-sm" onsubmit={install}>
		<div class="grid grid-cols-2 gap-2">
			<Button
				type="button"
				disabled={busy}
				variant={domain ? 'outline' : 'default'}
				aria-pressed={!domain}
				onclick={() => (domain = false)}>{m.git_local_only()}</Button
			>
			<Button
				type="button"
				disabled={busy}
				variant={domain ? 'default' : 'outline'}
				aria-pressed={domain}
				onclick={() => (domain = true)}>{m.git_with_domain()}</Button
			>
		</div>
		{#if domain}
			<label class="grid gap-1"
				>{m.git_domain_address()}<Input
					bind:value={address}
					required
					disabled={busy}
					placeholder="git.example.com"
					maxlength={270}
				/></label
			>
			<p class="text-xs text-muted-foreground">{m.git_domain_help()}</p>
			{#if prefix}<p>{m.git_prefix_note()}</p>
			{:else if status?.webProxy}<p class="rounded-xl bg-muted/60 p-3 text-sm">
					{status.webProxy === 'nginx' ? m.git_nginx_found() : m.git_proxy_busy()}
				</p>
			{:else}
				<label class="flex items-center gap-2 font-medium"
					><input
						type="checkbox"
						class="size-4 accent-primary"
						disabled={busy}
						bind:checked={https}
					/>{m.git_enable_https()}</label
				>
				<p class="text-xs" class:text-warning={auto}>{auto ? m.git_https_note() : m.git_proxy_note()}</p>
			{/if}
		{/if}
		<label class="grid gap-1"
			>{m.git_local_address()}<Input
				bind:value={host}
				required
				disabled={busy}
				maxlength={64}
				placeholder="192.168.1.50"
			/></label
		>
		<p class="text-xs text-muted-foreground">{m.git_address_tip()} {m.git_local_note()}</p>
		{#if problem}<p role="alert" class="text-destructive">{problem}</p>{/if}
		<Button type="submit" disabled={busy || !host.trim() || (domain && !base)}>{m.install_git_server()}</Button>
	</form>
</ResponsiveDialog.Root>

<ResponsiveDialog.Root bind:open={create} title={m.git_new_repo()} dismissible={!busy} contentClass="sm:max-w-lg">
	<form class="grid min-w-0 gap-4 pb-2 text-sm" onsubmit={submit}>
		<label class="grid gap-2"
			>{m.repository_name()}<Input bind:value={name} disabled={busy} maxlength={64} required autocomplete="off" /></label
		>
		{#if name.trim() && !valid}<p class="text-xs text-destructive">{m.git_name_hint()}</p>
		{:else if valid}<p class="rounded-lg bg-muted px-3 py-2 font-mono text-xs break-all">
				{status?.address}/nestor/{name.trim()}.git
			</p>{/if}
		<div class="grid grid-cols-2 gap-2">
			<Button
				type="button"
				disabled={busy}
				variant={visible ? 'outline' : 'default'}
				aria-pressed={!visible}
				onclick={() => (visible = false)}>{m.git_private()}</Button
			>
			<Button
				type="button"
				disabled={busy}
				variant={visible ? 'default' : 'outline'}
				aria-pressed={visible}
				onclick={() => (visible = true)}>{m.git_public()}</Button
			>
		</div>
		<p class="rounded-xl bg-muted/60 p-3" class:text-warning={visible}>
			{visible ? m.git_public_help() : m.git_private_help()}
		</p>
		{#if problem}<p role="alert" class="text-destructive">{problem}</p>{/if}
		<Button type="submit" disabled={!valid || busy}>{visible ? m.git_create_public() : m.git_create_private()}</Button>
	</form>
</ResponsiveDialog.Root>

<script lang="ts">
	import { resolve } from '$app/paths';

	import { Button } from '#lib/components/ui/button/index.js';
	import { Input } from '#lib/components/ui/input/index.js';
	import { Label } from '#lib/components/ui/label/index.js';
	import { Switch } from '#lib/components/ui/switch/index.js';
	import { m } from '#lib/paraglide/messages.js';
	import type { InstallPlan, InstallPort } from '#lib/types/install.js';
	import { interfaceMode } from '#lib/utils/interface-mode.svelte.js';

	let {
		plan,
		templateId,
		answers = $bindable(),
		ports = $bindable()
	}: {
		plan: InstallPlan;
		/** Missing for an app that does not come from the catalogue. */
		templateId?: string;
		answers: Record<string, string>;
		ports: Record<string, number>;
	} = $props();

	type Setting = InstallPlan['settings'][number];
	const settings = $derived((plan.settings ?? []).filter((s) => s.key !== plan.account?.login && s.key !== plan.account?.secret));
	const registration = /^(?:(?:ALLOW|ENABLE|DISABLE)_(?:REGISTRATION|SIGNUPS?|NEW_ACCOUNTS)|GRAFANA_ALLOW_SIGN_UP)$/;
	function optionName({ key, kind }: Setting) {
		if (kind === 'toggle' && registration.test(key)) return m.install_signups();
		if (/^TZ$|TIME_ZONE$|TIMEZONE$/.test(key)) return m.install_timezone();
		if (kind === 'folder' && key === 'BASE_PATH') return m.install_folder_settings();
		if (kind === 'folder' && key === 'DATA_PATH') return m.install_folder_data();
		if (key === 'PUID' || key === 'USER_UID') return m.install_host_user();
		if (key === 'PGID' || key === 'USER_GID') return m.install_host_group();
		if (key === 'DEBUG' && kind === 'toggle') return m.install_debug();
		return '';
	}
	const common = $derived(
		settings.filter((s) => optionName(s) && !['PUID', 'PGID', 'USER_UID', 'USER_GID', 'DEBUG'].includes(s.key))
	);
	const advanced = $derived(settings.filter((s) => !common.includes(s)));

	const portKey = (p: InstallPort) => p.service + ':' + p.container;
	const portLabel = (n: number) => {
		switch (n) {
			case 53:
				return m.dns_service();
			case 80:
				return m.web_page();
			case 443:
				return m.encrypted_page();
			case 3000:
				if (plan.base === 'adguard-home') return m.install_setup();
		}
		return m.service_port({ port: String(n) });
	};
	const href = $derived(resolve(`/(app)/projects/new?templateId=${encodeURIComponent(templateId ?? '')}`));
	function portChanged(port: InstallPort, value: number) {
		const key = portKey(port);
		if (value === port.host || !Number.isInteger(value)) delete ports[key];
		else ports[key] = value;
	}
</script>

{#snippet fields(options: Setting[])}
	{#each options as setting (setting.key)}
		{@const key = setting.key}
		{@const signup = setting.kind === 'toggle' && registration.test(key)}
		{@const inverted = signup && key.startsWith('DISABLE_')}
		{@const enabled = ((answers[key] ?? setting.value) === 'true') !== inverted}
		{@const name = optionName(setting)}
		<div class={setting.kind === 'toggle' ? 'flex items-center justify-between gap-3' : 'grid min-w-0 gap-1.5'}>
			<Label for={'option-' + key} class="min-w-0 break-all"
				>{name || key}
				{#if name && !interfaceMode.simple}<span class="block font-mono text-xs font-normal text-muted-foreground">{key}</span
					>{/if}
			</Label>
			{#if setting.kind === 'toggle'}
				<Switch id={'option-' + key} checked={enabled} onCheckedChange={(v) => (answers[key] = String(v !== inverted))} />
			{:else}
				<Input
					id={'option-' + key}
					type={setting.kind === 'secret' ? 'password' : 'text'}
					placeholder={setting.kind === 'secret' ? m.default_if_empty() : setting.value}
					autocomplete="off"
					spellcheck={false}
					value={answers[key] ?? setting.value ?? ''}
					oninput={(e) => (answers[key] = e.currentTarget.value)}
				/>
			{/if}
		</div>
		{#if signup && enabled}<p class="-mt-2 text-xs text-muted-foreground">{m.install_signups_hint()}</p>{/if}
	{/each}
{/snippet}

<details class="group min-w-0 rounded-xl border" open={!interfaceMode.simple}>
	<summary class="cursor-pointer rounded-xl px-3 py-2.5 text-sm font-medium hover:bg-muted/50">{m.customize_install()}</summary>
	<div class="grid min-w-0 gap-4 px-3 pt-1 pb-3">
		{#if plan.ports.length}
			<section class="grid min-w-0 gap-2">
				<h3 class="text-sm font-semibold">{m.server_ports()}</h3>
				<p class="text-xs text-muted-foreground">{m.ports_picked()}</p>
				{#each plan.ports as port (portKey(port))}
					<div class="flex items-center justify-between gap-3">
						<label for={'port-' + portKey(port)} class="min-w-0 text-sm">
							{portLabel(port.container)}
							{#if !interfaceMode.simple}
								<span class="block font-mono text-xs break-all text-muted-foreground">{port.service} · {port.container}</span>
							{/if}
						</label>
						<Input
							id={'port-' + portKey(port)}
							type="number"
							min={1}
							max={65535}
							step={1}
							class="w-24 shrink-0"
							required
							value={ports[portKey(port)] ?? port.host}
							oninput={(event) => portChanged(port, event.currentTarget.valueAsNumber)}
						/>
					</div>
				{/each}
			</section>
		{/if}

		{#if common.length}
			<section class="grid min-w-0 gap-3">
				<h3 class="text-sm font-semibold">{m.app_variables()}</h3>
				{@render fields(common)}
			</section>
		{/if}
		{#if advanced.length || templateId}
			<details open={!interfaceMode.simple} class="min-w-0 border-t pt-2">
				<summary class="cursor-pointer text-sm font-medium">{m.common_advanced()}</summary>
				<div class="grid min-w-0 gap-3 pt-2">
					{#if advanced.length}
						<p class="text-xs text-muted-foreground">{m.install_advanced_hint()}</p>
						{@render fields(advanced)}
					{/if}
					{#if templateId}<Button variant="outline" {href}>{m.edit_full_template()}</Button>{/if}
				</div>
			</details>
		{/if}
	</div>
</details>

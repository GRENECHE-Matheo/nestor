<script lang="ts" module>
	import type { HomeApp } from '#lib/types/user.js';

	export type AppDialogResult = Pick<HomeApp, 'name' | 'url' | 'icon' | 'description' | 'section'>;
</script>

<script lang="ts">
	import { mode } from 'mode-watcher';

	import Nestor from '#lib/components/nestor/nestor.svelte';
	import { Button } from '#lib/components/ui/button/index.js';
	import * as Dialog from '#lib/components/ui/dialog/index.js';
	import { Input } from '#lib/components/ui/input/index.js';
	import { Label } from '#lib/components/ui/label/index.js';
	import { m } from '#lib/paraglide/messages.js';
	import { iconCatalog, prettyName, safeLink, slugify, type HomeGroup, type HomeTile } from '#lib/utils/home-board.svelte.js';
	import { interfaceMode } from '#lib/utils/interface-mode.svelte.js';

	let {
		open = $bindable(false),
		tile,
		groups,
		section,
		initialUrl,
		onSave,
		onHide,
		onReset,
		onDelete
	}: {
		open?: boolean;
		/** The tile being changed; none when adding an app by hand. */
		tile: HomeTile | null;
		groups: HomeGroup[];
		/** Group picked for a new app. */
		section: string;
		initialUrl: string;
		onSave: (result: AppDialogResult) => void;
		onHide: () => void;
		onReset: () => void;
		onDelete: () => void;
	} = $props();

	let name = $state('');
	let url = $state('');
	let icon = $state('');
	let description = $state('');
	let group = $state('');
	let error = $state('');
	let expanded = $state(false);

	// Filled each time the dialog opens.
	$effect(() => {
		if (!open) return;
		expanded = !simple;
		name = tile?.name ?? '';
		url = tile ? (tile.url ?? '') : initialUrl;
		icon = tile?.icon ?? '';
		description = tile?.description ?? '';
		group = tile?.section ?? section;
		error = '';
		void iconCatalog.load();
	});

	const simple = $derived(interfaceMode.simple);
	const shortcut = $derived(simple && !tile);
	const suggestedName = $derived.by(() => {
		if (!shortcut) return '';
		const link = safeLink(url);
		if (url.length > 2048 || !link || !/^https?:\/\/[^\s/?#]+(?:[/?#]|$)/i.test(link) || !URL.canParse(link)) return '';
		const parsed = new URL(link);
		if (parsed.username || parsed.password || parsed.hostname.includes('%')) return '';
		const host = parsed.hostname.replace(/^www\./i, '');
		if (/^[\d.]+$/.test(host) || host.startsWith('[')) return host;
		return prettyName(host.split('.')[0] ?? '').slice(0, 64);
	});
	const displayName = $derived(name.trim() || suggestedName);
	const dark = $derived(mode.current !== 'light');
	const preview = $derived(iconCatalog.url(icon || iconCatalog.guess([displayName]), dark));
	const suggestions = $derived(expanded ? iconCatalog.search(icon && !/^https?:/i.test(icon) ? icon : displayName, 18) : []);
	const detected = $derived(tile?.detected);

	function submit(event: SubmitEvent) {
		event.preventDefault();
		if ((shortcut && !suggestedName) || (url.trim() && !safeLink(url))) {
			error = shortcut ? m.check_web_address() : m.home_app_url_invalid();
			return;
		}
		const cleanUrl = url.trim() ? (safeLink(url) ?? '') : '';
		const cleanIcon = /^https?:\/\//i.test(icon.trim()) ? icon.trim() : slugify(icon);
		// For apps found in Docker, only what differs from the detected values is stored.
		const differs = (value: string, detectedValue: string | undefined) =>
			detected && value === (detectedValue ?? '') ? undefined : value || undefined;
		onSave({
			name: differs(displayName, detected?.name),
			url: differs(cleanUrl, detected?.url),
			icon: differs(cleanIcon, detected ? (detected.icon ?? iconCatalog.guess(detected.iconCandidates)) : undefined),
			description: differs(description.trim(), detected?.description),
			section: group
		});
		open = false;
	}
</script>

<Dialog.Root bind:open>
	<Dialog.Content class="max-h-(--max-height-dscreen-90) max-w-lg overflow-y-auto">
		<Dialog.Header>
			<Dialog.Title>{tile ? m.home_edit_app() : m.add_shortcut()}</Dialog.Title>
			{#if shortcut}
				<Dialog.Description>{m.shortcut_explanation()}</Dialog.Description>
			{:else if detected && !simple}
				<Dialog.Description>{m.home_app_from_docker({ container: detected.container.name })}</Dialog.Description>
			{/if}
		</Dialog.Header>

		<form class="flex flex-col gap-4" onsubmit={submit}>
			<div class="flex items-start gap-4">
				<div class="flex size-20 shrink-0 items-center justify-center rounded-2xl border border-border/60 bg-card/60">
					{#if preview}
						<img src={preview} alt="" class="size-12 object-contain" />
					{:else if shortcut}
						<Nestor size={62} pose={suggestedName ? 'happy' : 'search'} />
					{:else}
						<span class="text-3xl font-bold text-muted-foreground">{name.trim().charAt(0).toUpperCase() || '?'}</span>
					{/if}
				</div>
				<div class="flex min-w-0 flex-1 flex-col gap-3">
					<div class="flex flex-col gap-1.5">
						<Label for="home-app-url">{m.home_app_url()}</Label>
						<Input
							id="home-app-url"
							bind:value={url}
							required={shortcut}
							oninput={() => (error = '')}
							maxlength={2048}
							placeholder={m.home_app_url_placeholder()}
							autocomplete="off"
							spellcheck="false"
						/>
					</div>
					<div class="flex flex-col gap-1.5">
						<Label for="home-app-name">{m.home_app_name()}</Label>
						<Input
							id="home-app-name"
							bind:value={name}
							placeholder={suggestedName}
							maxlength={64}
							required={!shortcut}
							autocomplete="off"
						/>
					</div>
				</div>
			</div>

			<details bind:open={expanded}>
				<summary class="cursor-pointer text-sm font-medium">{m.customize_shortcut()}</summary>
				<div class="mt-3 flex flex-col gap-3">
					<div class="flex flex-col gap-1.5">
						<Label for="home-app-icon">{m.home_app_icon()}</Label>
						<Input
							id="home-app-icon"
							bind:value={icon}
							maxlength={2048}
							placeholder={m.icon_example()}
							autocomplete="off"
							spellcheck="false"
						/>
						<p class="text-xs text-muted-foreground">{m.home_app_icon_hint()}</p>
						{#if suggestions.length > 0}
							<div class="grid grid-cols-6 gap-1.5 sm:grid-cols-9">
								{#each suggestions as suggestion (suggestion)}
									<button
										type="button"
										class="flex aspect-square items-center justify-center rounded-lg border p-1.5 transition-colors hover:border-primary/60 hover:bg-accent/40 {slugify(
											icon
										) === suggestion
											? 'border-primary bg-primary/10'
											: 'border-border/50'}"
										title={suggestion}
										onclick={() => (icon = suggestion)}
									>
										<img
											src={iconCatalog.url(suggestion, dark)}
											alt={suggestion}
											loading="lazy"
											class="size-full object-contain"
										/>
									</button>
								{/each}
							</div>
						{/if}
					</div>

					<div class="grid gap-3 sm:grid-cols-2">
						<div class="flex flex-col gap-1.5">
							<Label for="home-app-description">{m.home_app_description()}</Label>
							<Input id="home-app-description" bind:value={description} maxlength={200} autocomplete="off" />
						</div>
						<div class="flex flex-col gap-1.5">
							<Label for="home-app-group">{m.home_app_group()}</Label>
							<select
								id="home-app-group"
								bind:value={group}
								class="h-9 rounded-md border border-input bg-background/60 px-3 text-sm shadow-xs outline-none focus-visible:ring-2 focus-visible:ring-ring"
							>
								{#each groups as option (option.id)}
									<option value={option.id}>{option.name}</option>
								{/each}
							</select>
						</div>
					</div>
				</div>
			</details>
			{#if error}
				<p class="text-sm text-destructive" role="alert">{error}</p>
			{/if}

			<Dialog.Footer class="flex-wrap sm:justify-between">
				<div class="flex gap-2">
					{#if tile?.manual}
						<Button type="button" variant="destructive" onclick={() => (onDelete(), (open = false))}>
							{m.common_delete()}
						</Button>
					{:else if tile}
						<Button type="button" variant="ghost" onclick={() => (onHide(), (open = false))}>{m.home_app_hide()}</Button>
						<Button type="button" variant="ghost" onclick={() => (onReset(), (open = false))}>{m.home_app_reset()}</Button>
					{/if}
				</div>
				<div class="flex gap-2">
					<Button type="button" variant="outline" onclick={() => (open = false)}>{m.common_cancel()}</Button>
					<Button type="submit">{m.common_save()}</Button>
				</div>
			</Dialog.Footer>
		</form>
	</Dialog.Content>
</Dialog.Root>

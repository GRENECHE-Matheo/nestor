<script lang="ts">
	import AppIcon from '#lib/components/app-icon.svelte';
	import { Button } from '#lib/components/ui/button/index.js';
	import { Label } from '#lib/components/ui/label/index.js';
	import * as RadioGroup from '#lib/components/ui/radio-group/index.js';
	import { Skeleton } from '#lib/components/ui/skeleton/index.js';
	import { isGiven, type AppChoice, type AppChoices } from '#lib/hooks/use-app-choices.svelte.js';
	import { CheckIcon } from '#lib/icons/index.js';
	import { m } from '#lib/paraglide/messages.js';
	import type { AccessLevel, AccountAccess } from '#lib/utils/account-access.js';

	let {
		value = $bindable(),
		choices,
		disabled = false
	}: {
		/** Nothing chosen yet: the access was set in more detail than this can show. */
		value?: AccountAccess;
		choices: AppChoices;
		disabled?: boolean;
	} = $props();

	const id = $props.id();
	const LEVELS: { level: AccessLevel; title: string; text: string }[] = [
		{ level: 'open', title: m.accounts_level_open(), text: m.accounts_level_open_text() },
		{ level: 'operate', title: m.accounts_level_operate(), text: m.accounts_level_operate_text() },
		{ level: 'admin', title: m.accounts_level_admin(), text: m.accounts_level_admin_text() }
	];

	const shown = $derived(choices.list.filter((app) => !app.isArchived || isGiven(app, value)));
	const gone = $derived.by(() => {
		if (!value || value.apps === 'all' || !choices.ready) return [];
		return value.apps.filter((key) => !choices.list.some((app) => app.covers.includes(key)));
	});

	// Going through « all » or « manage everything » and back keeps the apps already picked.
	let lastPicked: AccountAccess['apps'] = [];

	function setLevel(level: AccessLevel) {
		value = { level, apps: value?.apps ?? [] };
	}

	function setAll(all: boolean) {
		if (!value || all === (value.apps === 'all')) return;
		if (all) lastPicked = value.apps;
		value = { ...value, apps: all ? 'all' : lastPicked };
	}

	function toggle(app: AppChoice) {
		if (!value || value.apps === 'all') return;
		const others = value.apps.filter((key) => !app.covers.includes(key));
		value = { ...value, apps: isGiven(app, value) ? others : [...others, ...app.keys] };
	}

	function dropGone() {
		if (!value || value.apps === 'all') return;
		value = { ...value, apps: value.apps.filter((key) => !gone.includes(key)) };
	}
</script>

<div class="flex flex-col gap-2">
	<h3 id="{id}-what" class="text-sm font-medium">{m.accounts_what()}</h3>
	<RadioGroup.Root
		aria-labelledby="{id}-what"
		{disabled}
		bind:value={() => value?.level ?? '', (level) => setLevel(level as AccessLevel)}
	>
		{#each LEVELS as { level, title, text } (level)}
			<label
				class="flex cursor-pointer items-start gap-3 rounded-xl border p-3 transition-colors hover:border-primary/40 has-[[data-state=checked]]:border-primary has-[[data-state=checked]]:bg-primary/10"
			>
				<RadioGroup.Item value={level} class="mt-0.5" aria-describedby="{id}-{level}" />
				<span class="grid gap-0.5">
					<span class="text-sm font-medium">{title}</span>
					<span id="{id}-{level}" class="text-xs text-muted-foreground">{text}</span>
				</span>
			</label>
		{/each}
	</RadioGroup.Root>
</div>

{#if value && value.level !== 'admin'}
	<div class="flex flex-col gap-3">
		<h3 id="{id}-apps" class="text-sm font-medium">{m.accounts_which_apps()}</h3>
		<RadioGroup.Root
			aria-labelledby="{id}-apps"
			{disabled}
			bind:value={() => (value?.apps === 'all' ? 'all' : 'some'), (choice) => setAll(choice === 'all')}
		>
			<div class="flex items-center gap-3">
				<RadioGroup.Item value="some" id="{id}-some" />
				<Label for="{id}-some" weight="normal">{m.accounts_apps_some()}</Label>
			</div>
			<div class="flex items-start gap-3">
				<RadioGroup.Item value="all" id="{id}-all" aria-describedby="{id}-all-hint" />
				<div class="grid gap-1">
					<Label for="{id}-all" weight="normal">{m.all_projects()}</Label>
					<p id="{id}-all-hint" class="text-xs text-muted-foreground">{m.accounts_apps_all_hint()}</p>
				</div>
			</div>
		</RadioGroup.Root>

		{#if value.apps !== 'all'}
			{#if choices.loading}
				<Skeleton class="h-24 w-full" />
			{:else if !choices.ready}
				<div class="flex flex-wrap items-center gap-3 rounded-xl border p-3 text-sm" role="alert">
					<span class="flex-1">{m.accounts_apps_unavailable()}</span>
					<Button size="sm" variant="outline" onclick={choices.retry}>{m.common_retry()}</Button>
				</div>
			{:else}
				<div class="grid grid-cols-3 gap-2 min-[26rem]:grid-cols-4" role="group" aria-labelledby="{id}-apps">
					{#each shown as app (app.id)}
						{@const on = isGiven(app, value)}
						<button
							type="button"
							role="checkbox"
							aria-checked={on}
							{disabled}
							class="relative flex min-w-0 flex-col items-center gap-1.5 rounded-xl border border-border/60 px-1.5 py-2.5 text-center text-xs transition-colors hover:border-primary/40 aria-checked:border-primary aria-checked:bg-primary/10"
							onclick={() => toggle(app)}
						>
							<AppIcon name={app.name} icon={app.icon} class="size-9 text-base" />
							<span class="line-clamp-2 w-full leading-tight font-medium wrap-anywhere">{app.name}</span>
							{#if on}
								<span
									class="absolute top-1.5 right-1.5 flex size-4 items-center justify-center rounded-full bg-primary text-primary-foreground"
								>
									<CheckIcon class="size-3" aria-hidden="true" />
								</span>
							{/if}
						</button>
					{/each}
				</div>
			{/if}
			{#if gone.length > 0}
				<div class="flex flex-wrap items-center gap-3 rounded-xl border p-3 text-sm">
					<span class="flex-1">{m.accounts_apps_gone({ count: gone.length })}</span>
					<Button size="sm" variant="outline" {disabled} onclick={dropGone}>{m.common_remove()}</Button>
				</div>
			{/if}
		{/if}
		<p class="text-xs text-muted-foreground">{m.accounts_apps_hint()}</p>
	</div>
{/if}

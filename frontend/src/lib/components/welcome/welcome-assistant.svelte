<script lang="ts">
	import { goto } from '$app/navigation';
	import type { ResolvedPathname } from '$app/types';
	import { mode } from 'mode-watcher';
	import { untrack } from 'svelte';

	import { Button } from '#lib/components/ui/button/index.js';
	import * as ResponsiveDialog from '#lib/components/ui/responsive-dialog/index.js';
	import { MODULES } from '#lib/config/modules.js';
	import { HomeIcon, LayersIcon } from '#lib/icons/index.js';
	import { m } from '#lib/paraglide/messages.js';
	import { releaseNotesView } from '#lib/stores/release-notes.store.svelte.js';
	import userStore from '#lib/stores/user-store.svelte.js';
	import { logoBranding } from '#lib/utils/branding.js';
	import { getApplicationLogo } from '#lib/utils/docker.js';
	import { interfaceMode, moduleEnabled, NESTOR_MODULES, type NestorModule } from '#lib/utils/interface-mode.svelte.js';
	import { resolveLogoColor } from '#lib/utils/theme.svelte.js';
	import { saveUserPreferences } from '#lib/utils/user-preferences.js';

	import ModuleCards from './module-cards.svelte';

	// Welcome assistant: how to use Nestor (simple or advanced), which modules to add, then where to start. It opens by
	// itself on the first visit, and from the account menu later on.
	let step = $state<'mode' | 'modules' | 'ready'>('mode');
	let simple = $state(true);
	let chosen = $state<NestorModule[]>([]);

	const logoColor = $derived(resolveLogoColor(mode.current === 'dark'));
	const logo = $derived(getApplicationLogo(false, logoColor, logoColor, { animated: true, ...logoBranding() }));
	const added = $derived(MODULES.filter((module) => chosen.includes(module.id)));

	// First visit: once signed in, and after the "what's new" window, if that one is showing.
	$effect(() => {
		const user = userStore.current;
		if (!user || user.preferences?.welcomeDone === true || releaseNotesView.whatsNew) return;
		untrack(() => (interfaceMode.assistant = true));
	});

	// Each opening starts from the user's current choices; the first one suggests the simple interface and no module,
	// so that each module is one the user picked.
	$effect(() => {
		if (!interfaceMode.assistant) return;
		untrack(() => {
			const returning = userStore.current?.preferences?.welcomeDone === true;
			step = 'mode';
			simple = returning ? interfaceMode.simple : true;
			chosen = returning ? NESTOR_MODULES.filter((id) => moduleEnabled(interfaceMode.disabledModules, id)) : [];
		});
	});

	function toggle(id: NestorModule, on: boolean) {
		chosen = on ? [...new Set([...chosen, id])] : chosen.filter((entry) => entry !== id);
	}

	function save() {
		const disabledModules = NESTOR_MODULES.filter((id) => !chosen.includes(id));
		void saveUserPreferences({ simpleMode: simple, disabledModules, welcomeDone: true });
	}

	// With modules added, a last step says where to start; without, the assistant is done.
	function next() {
		save();
		if (added.length > 0) step = 'ready';
		else interfaceMode.assistant = false;
	}

	function open(url: ResolvedPathname) {
		interfaceMode.assistant = false;
		void goto(url);
	}

	// Closing or skipping keeps everything as it is, and the assistant does not come back by itself.
	function skip() {
		interfaceMode.assistant = false;
		if (userStore.current?.preferences?.welcomeDone !== true) void saveUserPreferences({ welcomeDone: true });
	}

	const description = $derived(
		{ mode: m.welcome_mode_question, modules: m.welcome_modules_question, ready: m.welcome_ready_text }[step]()
	);
</script>

{#snippet modeCard(value: boolean, Icon: typeof HomeIcon, title: string, text: string)}
	<button
		type="button"
		aria-pressed={simple === value}
		onclick={() => (simple = value)}
		class="flex flex-col gap-2 rounded-2xl border p-4 text-left transition-colors focus-visible:ring-2 focus-visible:ring-ring focus-visible:outline-hidden {simple ===
		value
			? 'border-primary bg-primary/10'
			: 'border-border hover:bg-muted/50'}"
	>
		<span class="flex size-10 items-center justify-center rounded-xl bg-primary/15 text-primary">
			<Icon class="size-5" />
		</span>
		<span class="font-medium">{title}</span>
		<span class="text-sm text-muted-foreground">{text}</span>
	</button>
{/snippet}

<!-- Never on top of the "what's new" window: it shows once that one is closed. -->
<ResponsiveDialog.Root
	open={interfaceMode.assistant && !releaseNotesView.whatsNew}
	onOpenChange={(open) => {
		if (!open) skip();
	}}
	contentClass="sm:max-w-xl"
	{description}
>
	{#snippet title()}
		<span class="flex items-center gap-3">
			<img src={logo} alt="" class="size-10 shrink-0" />
			{step === 'ready' ? m.welcome_ready_title() : m.welcome_title()}
		</span>
	{/snippet}

	<div class="flex flex-col gap-6 py-4">
		{#if step === 'mode'}
			<div class="grid gap-3 sm:grid-cols-2">
				{@render modeCard(true, HomeIcon, m.welcome_simple_title(), m.welcome_simple_text())}
				{@render modeCard(false, LayersIcon, m.welcome_advanced_title(), m.welcome_advanced_text())}
			</div>
		{:else if step === 'modules'}
			<ModuleCards {chosen} onToggle={toggle} />
		{:else}
			<div class="flex flex-col gap-2">
				{#each added as module (module.id)}
					{@const Icon = module.icon}
					<button
						type="button"
						onclick={() => open(module.start.url)}
						class="flex items-center gap-3 rounded-2xl border p-4 text-left transition-colors hover:border-primary/40 hover:bg-muted/40"
					>
						<span class="flex size-10 shrink-0 items-center justify-center rounded-xl bg-primary/15 text-primary">
							<Icon class="size-5" />
						</span>
						<span class="flex min-w-0 flex-1 flex-col gap-0.5">
							<span class="font-medium">{module.start.label()}</span>
							<span class="text-sm text-muted-foreground">{module.title()}</span>
						</span>
					</button>
				{/each}
			</div>
		{/if}

		<p class="text-xs text-muted-foreground">{m.welcome_later()}</p>
	</div>

	{#snippet footer()}
		<div class="flex justify-between gap-2">
			{#if step === 'mode'}
				<Button variant="ghost" onclick={skip}>{m.welcome_skip()}</Button>
				<Button onclick={() => (step = 'modules')}>{m.welcome_next()}</Button>
			{:else if step === 'modules'}
				<Button variant="ghost" onclick={() => (step = 'mode')}>{m.welcome_back()}</Button>
				<Button onclick={next}>{m.welcome_done()}</Button>
			{:else}
				<span></span>
				<Button onclick={() => (interfaceMode.assistant = false)}>{m.welcome_finish()}</Button>
			{/if}
		</div>
	{/snippet}
</ResponsiveDialog.Root>

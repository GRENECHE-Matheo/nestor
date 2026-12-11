<script lang="ts">
	import { onMount } from 'svelte';
	import { toast } from 'svelte-sonner';

	import { Button } from '#lib/components/ui/button/index.js';
	import { Input } from '#lib/components/ui/input/index.js';
	import { filterByModules, filterByPermissions, navigationItems } from '#lib/config/navigation-config.js';
	import { ArrowRightIcon, ShieldCheckIcon, TrashIcon } from '#lib/icons/index.js';
	import { m } from '#lib/paraglide/messages.js';
	import type { PermissionsManifest } from '#lib/types/role.js';
	import type { User } from '#lib/types/user.js';
	import { interfaceMode } from '#lib/utils/interface-mode.svelte.js';
	import { trySync } from '#lib/utils/try-catch.js';

	import AssistantApps from './assistant-apps.svelte';
	import { buildModel, loadModel, inferTopic, type Topic, type IntentModel } from './intent.js';
	import Nestor from './nestor.svelte';

	let {
		user,
		permissionsManifest,
		close
	}: {
		user: User;
		permissionsManifest?: PermissionsManifest | null;
		close: () => void;
	} = $props();

	const storageKey = $derived('nestor.assistant.' + user.id);
	let model = $state.raw<IntentModel | null>(null);
	let damaged = $state(false);
	let input = $state('');
	let answer = $state<{ topic: Topic | null; question: string }>();

	function reset() {
		input = '';
		answer = undefined;
	}

	function restore() {
		reset();
		const result = trySync(() => {
			const raw = localStorage.getItem(storageKey);
			return raw === null ? null : loadModel(raw);
		});
		damaged = !!result.error;
		model = result.data;
	}

	onMount(() => {
		restore();
		function sync(event: StorageEvent) {
			if (event.key === storageKey || event.key === null) restore();
		}
		window.addEventListener('storage', sync);
		return () => window.removeEventListener('storage', sync);
	});

	function toggleModel() {
		const remove = !!model || damaged;
		const { error } = trySync(() => {
			if (remove) localStorage.removeItem(storageKey);
			else localStorage.setItem(storageKey, JSON.stringify(buildModel()));
		});
		if (error) {
			toast.error(m.nestor_storage_error());
			return;
		}
		restore();
		if (remove) toast.success(m.nestor_model_removed());
	}

	const shortcuts: { topic: Topic; label: string }[] = [
		{ topic: 'status', label: m.nestor_check() },
		{ topic: 'issues', label: m.nestor_issues() },
		{ topic: 'resources', label: m.nestor_slow() },
		{ topic: 'catalogue', label: m.nav_add_app() }
	];

	const guides = {
		catalogue: { id: 'route.projects.templates', text: m.nestor_catalogue_guide() },
		updates: { id: 'route.updates', text: m.nestor_updates_guide() },
		minecraft: { id: 'route.minecraft', text: m.nestor_game_guide() },
		computers: { id: 'route.computers', text: m.nestor_pc_guide() }
	};

	const items = $derived(
		filterByModules(filterByPermissions(navigationItems.mainItems, user, permissionsManifest), interfaceMode.disabledModules)
	);

	function ask(event: SubmitEvent) {
		event.preventDefault();
		if (!model || !input.trim()) return;
		answer = { topic: inferTopic(model, input), question: input.trim() };
	}
</script>

<div class="flex items-center gap-3">
	<Nestor size={62} pose={answer ? 'search' : 'wave'} />
	<div>
		<p class="text-sm font-medium">{m.nestor_intro()}</p>
		<p class="mt-1 flex items-center gap-1.5 text-xs text-muted-foreground">
			<ShieldCheckIcon class="size-4 shrink-0 text-primary" />{m.nestor_read_only()}
		</p>
	</div>
</div>

<div class="grid grid-cols-2 gap-2">
	{#each shortcuts as shortcut (shortcut.topic)}
		<Button
			size="sm"
			variant={answer?.topic === shortcut.topic ? 'secondary' : 'outline'}
			onclick={() => {
				input = '';
				answer = { topic: shortcut.topic, question: '' };
			}}>{shortcut.label}</Button
		>
	{/each}
</div>

{#if model}
	<form onsubmit={ask} class="flex gap-2">
		<Input
			class="min-w-0"
			aria-label={m.nestor_question()}
			placeholder={m.nestor_question()}
			maxlength={240}
			autocomplete="off"
			spellcheck={false}
			bind:value={input}
			oninput={() => (answer = undefined)}
		/>
		<Button type="submit" disabled={!input.trim()}>{m.nestor_ask()}</Button>
	</form>
{/if}

<div aria-live="polite" class="empty:hidden">
	{#if answer}
		{@const topic = answer.topic}
		<div class="grid gap-3 rounded-xl bg-muted/60 p-3 text-sm">
			{#if !topic}
				<p>{m.nestor_unsure()}</p>
			{:else if topic === 'status' || topic === 'issues' || topic === 'resources' || topic === 'manage'}
				{#key answer}
					<AssistantApps {topic} question={answer.question} userId={user.id} {close} />
				{/key}
			{:else}
				{@const guide = guides[topic]}
				{@const item = items.find((entry) => entry.accessSurfaceId === guide.id)}
				{#if item}
					<p>{guide.text}</p>
					<Button href={item.url} onclick={close}>{item.title}<ArrowRightIcon class="size-4" /></Button>
				{:else}
					<p>{m.nestor_no_access()}</p>
				{/if}
			{/if}
		</div>
	{/if}
</div>

<div class="grid gap-2 border-t pt-3">
	<p class="text-xs text-muted-foreground">
		{#if damaged}{m.nestor_storage_error()}{:else if model}{m.nestor_model_details()}{:else}{m.nestor_model_offer()}{/if}
	</p>
	<Button class="justify-self-start" variant={model || damaged ? 'ghost' : 'secondary'} size="sm" onclick={toggleModel}>
		{#if model || damaged}<TrashIcon class="size-4" />{m.nestor_remove_model()}{:else}{m.nestor_enable_model()}{/if}
	</Button>
</div>

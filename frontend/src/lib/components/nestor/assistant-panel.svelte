<script lang="ts">
	import { createQuery } from '@tanstack/svelte-query';
	import { onMount, onDestroy } from 'svelte';
	import { toast } from 'svelte-sonner';

	import { Button } from '#lib/components/ui/button/index.js';
	import { Input } from '#lib/components/ui/input/index.js';
	import { filterByModules, filterByPermissions, navigationItems } from '#lib/config/navigation-config.js';
	import { ArrowRightIcon, ShieldCheckIcon, TrashIcon } from '#lib/icons/index.js';
	import { m } from '#lib/paraglide/messages.js';
	import {
		assistantService,
		chatProviders,
		type PersonalMode,
		type ChatMode,
		type ConversationTurn
	} from '#lib/services/assistant-service.js';
	import type { PermissionsManifest } from '#lib/types/role.js';
	import type { User } from '#lib/types/user.js';
	import { desktopApp } from '#lib/utils/desktop-app.svelte.js';
	import { interfaceMode } from '#lib/utils/interface-mode.svelte.js';
	import { tryCatch, trySync } from '#lib/utils/try-catch.js';

	import AssistantApps from './assistant-apps.svelte';
	import AssistantMinecraft from './assistant-minecraft.svelte';
	import {
		asksAboutNestor,
		buildModel,
		loadModel,
		inferTopic,
		isSensitiveRequest,
		normalizeWords,
		type Topic,
		type IntentModel
	} from './intent.js';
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

	const options = createQuery(() => ({
		queryKey: ['assistant', 'options', user.id],
		queryFn: () => assistantService.options(),
		enabled: user.isGlobalAdmin,
		retry: false
	}));
	let keyForm = $state(false);
	let personalKey = $state('');
	let provider = $state<PersonalMode>('openai');
	let selectedModel = $state('');
	let models = $state.raw<string[]>([]);
	let listing = $state.raw<AbortController>();
	let listFailed = $state(false);
	let manualModel = $state(false);
	let mode = $state<ChatMode | null>(null);
	const personal = $derived(mode !== null && mode !== 'api' && mode !== 'local');
	const validModel = $derived(/^[a-zA-Z0-9._:/-]{1,128}$/.test(selectedModel.trim()));
	function clearList() {
		listing?.abort();
		listing = undefined;
		models = [];
		manualModel = false;
		listFailed = false;
	}
	async function listModels() {
		if (!secure || !user.isGlobalAdmin || !options.data?.personal || !personalKey.trim() || listing) return;
		clearList();
		const controller = new AbortController();
		listing = controller;
		const { data } = await tryCatch(assistantService.models(provider, personalKey.trim(), controller.signal));
		if (controller.signal.aborted) return;
		listing = undefined;
		models = data?.models ?? [];
		listFailed = !models.length;
		manualModel = listFailed;
		selectedModel = '';
	}
	const secure = typeof window !== 'undefined' && window.isSecureContext;
	let turns = $state.raw<ConversationTurn[]>([]);
	let pending = $state.raw<AbortController>();
	let failed = $state(false);
	let smallTalk = $state('');
	const pose = $derived.by(() => {
		if (pending) return 'work';
		if (failed) return 'oops';
		if (answer?.topic) return 'search';
		if (smallTalk || turns.length) return 'happy';
		if (answer) return 'oops';
		return 'wave';
	});
	onDestroy(() => {
		pending?.abort();
		listing?.abort();
	});

	function reset() {
		pending?.abort();
		pending = undefined;
		failed = false;
		smallTalk = '';
		turns = [];
		mode = null;
		keyForm = false;
		clearList();
		personalKey = '';
		selectedModel = '';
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

	const shortcuts = $derived<{ topic: Topic; label: string }[]>([
		{ topic: 'status', label: m.nestor_check() },
		{ topic: 'issues', label: m.nestor_issues() },
		...(interfaceMode.adjustable
			? [
					{ topic: 'resources' as const, label: m.nestor_slow() },
					{ topic: 'catalogue' as const, label: m.nav_add_app() }
				]
			: [])
	]);

	const guides = {
		catalogue: { id: 'route.projects.templates', text: m.nestor_catalogue_guide() },
		updates: { id: 'route.updates', text: m.nestor_updates_guide() },
		minecraft: { id: 'route.minecraft', text: '' },
		computers: { id: 'route.computers', text: m.nestor_pc_guide() }
	};

	const items = $derived(
		filterByModules(filterByPermissions(navigationItems.mainItems, user, permissionsManifest), interfaceMode.disabledModules)
	);

	function chooseMode(next: ChatMode) {
		const previous = mode;
		reset();
		if (previous !== next) mode = next;
	}

	function useKey(event: SubmitEvent) {
		event.preventDefault();
		const key = personalKey.trim();
		if (listing) return;
		if (!models.length && !manualModel) {
			void listModels();
			return;
		}
		if (!secure || !user.isGlobalAdmin || !options.data?.personal || !validModel || !key || /\s/.test(key)) return;
		const chosen = selectedModel.trim();
		if (!model) toggleModel();
		if (!model) return;
		reset();
		personalKey = key;
		selectedModel = chosen;
		mode = provider;
	}

	async function ask(event: SubmitEvent) {
		event.preventDefault();
		const question = input.trim();
		if (!model || !question || pending) return;
		input = '';
		const topic = inferTopic(model, question);
		const words = normalizeWords(question);
		const introduction = asksAboutNestor(words);
		failed = false;
		smallTalk = '';
		answer = undefined;
		if (topic || isSensitiveRequest(words)) {
			answer = { topic, question };
			return;
		}
		if (
			!mode ||
			!user.isGlobalAdmin ||
			(personal && (!options.data?.personal || !secure || !personalKey)) ||
			(mode === 'api' && !options.data?.provider) ||
			(mode === 'local' && !options.data?.local)
		) {
			if (introduction) smallTalk = m.nestor_identity();
			else if (/^(salut|hey|bonjour|coucou|hello|hi|ca va|comment ca va|comment vas tu|how are you)( nestor)?$/.test(words))
				smallTalk = m.nestor_hello();
			else answer = { topic: null, question };
			return;
		}
		const controller = new AbortController();
		pending = controller;
		// Expand short identity questions for small chat models without changing the displayed message.
		const prompt = introduction ? m.nestor_identity_question() : question;
		const { data, error } = await tryCatch(
			assistantService.reply(
				mode,
				prompt,
				turns,
				controller.signal,
				personal ? { personalKey, model: selectedModel.trim() } : undefined
			)
		);
		if (controller.signal.aborted) return;
		pending = undefined;
		if (error || !data?.reply) {
			input = question;
			failed = true;
			return;
		}
		const reply = introduction && !/\bnestor\b/i.test(data.reply) ? m.nestor_identity() : data.reply;
		turns = [...turns.slice(-9), { question, reply }];
	}
</script>

<div class="flex items-center gap-3">
	<Nestor size={62} {pose} />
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
				reset();
				answer = { topic: shortcut.topic, question: '' };
			}}>{shortcut.label}</Button
		>
	{/each}
</div>

{#if user.isGlobalAdmin}
	<div class="grid gap-2">
		{#if desktopApp.assistantUrl}
			<Button
				size="sm"
				class="justify-self-start"
				variant="outline"
				onclick={() => {
					if (desktopApp.assistantUrl) window.location.assign(desktopApp.assistantUrl);
				}}>{m.nestor_personal_button()}<ArrowRightIcon class="size-4" /></Button
			>
			<p class="text-xs text-muted-foreground">{m.nestor_personal_choices()} {m.nestor_desktop_private()}</p>
		{:else if personal}
			<div class="flex flex-wrap items-center justify-between gap-2">
				<span class="text-sm font-medium"
					>{m.nestor_personal_active({ name: chatProviders[provider].name, model: selectedModel.trim() })}</span
				>
				<Button size="sm" variant="outline" onclick={reset}>{m.nestor_personal_remove()}</Button>
			</div>
			<p class="text-xs text-muted-foreground">{m.nestor_api_notice({ host: chatProviders[provider].host })}</p>
		{:else}
			<Button
				size="sm"
				class="justify-self-start"
				variant="outline"
				aria-expanded={keyForm}
				onclick={() => {
					const next = !keyForm;
					reset();
					keyForm = next;
				}}>{m.nestor_personal_button()}</Button
			>
			<p class="text-xs text-muted-foreground">{m.nestor_personal_choices()}</p>
			{#if keyForm}
				{#if !secure}
					{#if desktopApp.updateUrl}
						<Button
							size="sm"
							onclick={() => {
								if (desktopApp.updateUrl) window.location.assign(desktopApp.updateUrl);
							}}>{m.nestor_personal_upgrade()}</Button
						>
					{:else}
						<p class="text-sm">{m.nestor_personal_secure()}</p>
					{/if}
				{:else if options.isPending}
					<p role="status">{m.common_loading()}</p>
				{:else if !options.data?.personal}
					<p class="text-sm">{m.nestor_personal_update()}</p>
				{:else}
					<form class="grid gap-2 rounded-xl border p-3" onsubmit={useKey}>
						<label class="text-sm font-medium" for="chat-provider">{m.nestor_personal_provider()}</label>
						<select
							id="chat-provider"
							class="w-full rounded-lg border bg-background p-2 text-sm"
							value={provider}
							onchange={(e) => {
								clearList();
								personalKey = '';
								provider = e.currentTarget.value as PersonalMode;
								selectedModel = '';
							}}
						>
							{#each Object.entries(chatProviders) as [id, info] (id)}
								<option value={id}>{info.name}</option>
							{/each}
						</select>
						<div class="flex flex-wrap justify-between gap-1 text-sm">
							<label for="personal-key" class="font-medium"
								>{m.nestor_personal_label({ name: chatProviders[provider].name })}</label
							>
							<a href={chatProviders[provider].keys} target="_blank" rel="noopener noreferrer" class="text-primary"
								>{m.nestor_personal_obtain()}</a
							>
						</div>
						<p class="text-xs text-muted-foreground">{m.nestor_personal_hint({ host: chatProviders[provider].host })}</p>
						{#if !model}<p class="text-xs text-muted-foreground">{m.nestor_personal_guide()}</p>{/if}
						<Input
							id="personal-key"
							oninput={() => {
								if (models.length || listing) {
									clearList();
									selectedModel = '';
								}
								listFailed = false;
							}}
							type="password"
							maxlength={512}
							autocomplete="off"
							spellcheck={false}
							bind:value={personalKey}
						/>
						<div class="flex flex-wrap items-center justify-between gap-1">
							<label for={manualModel ? 'chat-model' : models.length ? 'model-list' : 'load-models'} class="text-sm font-medium"
								>{m.nestor_personal_model()}</label
							>
							<Button
								id="load-models"
								aria-label={m.nestor_personal_list()}
								type="button"
								size="sm"
								variant={models.length || manualModel ? 'outline' : 'default'}
								disabled={!personalKey.trim() || !!listing || /\s/.test(personalKey.trim())}
								onclick={listModels}>{listing ? m.common_loading() : m.nestor_personal_list()}</Button
							>
						</div>
						{#if models.length}
							<select
								class="w-full min-w-0 rounded-lg border bg-background p-2 text-sm"
								id="model-list"
								aria-label={m.nestor_personal_choose()}
								value={manualModel ? ' ' : selectedModel}
								onchange={(e) => {
									manualModel = e.currentTarget.value === ' ';
									selectedModel = e.currentTarget.value.trim();
								}}
							>
								<option value="" disabled>{m.nestor_personal_choose()}</option>
								<option value=" ">{m.nestor_personal_custom()}</option>
								{#each models as id (id)}<option value={id}>{id}</option>{/each}
							</select>
						{:else if listFailed}<p role="status" class="text-xs">{m.nestor_personal_error()}</p>{/if}
						{#if !models.length && !manualModel}<Button
								variant="ghost"
								type="button"
								disabled={!!listing}
								size="sm"
								onclick={() => (manualModel = true)}>{m.nestor_personal_custom()}</Button
							>{/if}
						{#if manualModel}<Input
								id="chat-model"
								maxlength={128}
								autocomplete="off"
								spellcheck={false}
								bind:value={selectedModel}
							/>{/if}
						{#if manualModel || models.length}
							<Button
								size="sm"
								type="submit"
								disabled={!validModel || !!listing || !personalKey.trim() || /\s/.test(personalKey.trim())}
								>{m.nestor_personal_use()}</Button
							>{/if}
					</form>
				{/if}
			{/if}
		{/if}
	</div>
{:else if interfaceMode.adjustable}
	<p class="text-xs text-muted-foreground">{m.nestor_admin_api()}</p>
{/if}

{#if model && !keyForm}
	{#if !personal && user.isGlobalAdmin && (options.data?.local || options.data?.provider)}
		<div class="grid gap-2">
			<div class="flex flex-wrap gap-2">
				{#if options.data.local}<Button
						size="sm"
						aria-pressed={mode === 'local'}
						variant={mode === 'local' ? 'default' : 'outline'}
						onclick={() => chooseMode('local')}>{m.nestor_local_chat()}</Button
					>{/if}
				{#if options.data.provider}<Button
						size="sm"
						aria-pressed={mode === 'api'}
						variant={mode === 'api' ? 'default' : 'outline'}
						onclick={() => chooseMode('api')}>{m.nestor_api_chat()}</Button
					>{/if}
			</div>
			<p class="text-xs text-muted-foreground">
				{#if mode === 'api'}{m.nestor_api_notice({ host: options.data.provider ?? '' })}
				{:else if mode === 'local'}{m.nestor_local_notice()}
				{:else}{m.nestor_chat_offer()}{/if}
			</p>
		</div>
	{/if}
	{#if mode && turns.length && !answer}
		{@const last = turns[turns.length - 1]}
		<div class="grid gap-2 text-sm" aria-live="polite">
			{#if last}
				<p class="justify-self-end rounded-xl bg-muted px-3 py-2 wrap-anywhere">{last.question}</p>
				<p class="rounded-xl bg-primary/10 px-3 py-2 wrap-anywhere">{last.reply}</p>
			{/if}
		</div>
	{/if}
	<form onsubmit={ask} class="flex gap-2">
		<Input
			class="min-w-0"
			aria-label={m.nestor_question()}
			placeholder={m.nestor_question()}
			maxlength={240}
			autocomplete="off"
			spellcheck={false}
			disabled={!!pending}
			bind:value={input}
			oninput={() => {
				answer = undefined;
				smallTalk = '';
				failed = false;
			}}
		/>
		<Button type="submit" disabled={!input.trim() || !!pending}>{m.nestor_ask()}</Button>
	</form>
{/if}

<div aria-live="polite" class="empty:hidden">
	{#if pending}<p class="text-sm">{m.nestor_thinking()}</p>
	{:else if failed}<p class="text-sm" role="alert">{personal ? m.nestor_personal_failed() : m.nestor_chat_failed()}</p>
	{:else if smallTalk}<p class="rounded-xl bg-primary/10 p-3 text-sm">{smallTalk}</p>
	{:else if answer}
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
					{#if topic === 'minecraft'}
						{#key answer}
							<AssistantMinecraft question={answer.question} />
						{/key}
					{:else}
						<p>{guide.text}</p>
					{/if}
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

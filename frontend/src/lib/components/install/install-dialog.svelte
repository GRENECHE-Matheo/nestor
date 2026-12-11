<script lang="ts">
	import { resolve } from '$app/paths';
	import { page } from '$app/state';
	import { createMutation, createQuery } from '@tanstack/svelte-query';

	import Nestor from '#lib/components/nestor/nestor.svelte';
	import { Button } from '#lib/components/ui/button/index.js';
	import { CopyButton } from '#lib/components/ui/copy-button/index.js';
	import { Input } from '#lib/components/ui/input/index.js';
	import { Label } from '#lib/components/ui/label/index.js';
	import * as ResponsiveDialog from '#lib/components/ui/responsive-dialog/index.js';
	import { m } from '#lib/paraglide/messages.js';
	import { containerInventoryQuery } from '#lib/query/containers.js';
	import { installService } from '#lib/services/install-service.js';
	import { LOCAL_DOCKER_ENVIRONMENT_ID } from '#lib/stores/environment.store.svelte.js';
	import userStore from '#lib/stores/user-store.svelte.js';
	import type { InstallContext, InstallCredentials, InstallQuestion } from '#lib/types/install.js';
	import type { Template } from '#lib/types/template.js';
	import { extractApiErrorMessage } from '#lib/utils/api.js';
	import { hasPermission } from '#lib/utils/auth.js';
	import { detectApps } from '#lib/utils/home-board.svelte.js';
	import { interfaceMode } from '#lib/utils/interface-mode.svelte.js';

	import AppLink from './app-link.svelte';

	// « Ajouter » on a catalogue app: Nestor fills its settings by itself, asks only what he cannot guess, installs
	// it in the background, then gives its address (and the admin account he made, once).
	let { template, open = $bindable(false) }: { template: Template; open?: boolean } = $props();

	// What Nestor cannot know on the server: how the person reaches it, their time zone, who they are.
	function context(): InstallContext {
		const user = userStore.current;
		return {
			host: window.location.hostname,
			timeZone: Intl.DateTimeFormat().resolvedOptions().timeZone,
			email: user?.email ?? undefined,
			username: user?.username
		};
	}

	const planQuery = createQuery(() => ({
		queryKey: ['install', 'plan', template.id],
		queryFn: () => installService.plan(template.id, context()),
		enabled: open,
		staleTime: 0,
		retry: false
	}));
	const plan = $derived(planQuery.data);
	const name = $derived(plan?.name ?? template.name);

	// The answers start from Nestor's suggestions.
	let answers = $state<Record<string, string>>({});
	let answersFor = '';
	$effect(() => {
		if (plan && answersFor !== template.id) {
			answersFor = template.id;
			answers = Object.fromEntries(plan.questions.map((question) => [question.key, question.default ?? '']));
		}
	});

	let jobId = $state<string | null>(null);
	let failure = $state<string | null>(null);
	let credentials = $state<InstallCredentials | null>(null);

	const startMutation = createMutation(() => ({
		mutationFn: () => {
			const given = Object.fromEntries(Object.entries(answers).filter(([, value]) => value.trim() !== ''));
			return installService.install(template.id, context(), given);
		},
		onMutate: () => {
			failure = null;
		},
		onSuccess: (started) => {
			jobId = started.id;
		},
		onError: (error) => {
			failure = extractApiErrorMessage(error);
		}
	}));

	const jobQuery = createQuery(() => ({
		queryKey: ['install', 'job', jobId],
		queryFn: () => installService.job(jobId ?? ''),
		enabled: !!jobId,
		refetchInterval: (query) => (query.state.data?.state === 'done' || query.state.data?.state === 'failed' ? false : 1500),
		refetchOnWindowFocus: false
	}));
	const job = $derived(jobQuery.data);
	// The admin account comes once: it is kept here until the window closes.
	$effect(() => {
		if (job?.credentials) credentials = job.credentials;
	});

	// Nothing to ask: the click on « Ajouter » was enough, the install starts by itself.
	let autoStarted = false;
	$effect(() => {
		if (open && plan && plan.questions.length === 0 && !autoStarted && !jobId) {
			autoStarted = true;
			startMutation.mutate();
		}
	});

	const stage = $derived.by(() => {
		if (job?.state === 'done') return 'done';
		if (job?.state === 'failed' || failure || planQuery.isError) return 'failed';
		if (jobId || startMutation.isPending) return 'installing';
		if (plan && plan.questions.length > 0) return 'questions';
		return 'preparing';
	});
	const errorText = $derived(
		job?.state === 'failed' ? (job.error ?? '') : (failure ?? (planQuery.error ? extractApiErrorMessage(planQuery.error) : ''))
	);
	// The usual failures, said plainly; the technical message stays below, smaller.
	const errorReason = $derived.by(() => {
		const text = errorText.toLowerCase();
		if (/pull|manifest|image/.test(text) && /not found|unknown|denied/.test(text)) return m.install_error_image();
		if (/port is already allocated|address already in use|only one usage/.test(text)) return m.install_error_port();
		if (/no space left/.test(text)) return m.install_error_space();
		if (/timeout|timed out|deadline/.test(text)) return m.install_error_timeout();
		return '';
	});
	const missingRequired = $derived(
		(plan?.questions ?? []).some((question) => question.required && !(answers[question.key] ?? '').trim())
	);

	// The words of a setting's name, such as BOOKS_PATH → books, SONARR_API_KEY → Sonarr.
	const FOLDER_WORDS: Record<string, () => string> = {
		books: m.install_folder_books,
		audiobooks: m.install_folder_audiobooks,
		podcasts: m.install_folder_podcasts,
		movies: m.install_folder_movies,
		tv: m.install_folder_tv,
		music: m.install_folder_music,
		downloads: m.install_folder_downloads,
		photos: m.install_folder_photos,
		originals: m.install_folder_photos,
		media: m.install_folder_media,
		data: m.install_folder_media,
		library: m.install_folder_library,
		source: m.install_folder_source
	};
	function subject(key: string): string {
		return key
			.replace(/_(PATH|DIR|DIRECTORY|LOCATION|FOLDER|ROOT|URL|URI|HOST|API_KEY|APIKEY|TOKEN|KEY)$/, '')
			.toLowerCase()
			.replaceAll('_', ' ');
	}
	const titleCase = (text: string) => text.replace(/\b\w/g, (letter) => letter.toUpperCase());

	function label(question: InstallQuestion): string {
		const words = subject(question.key);
		switch (question.kind) {
			case 'folder':
				return m.install_question_folder({ what: FOLDER_WORDS[words]?.() ?? words });
			case 'email':
				return m.install_question_email();
			case 'url':
				return m.install_question_url({ app: titleCase(words) });
			case 'secret':
				return words === 'token' ? m.install_question_token() : m.install_question_secret({ app: titleCase(words) });
			default:
				return titleCase(question.key.toLowerCase().replaceAll('_', ' '));
		}
	}

	function help(question: InstallQuestion): string {
		switch (question.kind) {
			case 'folder':
				return m.install_question_folder_hint();
			case 'url':
				return question.hint ? m.install_question_example({ example: question.hint }) : '';
			case 'secret':
				return m.install_question_secret_hint();
			default:
				return question.hint ? m.install_question_example({ example: question.hint }) : '';
		}
	}

	const customizeHref = $derived(resolve(`/(app)/projects/new?templateId=${encodeURIComponent(template.id)}`));
	const env = LOCAL_DOCKER_ENVIRONMENT_ID;
	const inventory = createQuery(() => ({
		...containerInventoryQuery(env),
		enabled: open && stage === 'done' && !!job?.projectName && hasPermission('containers:read', env),
		staleTime: 0
	}));
	const installed = $derived.by(() => {
		if (
			!job?.projectName ||
			!inventory.data ||
			inventory.isFetching ||
			inventory.isError ||
			!hasPermission('containers:read', env)
		)
			return;
		const members = inventory.data.data.filter((item) => item.labels?.['com.docker.compose.project'] === job?.projectName);
		const apps = detectApps(members, page.url.hostname, page.url.origin, m.home_games_group());
		const candidates =
			apps.length === 1 ? apps : apps.filter((app) => app.url && (app.url === job?.url || app.setupUrl === job?.url));
		return candidates.length === 1 ? candidates[0] : undefined;
	});

	function manage() {
		const user = userStore.current;
		if (!user || !installed) return;
		open = false;
		void interfaceMode.showApp({ userId: user.id, tileId: installed.id, containerId: installed.container.id });
	}

	const address = $derived(job?.url && /^https?:\/\//i.test(job.url) ? job.url : undefined);
	const dashboard = $derived.by(() => {
		if (!address || !/adguard[ -]?home/i.test(name) || !URL.canParse(address)) return;
		const setup = job?.ports?.find((port) => port.container === 3000 && port.host === Number(new URL(address).port));
		const web = job?.ports?.find((port) => port.service === setup?.service && port.container === 80);
		if (setup && web) return `http://${page.url.hostname}:${web.host}`;
		return undefined;
	});
	const portsText = $derived((job?.ports ?? plan?.ports ?? []).map((port) => port.host).join(', '));
</script>

<ResponsiveDialog.Root bind:open title={stage === 'done' ? m.install_done({ name }) : name} contentClass="sm:max-w-lg">
	<div class="flex flex-col gap-4 py-2">
		{#if stage === 'preparing'}
			<div class="flex flex-col items-center gap-2 p-6 text-center">
				<Nestor pose="work" size={104} />
				<p class="font-medium">{m.install_preparing({ name })}</p>
			</div>
		{:else if stage === 'questions' && plan}
			<div class="flex items-center gap-3">
				<Nestor pose="idle" size={64} class="shrink-0" />
				<div class="flex flex-col gap-0.5">
					<p class="font-medium">{m.install_missing()}</p>
					<p class="text-xs text-muted-foreground">{m.install_filled()}</p>
				</div>
			</div>
			<form
				id="install-form"
				class="flex flex-col gap-4"
				onsubmit={(event) => {
					event.preventDefault();
					startMutation.mutate();
				}}
			>
				{#each plan.questions as question (question.key)}
					<div class="grid gap-1.5">
						<Label for="install-{question.key}">{label(question)}</Label>
						<Input
							id="install-{question.key}"
							type={question.kind === 'email' ? 'email' : question.kind === 'secret' ? 'password' : 'text'}
							bind:value={answers[question.key]}
							placeholder={question.default || question.hint || ''}
							autocomplete="off"
							spellcheck={false}
							required={question.required}
						/>
						{#if help(question)}<p class="text-xs text-muted-foreground">{help(question)}</p>{/if}
					</div>
				{/each}
			</form>
		{:else if stage === 'installing'}
			<div class="flex flex-col items-center gap-2 rounded-2xl border border-primary/30 bg-primary/5 p-6 text-center">
				<Nestor pose="take" size={112} />
				<p class="font-medium">{m.install_working({ name })}</p>
				<p class="text-xs text-muted-foreground">{m.install_working_hint()}</p>
				{#if portsText}<p class="text-xs text-muted-foreground">{m.install_ports({ ports: portsText })}</p>{/if}
			</div>
		{:else if stage === 'done'}
			<div class="grid justify-items-center gap-2 text-center">
				<Nestor pose="happy" size={80} />
				{#if installed}
					<Button onclick={manage}>{m.install_manage()}</Button>
					<p class="text-xs text-muted-foreground">{m.install_manage_hint()}</p>
				{/if}
			</div>
			{#if address}
				<div class="grid gap-2 border-t pt-4 {dashboard ? 'sm:grid-cols-2' : ''}">
					<AppLink url={address} secondary={!!installed} label={dashboard ? m.install_setup() : m.install_open({ name })} />
					{#if dashboard}<AppLink url={dashboard} secondary label={m.install_dashboard()} />{/if}
				</div>
			{/if}
			{#if portsText && !interfaceMode.simple}<p class="text-center text-xs text-muted-foreground">
					{m.install_ports({ ports: portsText })}
				</p>{/if}
			{#if credentials}
				<div class="flex flex-col gap-2 rounded-2xl border p-4">
					<p class="text-sm font-medium">{m.install_credentials()}</p>
					{#if credentials.username}
						<div class="flex items-center justify-between gap-2 text-sm">
							<span class="text-muted-foreground">{m.install_username()}</span>
							<span class="flex min-w-0 items-center gap-1 font-mono"
								><span class="truncate">{credentials.username}</span><CopyButton text={credentials.username} size="icon" /></span
							>
						</div>
					{/if}
					<div class="flex items-center justify-between gap-2 text-sm">
						<span class="text-muted-foreground">{m.install_password()}</span>
						<span class="flex min-w-0 items-center gap-1 font-mono"
							><span class="truncate">{credentials.password}</span><CopyButton text={credentials.password} size="icon" /></span
						>
					</div>
					<p class="text-xs text-muted-foreground">{m.install_credentials_hint()}</p>
				</div>
			{/if}
		{:else}
			<div class="flex flex-col items-center gap-2 rounded-2xl border border-destructive/30 bg-destructive/5 p-6 text-center">
				<Nestor pose="oops" size={112} />
				<p class="font-medium">{m.install_failed({ name })}</p>
				{#if errorReason}<p class="text-sm">{errorReason}</p>{/if}
				<p class="text-xs break-words text-muted-foreground">{errorText}</p>
			</div>
		{/if}
	</div>

	{#snippet footer()}
		<div class="flex flex-wrap items-center justify-between gap-2">
			<div>
				{#if stage === 'questions' || stage === 'preparing'}
					<Button variant="link" href={customizeHref}>{m.install_customize()}</Button>
				{:else if (stage === 'done' || stage === 'failed') && job?.projectId}
					<Button
						variant="link"
						href={resolve(`/(app)/projects/[projectId]?env=${encodeURIComponent(env)}&tab=services`, {
							projectId: job.projectId
						})}
					>
						{m.install_view_project()}
					</Button>
				{/if}
			</div>
			<div class="flex gap-2">
				{#if stage === 'questions'}
					<Button variant="ghost" onclick={() => (open = false)}>{m.common_cancel()}</Button>
					<Button type="submit" form="install-form" disabled={missingRequired || startMutation.isPending}>
						{m.install_start()}
					</Button>
				{:else}
					<Button variant="ghost" onclick={() => (open = false)}>{m.common_close()}</Button>
				{/if}
			</div>
		</div>
	{/snippet}
</ResponsiveDialog.Root>

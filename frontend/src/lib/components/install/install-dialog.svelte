<script lang="ts">
	import { resolve } from '$app/paths';
	import { page } from '$app/state';
	import { createMutation, createQuery, useQueryClient } from '@tanstack/svelte-query';
	import { untrack, type Snippet } from 'svelte';
	import { toast } from 'svelte-sonner';

	import Nestor from '#lib/components/nestor/nestor.svelte';
	import { Button } from '#lib/components/ui/button/index.js';
	import { Input } from '#lib/components/ui/input/index.js';
	import { Label } from '#lib/components/ui/label/index.js';
	import * as ResponsiveDialog from '#lib/components/ui/responsive-dialog/index.js';
	import { Spinner } from '#lib/components/ui/spinner/index.js';
	import { m } from '#lib/paraglide/messages.js';
	import { containerInventoryQuery } from '#lib/query/containers.js';
	import { installsQuery, jobEnded } from '#lib/query/installs.js';
	import { appReferencesQuery } from '#lib/query/projects.js';
	import { queryKeys } from '#lib/query/query-keys.js';
	import { installService } from '#lib/services/install-service.js';
	import { projectService } from '#lib/services/project-service.js';
	import { LOCAL_DOCKER_ENVIRONMENT_ID } from '#lib/stores/environment.store.svelte.js';
	import { appOrigin } from '#lib/stores/private-address.svelte.js';
	import userStore from '#lib/stores/user-store.svelte.js';
	import type { AppReference, InstallJob, InstallSource } from '#lib/types/install.js';
	import { extractApiErrorMessage } from '#lib/utils/api.js';
	import { hasPermission } from '#lib/utils/auth.js';
	import { detectApps } from '#lib/utils/home-board.svelte.js';
	import { interfaceMode } from '#lib/utils/interface-mode.svelte.js';

	import AppAccess from './app-access.svelte';
	import AppCredentials from './app-credentials.svelte';
	import InstallOptions from './install-options.svelte';
	import InstallQuestion from './install-question.svelte';
	import { givenAnswers, installContext, installErrorReason, missesAnswer } from './install.js';
	import JobLog from './job-log.svelte';

	let {
		source,
		started,
		title,
		busy = false,
		open = $bindable(false),
		onRestore,
		choose,
		about
	}: {
		/** The app to install; missing while the person chooses it in this window. */
		source?: InstallSource;
		/** An install that was started before, to see how it goes. */
		started?: InstallJob;
		title?: string;
		/** What is installed is about to change. */
		busy?: boolean;
		open?: boolean;
		onRestore?: (app: AppReference) => void;
		choose?: Snippet;
		/** Said about the app before it is installed. */
		about?: Snippet;
	} = $props();
	const client = useQueryClient();
	const env = LOCAL_DOCKER_ENVIRONMENT_ID;
	const references = createQuery(() => appReferencesQuery(env));

	const planQuery = createQuery(() => ({
		queryKey: ['install', 'plan', source?.key],
		queryFn: () => source!.plan(installContext()),
		enabled: open && !!source,
		refetchOnWindowFocus: false,
		refetchOnReconnect: false,
		gcTime: 0,
		staleTime: 0,
		retry: false
	}));
	const plan = $derived(planQuery.data);
	const name = $derived(plan?.name ?? source?.name ?? started?.name ?? title ?? '');
	const firstLaunch = $derived.by(() => {
		switch (plan?.base) {
			case 'adguard-home':
				return m.install_adguard_hint();
			case 'authentik':
				return m.install_authentik_hint();
			case 'bytestash':
				return m.install_bytestash_hint();
			default:
				return m.first_open_setup({ name });
		}
	});

	// The answers start from Nestor's suggestions.
	let answers = $state<Record<string, string>>({});
	let answersFor = '';
	let ports = $state<Record<string, number>>({});
	const login = $derived(plan?.account?.login);
	const questions = $derived((plan?.questions ?? []).filter((q) => q.key !== login));
	// The copies of this app already on the server: installing it again is a choice, made with « Install another copy ».
	const copies = $derived(
		(plan?.installed ?? []).map((copyName) => ({
			name: copyName,
			ref: (references.data ?? []).find((ref) => ref.name === copyName)
		}))
	);
	let anotherCopy = $state(false);
	$effect(() => {
		if (plan && source && answersFor !== source.key) {
			answersFor = source.key;
			ports = {};
			const initial = Object.fromEntries(plan.questions.map((question) => [question.key, question.default ?? '']));
			if (login) initial[login] = plan.account?.username ?? '';
			answers = initial;
		}
	});

	let jobId = $state(untrack(() => started?.id ?? null));
	let failure = $state<string | null>(null);
	let savedCredentials = $state(false);

	const startMutation = createMutation(() => ({
		mutationFn: () => source!.install(installContext(), givenAnswers(answers), { ...ports }, anotherCopy),
		onMutate: () => {
			failure = null;
		},
		onSuccess: (started) => {
			answers = {};
			jobId = started.id;
			void client.invalidateQueries({ queryKey: installsQuery().queryKey });
		},
		onError: (error) => {
			failure = extractApiErrorMessage(error);
		}
	}));

	const jobQuery = createQuery(() => ({
		queryKey: ['install', 'job', jobId],
		queryFn: () => installService.job(jobId ?? ''),
		enabled: !!jobId,
		refetchInterval: (query) => (jobEnded(query.state.data) ? false : 1500),
		refetchOnWindowFocus: false,
		refetchOnReconnect: false,
		gcTime: 0
	}));
	const job = $derived(jobQuery.data);
	const credentials = $derived(savedCredentials ? undefined : job?.credentials);
	$effect(() => {
		if (jobEnded(job)) {
			void client.invalidateQueries({ queryKey: installsQuery().queryKey });
			void client.invalidateQueries({ queryKey: queryKeys.projects.listPrefix(env) });
			void client.invalidateQueries({ queryKey: queryKeys.containers.listPrefix(env) });
		}
	});

	// Start or reinstall a copy already there: its data stays.
	const copyMutation = createMutation(() => ({
		mutationFn: ({ ref, mode }: { ref: AppReference; mode: 'up' | 'redeploy' }) =>
			projectService.deployProject(ref.id, mode, undefined, env),
		onSuccess: (_, { ref, mode }) => {
			toast.success(mode === 'up' ? m.install_copy_started({ name: ref.name }) : m.install_copy_reinstalled({ name: ref.name }));
			void client.invalidateQueries({ queryKey: queryKeys.projects.listPrefix(env) });
			void client.invalidateQueries({ queryKey: queryKeys.containers.listPrefix(env) });
			open = false;
		}
	}));

	const stage = $derived.by(() => {
		if (!source && !jobId) return 'choosing';
		if (job?.state === 'done') return 'done';
		if (job?.state === 'failed' || (planQuery.isError && !jobId)) return 'failed';
		if (jobId || startMutation.isPending) return 'installing';
		if (plan && copies.length > 0 && !anotherCopy) return 'installed';
		if (plan) return 'questions';
		return 'preparing';
	});
	const errorText = $derived(
		job?.state === 'failed' ? (job.error ?? '') : (failure ?? (planQuery.error ? extractApiErrorMessage(planQuery.error) : ''))
	);
	const errorReason = $derived(installErrorReason(errorText));
	const missingRequired = $derived((!!login && !answers[login]?.trim()) || missesAnswer(questions, answers));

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
		if (setup && web) return appOrigin(page.url.hostname, web.host);
		return undefined;
	});
	const site = $derived(dashboard ?? installed?.url ?? address);
	const setup = $derived(installed?.setupUrl ?? (dashboard ? address : undefined));
	const building = $derived(job?.state === 'building');
	// Once started, an install goes on without this window.
	const canLeave = $derived(stage !== 'installing' || !!jobId);
	// When the person says the port, or that there is none, only the server knows what comes of it.
	const plannedPorts = $derived(questions.some((question) => question.kind === 'port') ? [] : plan?.ports);
	const portsText = $derived((job?.ports ?? plannedPorts ?? []).map((port) => port.host).join(', '));
</script>

{#snippet buttons()}
	<div class="flex flex-wrap items-center justify-between gap-2">
		<div>
			{#if (stage === 'done' || stage === 'failed') && job?.projectId}
				<Button
					variant="link"
					href={resolve(`/(app)/projects/[projectId]?env=${encodeURIComponent(env)}&tab=services`, {
						projectId: job.projectId
					})}
				>
					{m.app_details()}
				</Button>
			{/if}
		</div>
		<div class="flex gap-2">
			{#if stage === 'installed'}
				<Button variant="ghost" onclick={() => (open = false)}>{m.common_cancel()}</Button>
				<Button variant="outline" disabled={copyMutation.isPending} onclick={() => (anotherCopy = true)}>
					{m.install_copy()}
				</Button>
			{:else if stage === 'questions'}
				<Button variant="ghost" onclick={() => (open = false)}>{m.common_cancel()}</Button>
				<Button type="submit" form="install-form" disabled={busy || missingRequired || startMutation.isPending}>
					{anotherCopy ? m.install_copy() : m.install_start()}
				</Button>
			{:else if canLeave}
				<Button variant="ghost" onclick={() => (open = false)}>{m.common_close()}</Button>
			{/if}
		</div>
	</div>
{/snippet}

<ResponsiveDialog.Root
	bind:open
	title={stage === 'done' ? m.install_done({ name }) : name}
	contentClass="sm:max-w-lg"
	dismissible={canLeave}
	footer={stage === 'choosing' ? undefined : buttons}
>
	<div class={['flex flex-col gap-4 py-2', stage === 'choosing' && 'pb-6']}>
		{#if stage === 'choosing'}
			{@render choose?.()}
		{:else if stage === 'preparing'}
			<div class="flex flex-col items-center gap-2 p-6 text-center">
				<Nestor pose="work" size={104} />
				<p class="font-medium">{m.install_preparing({ name })}</p>
			</div>
		{:else if stage === 'installed'}
			<div class="flex items-center gap-3">
				<Nestor pose="idle" size={64} class="shrink-0" />
				<div class="flex flex-col gap-0.5">
					<p class="font-medium">{m.install_already_title({ name })}</p>
					<p class="text-xs text-muted-foreground">{m.install_already_text()}</p>
				</div>
			</div>
			{#each copies as copy (copy.name)}
				{@const ref = copy.ref}
				{@const busy = copyMutation.isPending && copyMutation.variables?.ref.id === ref?.id}
				<section class="grid min-w-0 gap-3 rounded-xl border bg-card p-3">
					<p class="truncate text-sm font-medium">{copy.name}</p>
					{#if ref?.isArchived}
						<Button
							variant="outline"
							onclick={() => {
								open = false;
								onRestore?.(ref);
							}}>{m.restore_instead({ name: ref.name })}</Button
						>
					{:else if ref}
						<div class="grid gap-2 sm:grid-cols-3">
							<Button
								variant="outline"
								href={resolve(`/(app)/projects/[projectId]?env=${encodeURIComponent(env)}&tab=services`, { projectId: ref.id })}
								>{m.open()}</Button
							>
							<Button
								variant="outline"
								disabled={copyMutation.isPending}
								onclick={() => copyMutation.mutate({ ref, mode: 'up' })}
							>
								{#if busy && copyMutation.variables?.mode === 'up'}<Spinner />{/if}{m.install_start_again()}
							</Button>
							<Button
								variant="outline"
								disabled={copyMutation.isPending}
								onclick={() => copyMutation.mutate({ ref, mode: 'redeploy' })}
							>
								{#if busy && copyMutation.variables?.mode === 'redeploy'}<Spinner />{/if}{m.reinstall()}
							</Button>
						</div>
						<p class="text-xs text-muted-foreground">{m.install_reinstall_hint()}</p>
					{/if}
				</section>
			{/each}
			{#if copyMutation.isError}
				<p role="alert" class="text-sm break-words text-destructive">{extractApiErrorMessage(copyMutation.error)}</p>
			{/if}
		{:else if stage === 'questions' && plan}
			<div class="flex items-center gap-3">
				<Nestor pose="idle" size={64} class="shrink-0" />
				<div class="flex flex-col gap-0.5">
					<p class="font-medium">{questions.length ? m.review_options() : m.defaults_ready()}</p>
					<p class="text-xs text-muted-foreground">{m.before_install()}</p>
				</div>
			</div>
			{@render about?.()}
			{#if anotherCopy}
				<p class="rounded-xl border border-primary/30 bg-primary/5 p-3 text-sm">
					{m.another_installation({ name: plan.project })}
				</p>
			{/if}
			<form
				id="install-form"
				class="flex flex-col gap-4"
				onsubmit={(event) => {
					event.preventDefault();
					if (!busy && !missingRequired && !startMutation.isPending) startMutation.mutate();
				}}
			>
				{#if plan.account}
					{@const account = plan.account}
					<section class="grid gap-3 rounded-xl border bg-card p-3">
						<div class="grid gap-1">
							<h3 class="text-sm font-semibold">{m.first_login()}</h3>
							<p class="text-xs text-muted-foreground">{answers[account.secret] ? m.custom_login_hint() : m.prepare_access()}</p>
						</div>
						{#if login}
							<Label for="account-login">{account.email ? m.install_question_email() : m.install_username()}</Label>
							<Input
								id="account-login"
								type={account.email ? 'email' : 'text'}
								required
								maxlength={account.email ? 254 : 64}
								bind:value={answers[login]}
								autocomplete="off"
								spellcheck={false}
							/>
						{:else if account.username}
							<p class="text-sm">{m.install_username()} <strong>{account.username}</strong></p>
						{/if}
						<details>
							<summary class="cursor-pointer text-sm text-primary">{m.choose_password()}</summary>
							<Input
								class="mt-2"
								aria-label={m.install_password()}
								type="password"
								minlength={12}
								maxlength={128}
								pattern=".*\S.*"
								autocomplete="new-password"
								placeholder={m.password_minimum()}
								bind:value={answers[account.secret]}
							/>
						</details>
					</section>
				{:else if plan.url}
					<p class="rounded-xl border bg-card p-3 text-sm">{firstLaunch}</p>
				{/if}
				{#each questions as question (question.key)}
					<InstallQuestion {question} bind:value={answers[question.key]} />
				{/each}
				<InstallOptions {plan} templateId={source?.templateId} bind:answers bind:ports />
				{#if failure}
					<div role="alert" class="grid gap-2 text-sm text-destructive">
						{#if errorReason}<p>{errorReason}</p>{/if}
						<span class="text-xs break-words">{failure}</span>
					</div>
				{/if}
			</form>
		{:else if stage === 'installing'}
			<div class="flex flex-col items-center gap-2 rounded-2xl border border-primary/30 bg-primary/5 p-6 text-center">
				<Nestor pose="take" size={112} />
				<p class="font-medium">{building ? m.install_building({ name }) : m.install_working({ name })}</p>
				<p class="text-xs text-muted-foreground">{building ? m.install_building_wait() : m.install_wait()}</p>
				<JobLog log={job?.log} />
				{#if jobQuery.isError}
					<p role="alert" class="text-sm text-destructive">{extractApiErrorMessage(jobQuery.error)}</p>
					<Button variant="outline" onclick={() => void jobQuery.refetch()}>{m.common_retry()}</Button>
				{/if}
				{#if portsText}<p class="text-xs text-muted-foreground">{m.install_ports({ ports: portsText })}</p>{/if}
			</div>
		{:else if stage === 'done'}
			<div class="flex items-center gap-3">
				<Nestor pose="happy" size={62} class="shrink-0" />
				<p class="text-sm">{site ? m.open_to_complete({ name }) : m.manage_from_home()}</p>
			</div>
			{#if job?.silent}<p class="text-sm text-muted-foreground">{m.install_silent({ name })}</p>{/if}
			{#if credentials}<AppCredentials {credentials} onSaved={() => (savedCredentials = true)} />{/if}
			{#if site}
				<AppAccess
					{name}
					fresh
					url={site}
					setupUrl={setup}
					containerId={installed?.container.id}
					pages={installed?.webPages}
					dnsPort={installed?.dnsPort}
				/>
			{/if}
			{#if installed}
				<Button variant={site ? 'outline' : 'default'} onclick={manage}>{m.install_manage()}</Button>
			{/if}
			{#if portsText && !interfaceMode.simple}
				<p class="text-center text-xs text-muted-foreground">{m.install_ports({ ports: portsText })}</p>
			{/if}
		{:else}
			<div class="flex flex-col items-center gap-2 rounded-2xl border border-destructive/30 bg-destructive/5 p-6 text-center">
				<Nestor pose="oops" size={112} />
				<p class="font-medium">{m.install_failed({ name })}</p>
				{#if errorReason}<p class="text-sm">{errorReason}</p>{/if}
				<p class="max-w-full text-xs wrap-anywhere text-muted-foreground">{errorText}</p>
				<JobLog log={job?.log} open />
			</div>
		{/if}
	</div>
</ResponsiveDialog.Root>

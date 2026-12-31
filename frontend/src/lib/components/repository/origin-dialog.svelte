<script lang="ts">
	import { createMutation, createQuery, useQueryClient } from '@tanstack/svelte-query';
	import { untrack } from 'svelte';

	import InstallQuestion from '#lib/components/install/install-question.svelte';
	import { givenAnswers, installContext, installErrorReason, missesAnswer } from '#lib/components/install/install.js';
	import JobLog from '#lib/components/install/job-log.svelte';
	import Nestor from '#lib/components/nestor/nestor.svelte';
	import { Button } from '#lib/components/ui/button/index.js';
	import * as ResponsiveDialog from '#lib/components/ui/responsive-dialog/index.js';
	import { Spinner } from '#lib/components/ui/spinner/index.js';
	import { m } from '#lib/paraglide/messages.js';
	import { installsQuery, jobEnded } from '#lib/query/installs.js';
	import { queryKeys } from '#lib/query/query-keys.js';
	import { installService } from '#lib/services/install-service.js';
	import { LOCAL_DOCKER_ENVIRONMENT_ID } from '#lib/stores/environment.store.svelte.js';
	import type { InstallJob } from '#lib/types/install.js';
	import { extractApiErrorMessage } from '#lib/utils/api.js';
	import { formatDate } from '#lib/utils/formatting.js';
	import { interfaceMode } from '#lib/utils/interface-mode.svelte.js';
	import { toSafeHref } from '#lib/utils/navigation.js';

	import RepositoryRisks from './repository-risks.svelte';
	import { originQuery, versionName } from './repository.js';

	let {
		open = $bindable(false),
		projectId,
		name,
		commit,
		started,
		onChanged
	}: {
		open?: boolean;
		projectId: string;
		name: string;
		/** The version to look at first; the list of all of them without one. */
		commit?: string;
		/** A change that was started before, to see how it goes. */
		started?: string;
		onChanged?: () => void;
	} = $props();

	const env = LOCAL_DOCKER_ENVIRONMENT_ID;
	const client = useQueryClient();
	const originState = createQuery(() => ({ ...originQuery(projectId), enabled: open }));
	const origin = $derived(originState.data);

	let chosen = $state(untrack(() => commit));
	let answers = $state<Record<string, string>>({});
	let jobId = $state(untrack(() => started));
	const again = $derived(!!chosen && chosen === origin?.current.hash);
	const older = $derived(!again && !!origin?.versions.some((version) => version.hash === chosen));

	const preview = createQuery(() => ({
		queryKey: ['install', 'origin', projectId, 'preview', chosen],
		queryFn: () => installService.previewVersion(projectId, chosen!, installContext()),
		enabled: open && !!chosen && !jobId,
		refetchOnWindowFocus: false,
		retry: false,
		staleTime: 0,
		gcTime: 0
	}));
	const questions = $derived(preview.data?.questions ?? []);
	$effect(() => {
		answers = Object.fromEntries(questions.map((question) => [question.key, question.default ?? '']));
	});

	const change = createMutation(() => ({
		mutationFn: (to: string) => installService.changeVersion(projectId, to, installContext(), givenAnswers(answers)),
		onSuccess: (started) => {
			jobId = started.id;
			void client.invalidateQueries({ queryKey: originQuery(projectId).queryKey, exact: true });
			void client.invalidateQueries({ queryKey: installsQuery().queryKey });
		}
	}));
	const jobQuery = createQuery(() => ({
		// Whether someone looks is part of the question: the server tells the end of a change until it is seen.
		queryKey: ['install', 'job', jobId, open],
		queryFn: () => installService.job(jobId ?? '', !open),
		enabled: !!jobId,
		placeholderData: (former?: InstallJob) => (former?.id === jobId ? former : undefined),
		refetchInterval: (query) => (jobEnded(query.state.data) ? false : 1500),
		refetchOnWindowFocus: false,
		refetchOnReconnect: false,
		gcTime: 0
	}));
	const job = $derived(jobQuery.data);
	const ended = $derived(jobEnded(job));
	$effect(() => {
		if (!ended || jobQuery.isPlaceholderData) return;
		void client.invalidateQueries({ queryKey: installsQuery().queryKey });
		void client.invalidateQueries({ queryKey: originQuery(projectId).queryKey, exact: true });
		void client.invalidateQueries({ queryKey: queryKeys.projects.listPrefix(env) });
		void client.invalidateQueries({ queryKey: queryKeys.containers.listPrefix(env) });
		untrack(() => onChanged?.());
	});

	const stage = $derived.by(() => {
		if (job?.state === 'done') return 'done';
		if (job?.state === 'failed') return 'failed';
		if (jobId || change.isPending) return 'working';
		return chosen ? 'preview' : 'list';
	});
	const working = $derived.by(() => {
		switch (job?.state) {
			case 'building':
				return m.origin_building({ name });
			case 'starting':
			case 'checking':
				return m.origin_starting({ name });
			default:
				return m.origin_preparing({ name });
		}
	});
	const reason = $derived(installErrorReason(job?.error ?? ''));
	const action = $derived.by(() => {
		if (again) return m.build_rebuild();
		return older ? m.origin_go_back() : m.common_update();
	});

	function backToList() {
		change.reset();
		jobId = undefined;
		chosen = undefined;
	}
</script>

<ResponsiveDialog.Root bind:open title={m.origin_versions_of({ name })} contentClass="sm:max-w-lg">
	<div class="flex min-w-0 flex-col gap-4 py-2 text-sm">
		{#if stage === 'list'}
			{#if origin}
				<section class="grid gap-2 rounded-xl border bg-card p-3">
					<p class="text-xs text-muted-foreground">{m.origin_running()}</p>
					<p class="font-medium wrap-anywhere">{versionName(origin.current)}</p>
					{#if origin.built}
						<div>
							<Button size="sm" variant="outline" disabled={!!origin.job} onclick={() => (chosen = origin.current.hash)}>
								{m.build_rebuild()}
							</Button>
						</div>
					{/if}
				</section>
				{#if origin.versions.length}
					<section class="grid gap-2">
						<h3 class="font-semibold">{m.origin_before()}</h3>
						<ul class="divide-y rounded-xl border">
							{#each origin.versions as version (version.hash)}
								<li class="flex items-center gap-3 p-3">
									<div class="grid min-w-0 flex-1 gap-0.5">
										<p class="wrap-anywhere">{versionName(version)}</p>
										<p class="text-xs text-muted-foreground">
											{m.origin_installed_on({ date: formatDate(version.installedAt) })}
										</p>
									</div>
									<Button
										size="sm"
										variant="outline"
										class="shrink-0"
										disabled={!!origin.job}
										onclick={() => (chosen = version.hash)}
									>
										{m.origin_go_back()}
									</Button>
								</li>
							{/each}
						</ul>
					</section>
				{:else}
					<p class="text-muted-foreground">{m.origin_none_before()}</p>
				{/if}
			{:else if originState.isError}
				<p role="alert" class="text-destructive">{extractApiErrorMessage(originState.error)}</p>
			{:else}
				<p class="flex items-center gap-2 text-muted-foreground" role="status"><Spinner class="size-4" />{m.common_loading()}</p>
			{/if}
		{:else if stage === 'preview'}
			{#if preview.data}
				<section class="grid gap-2 rounded-xl border bg-card p-3">
					<p class="font-medium wrap-anywhere">{versionName(preview.data.commit)}</p>
					{#if preview.data.compare && !again}
						<a
							href={toSafeHref(preview.data.compare)}
							target="_blank"
							rel="external noopener noreferrer"
							class="text-primary hover:underline">{m.origin_see_changes()}</a
						>
					{/if}
				</section>
				<RepositoryRisks risks={preview.data.risks} title={m.origin_new_risks()} />
				<form
					id="origin-form"
					class={questions.length ? 'flex flex-col gap-4' : 'hidden'}
					onsubmit={(event) => {
						event.preventDefault();
						if (chosen && !missesAnswer(questions, answers) && !change.isPending) change.mutate(chosen);
					}}
				>
					{#if questions.length}<p>{m.origin_questions()}</p>{/if}
					{#each questions as question (question.key)}
						<InstallQuestion {question} bind:value={answers[question.key]} />
					{/each}
				</form>
				<p class="text-muted-foreground">
					{#if older}{m.origin_older_hint()}{:else if again}{m.origin_again_hint()}{:else}{m.origin_newer_hint()}{/if}
				</p>
				{#if preview.data.fileChanged && !interfaceMode.simple}
					<p class="text-muted-foreground">{m.origin_file_changed({ file: origin?.file ?? 'compose.yaml' })}</p>
				{/if}
				{#if change.isError}
					<p role="alert" class="wrap-anywhere text-destructive">{extractApiErrorMessage(change.error)}</p>
				{/if}
			{:else if preview.isError}
				<div role="alert" class="grid justify-items-start gap-2">
					<p class="wrap-anywhere text-destructive">{extractApiErrorMessage(preview.error)}</p>
					<Button size="sm" variant="outline" onclick={() => void preview.refetch()}>{m.common_retry()}</Button>
				</div>
			{:else}
				<p class="flex items-center gap-2 text-muted-foreground" role="status">
					<Spinner class="size-4" />{m.origin_reading()}
				</p>
			{/if}
		{:else if stage === 'working'}
			<div class="flex flex-col items-center gap-2 rounded-2xl border border-primary/30 bg-primary/5 p-6 text-center">
				<Nestor pose="take" size={112} />
				<p class="font-medium" role="status">{working}</p>
				<p class="text-xs text-muted-foreground">{m.origin_working_hint()}</p>
				{#if jobQuery.isError}
					<p role="alert" class="text-destructive">{extractApiErrorMessage(jobQuery.error)}</p>
					<Button variant="outline" onclick={() => void jobQuery.refetch()}>{m.common_retry()}</Button>
				{/if}
				<JobLog log={job?.log} />
			</div>
		{:else if stage === 'done'}
			<div class="flex items-center gap-3" role="status">
				<Nestor pose="happy" size={62} class="shrink-0" />
				<div class="grid min-w-0 gap-1">
					<p class="font-medium">{m.origin_done({ name })}</p>
					{#if origin}<p class="wrap-anywhere text-muted-foreground">{versionName(origin.current)}</p>{/if}
					{#if job?.silent}<p class="text-muted-foreground">{m.install_silent({ name })}</p>{/if}
				</div>
			</div>
		{:else}
			<div
				class="flex flex-col items-center gap-2 rounded-2xl border border-destructive/30 bg-destructive/5 p-6 text-center"
				role="alert"
			>
				<Nestor pose="oops" size={112} />
				<p class="font-medium">{m.origin_failed({ name })}</p>
				<p>{job?.restored ? m.origin_restored() : reason}</p>
				{#if job?.restored && reason}<p>{reason}</p>{/if}
				<p class="max-w-full text-xs wrap-anywhere text-muted-foreground">{job?.error}</p>
				<JobLog log={job?.log} open />
			</div>
		{/if}
	</div>

	{#snippet footer()}
		<div class="flex flex-wrap items-center justify-end gap-2">
			{#if stage === 'preview'}
				<Button variant="ghost" class="mr-auto" onclick={backToList}>{m.origin_versions()}</Button>
				<Button variant="ghost" onclick={() => (open = false)}>{m.common_cancel()}</Button>
				<Button type="submit" form="origin-form" disabled={!preview.data || missesAnswer(questions, answers) || change.isPending}>
					{action}
				</Button>
			{:else}
				{#if stage === 'failed'}
					<Button variant="ghost" class="mr-auto" onclick={backToList}>{m.origin_versions()}</Button>
				{/if}
				<Button variant="ghost" onclick={() => (open = false)}>{m.common_close()}</Button>
			{/if}
		</div>
	{/snippet}
</ResponsiveDialog.Root>

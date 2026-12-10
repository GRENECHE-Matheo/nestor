<script lang="ts">
	import { toast } from 'svelte-sonner';

	import { Button } from '#lib/components/ui/button/index.js';
	import { Checkbox } from '#lib/components/ui/checkbox/index.js';
	import * as Dialog from '#lib/components/ui/dialog/index.js';
	import { Input } from '#lib/components/ui/input/index.js';
	import { Label } from '#lib/components/ui/label/index.js';
	import * as RadioGroup from '#lib/components/ui/radio-group/index.js';
	import { Textarea } from '#lib/components/ui/textarea/index.js';
	import { BugIcon, CopyIcon, ExternalLinkIcon, LightbulbIcon } from '#lib/icons/index.js';
	import { m } from '#lib/paraglide/messages.js';
	import { versionStore } from '#lib/stores/version.store.svelte.js';
	import { copyText } from '#lib/utils/clipboard.js';
	import { issueUrl, reportText, technicalInfo, type ProblemReport, type ReportKind } from '#lib/utils/report-problem.js';

	let { open = $bindable(false) }: { open?: boolean } = $props();

	let kind = $state<ReportKind>('bug');
	let title = $state('');
	let details = $state('');
	let steps = $state('');
	let includeInfo = $state(true);

	const info = $derived(open ? technicalInfo(versionStore.current?.displayVersion) : '');
	const ready = $derived(title.trim().length > 0 && details.trim().length > 0);
	const report = $derived<ProblemReport>({
		kind,
		title,
		details,
		steps,
		technicalInfo: includeInfo ? info : undefined
	});

	const kinds = [
		{ value: 'bug', icon: BugIcon, label: m.report_kind_bug, hint: m.report_kind_bug_hint },
		{ value: 'idea', icon: LightbulbIcon, label: m.report_kind_idea, hint: m.report_kind_idea_hint }
	] as const;

	function reset() {
		kind = 'bug';
		title = '';
		details = '';
		steps = '';
		includeInfo = true;
	}

	function continueOnGithub(event: SubmitEvent) {
		event.preventDefault();
		if (!ready) return;
		window.open(issueUrl(report), '_blank', 'noopener,noreferrer');
		open = false;
		reset();
	}

	async function copy() {
		try {
			await copyText(reportText(report));
			toast.success(m.report_copied());
		} catch {
			toast.error(m.report_copy_failed());
		}
	}
</script>

<Dialog.Root bind:open>
	<Dialog.Content class="max-w-lg">
		<Dialog.Header>
			<Dialog.Title>{m.report_title()}</Dialog.Title>
			<Dialog.Description>{m.report_description()}</Dialog.Description>
		</Dialog.Header>

		<form class="flex flex-col gap-4" onsubmit={continueOnGithub}>
			<RadioGroup.Root
				value={kind}
				onValueChange={(value) => (kind = value === 'idea' ? 'idea' : 'bug')}
				aria-label={m.report_kind()}
			>
				<div class="grid grid-cols-2 gap-2">
					{#each kinds as option (option.value)}
						<label
							class="flex cursor-pointer items-start gap-3 rounded-lg border p-3 transition-colors hover:bg-accent/40 {kind ===
							option.value
								? 'border-primary/60 bg-primary/10'
								: 'border-border/60'}"
						>
							<RadioGroup.Item value={option.value} class="sr-only" />
							<option.icon class="mt-0.5 size-5 shrink-0 text-primary" />
							<span class="flex flex-col gap-0.5">
								<span class="text-sm font-medium">{option.label()}</span>
								<span class="text-xs text-muted-foreground">{option.hint()}</span>
							</span>
						</label>
					{/each}
				</div>
			</RadioGroup.Root>

			<div class="flex flex-col gap-2">
				<Label for="report-title">{m.report_field_title()}</Label>
				<Input
					id="report-title"
					bind:value={title}
					maxlength={120}
					required
					placeholder={kind === 'bug' ? m.report_title_placeholder_bug() : m.report_title_placeholder_idea()}
				/>
			</div>

			<div class="flex flex-col gap-2">
				<Label for="report-details">{kind === 'bug' ? m.report_field_what() : m.report_field_idea()}</Label>
				<Textarea
					id="report-details"
					bind:value={details}
					maxlength={3000}
					rows={4}
					required
					placeholder={kind === 'bug' ? m.report_what_placeholder() : m.report_idea_placeholder()}
				/>
			</div>

			{#if kind === 'bug'}
				<div class="flex flex-col gap-2">
					<Label for="report-steps">{m.report_field_steps()}</Label>
					<Textarea id="report-steps" bind:value={steps} maxlength={3000} rows={3} placeholder={m.report_steps_placeholder()} />
				</div>
			{/if}

			<div class="flex flex-col gap-2">
				<div class="flex items-center gap-2">
					<Checkbox id="report-info" checked={includeInfo} onCheckedChange={(value) => (includeInfo = value === true)} />
					<Label for="report-info" weight="normal">{m.report_include_info()}</Label>
				</div>
				{#if includeInfo}
					<pre
						class="max-h-28 overflow-auto rounded-lg border border-border/60 bg-muted/30 p-3 text-xs whitespace-pre-wrap text-muted-foreground">{info}</pre>
				{/if}
			</div>

			<p class="text-xs text-muted-foreground">{m.report_github_note()}</p>

			<Dialog.Footer class="flex-wrap sm:justify-between">
				<Button type="button" variant="ghost" disabled={!ready} onclick={copy}>
					<CopyIcon class="size-4" />{m.report_copy()}
				</Button>
				<Button type="submit" disabled={!ready}>
					<ExternalLinkIcon class="size-4" />{m.report_continue()}
				</Button>
			</Dialog.Footer>
		</form>
	</Dialog.Content>
</Dialog.Root>

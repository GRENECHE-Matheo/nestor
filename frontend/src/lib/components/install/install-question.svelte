<script lang="ts">
	import { Checkbox } from '#lib/components/ui/checkbox/index.js';
	import { Input } from '#lib/components/ui/input/index.js';
	import { Label } from '#lib/components/ui/label/index.js';
	import { m } from '#lib/paraglide/messages.js';
	import type { InstallQuestion } from '#lib/types/install.js';
	import { toSafeHref } from '#lib/utils/navigation.js';

	import { questionHelp, questionLabel } from './install.js';

	let { question, value = $bindable() }: { question: InstallQuestion; value: string | undefined } = $props();

	// A bot or a task has no page to open: its port is 0.
	const NO_PAGE = '0';
	const id = $derived(`install-${question.key}`);
	const help = $derived(questionHelp(question));
	const noPage = $derived(question.kind === 'port' && value === NO_PAGE);
	const type = $derived.by(() => {
		if (question.kind === 'secret') return 'password';
		return question.kind === 'port' ? 'number' : 'text';
	});
</script>

<div class="grid gap-1.5">
	{#if question.kind === 'terms'}
		<div class="flex items-center gap-2">
			<Checkbox {id} checked={value === 'true'} onCheckedChange={(checked) => (value = checked ? 'true' : '')} />
			<Label for={id}>{questionLabel(question)}</Label>
		</div>
		<p class="text-xs text-muted-foreground">
			{help}
			{#if question.hint}
				<a
					href={toSafeHref(question.hint)}
					target="_blank"
					rel="external noopener noreferrer"
					class="text-primary hover:underline">{m.read_terms()}</a
				>
			{/if}
		</p>
	{:else}
		<Label for={id}>{questionLabel(question)}</Label>
	{/if}
	{#if question.kind === 'port'}
		{#if !noPage}
			<Input
				{id}
				{type}
				min={1}
				max={65535}
				step={1}
				class="w-32"
				bind:value={() => value, (typed) => (value = String(typed ?? ''))}
			/>
			<p class="text-xs text-muted-foreground">{help}</p>
		{/if}
		<div class="flex items-center gap-2 pt-1">
			<Checkbox
				id="{id}-none"
				checked={noPage}
				onCheckedChange={(checked) => (value = checked ? NO_PAGE : (question.default ?? ''))}
			/>
			<Label for="{id}-none">{m.install_question_no_page()}</Label>
		</div>
	{:else if question.kind !== 'terms'}
		<Input
			{id}
			{type}
			bind:value
			placeholder={question.default || question.hint || ''}
			autocomplete="off"
			spellcheck={false}
			required={question.required}
		/>
		{#if help}<p class="text-xs text-muted-foreground">{help}</p>{/if}
	{/if}
</div>

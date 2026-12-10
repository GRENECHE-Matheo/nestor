<script lang="ts">
	import ReportProblemDialog from '#lib/components/dialogs/report-problem-dialog.svelte';
	import * as Tooltip from '#lib/components/ui/tooltip/index.js';
	import { FeedbackIcon } from '#lib/icons/index.js';
	import { m } from '#lib/paraglide/messages.js';

	// Always in the sidebar footer, so a problem or an idea can be sent from any page.
	let { collapsed = false }: { collapsed?: boolean } = $props();

	let open = $state(false);
</script>

{#if collapsed}
	<Tooltip.Root>
		<Tooltip.Trigger>
			{#snippet child({ props })}
				<button
					{...props}
					type="button"
					onclick={() => (open = true)}
					aria-label={m.feedback_button()}
					class="mx-auto flex size-9 items-center justify-center rounded-xl text-primary transition-colors hover:bg-primary/10 focus-visible:ring-2 focus-visible:ring-ring focus-visible:outline-hidden"
				>
					<FeedbackIcon class="size-5" aria-hidden="true" />
				</button>
			{/snippet}
		</Tooltip.Trigger>
		<Tooltip.Content side="right">{m.feedback_button()}</Tooltip.Content>
	</Tooltip.Root>
{:else}
	<button
		type="button"
		onclick={() => (open = true)}
		class="inline-flex h-7 shrink-0 items-center gap-1.5 rounded-full bg-primary/10 px-2.5 text-xs font-medium text-primary transition-colors hover:bg-primary/20 focus-visible:ring-2 focus-visible:ring-ring focus-visible:outline-hidden"
	>
		<FeedbackIcon class="size-3.5" aria-hidden="true" />
		{m.feedback_button()}
	</button>
{/if}

<ReportProblemDialog bind:open />

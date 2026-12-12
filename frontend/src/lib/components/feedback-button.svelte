<script lang="ts">
	import ReportProblemDialog from '#lib/components/dialogs/report-problem-dialog.svelte';
	import { FeedbackIcon } from '#lib/icons/index.js';
	import { m } from '#lib/paraglide/messages.js';

	// In the bar under every page, bottom right: a problem or an idea can be sent from anywhere.
	let open = $state(false);
</script>

<button
	type="button"
	onclick={() => (open = true)}
	class="inline-flex h-8 items-center gap-2 rounded-full border border-primary/35 bg-primary/15 px-3.5 text-sm font-medium text-primary transition-colors hover:bg-primary/20 focus-visible:ring-2 focus-visible:ring-ring focus-visible:outline-hidden"
>
	<FeedbackIcon class="size-4 shrink-0" aria-hidden="true" />
	{m.feedback_button()}
</button>

<ReportProblemDialog bind:open />

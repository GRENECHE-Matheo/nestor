<script lang="ts">
	import { Button } from '#lib/components/ui/button/index.js';
	import { CopyButton } from '#lib/components/ui/copy-button/index.js';
	import type { AppBackups } from '#lib/hooks/use-app-backups.svelte.js';
	import { m } from '#lib/paraglide/messages.js';

	let { backups }: { backups: AppBackups } = $props();

	// Neither the key nor a way to read it from here is shown: it opens every secret that Nestor keeps.
	const command = 'docker inspect nestor | grep ENCRYPTION_KEY';
</script>

<section class="grid gap-3 rounded-2xl border border-warning/40 bg-warning/5 p-4 text-sm" aria-labelledby="key-notice">
	<div class="grid gap-1">
		<h2 id="key-notice" class="font-semibold">{m.recovery_key_title()}</h2>
		<p>{m.recovery_key_text()}</p>
	</div>
	<ol class="grid list-decimal gap-2 pl-5">
		<li>
			{m.recovery_key_read()}
			<span class="mt-1 flex items-center gap-2 rounded-lg border bg-background/60 py-1 pr-1 pl-3">
				<code class="min-w-0 flex-1 text-xs wrap-anywhere">{command}</code>
				<CopyButton text={command} size="icon" class="size-7 shrink-0" />
			</span>
		</li>
		<li>{m.recovery_key_write({ file: '.env', name: 'NESTOR_ENCRYPTION_KEY' })}</li>
	</ol>
	<Button size="sm" variant="outline" class="justify-self-start" onclick={() => backups.noteKey()}>{m.recovery_key_done()}</Button
	>
</section>

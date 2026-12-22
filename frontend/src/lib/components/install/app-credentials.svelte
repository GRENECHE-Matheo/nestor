<script lang="ts">
	import { Button } from '#lib/components/ui/button/index.js';
	import { CopyButton } from '#lib/components/ui/copy-button/index.js';
	import { m } from '#lib/paraglide/messages.js';
	import type { InstallCredentials } from '#lib/types/install.js';

	let { credentials, onSaved }: { credentials: InstallCredentials; onSaved: () => void } = $props();
	let show = $state(false);
</script>

<section class="grid min-w-0 gap-2 rounded-xl border bg-card p-3 text-sm">
	<h3 class="font-semibold">{m.your_new_login()}</h3>
	{#if credentials.username}
		<div class="flex items-center justify-between gap-2">
			<span class="text-muted-foreground">{m.install_username()}</span>
			<span class="flex min-w-0 items-center gap-1 font-mono">
				<span class="break-all">{credentials.username}</span>
				<CopyButton text={credentials.username} size="icon" />
			</span>
		</div>
	{/if}
	<div class="flex items-center gap-1">
		<code class="min-w-0 flex-1 break-all" aria-label={m.install_password()}>{show ? credentials.password : '••••••••••••'}</code>
		<Button size="sm" variant="ghost" onclick={() => (show = !show)}>{show ? m.common_hide() : m.common_show()}</Button>
		<CopyButton text={credentials.password} size="icon" />
	</div>
	<p class="text-xs text-muted-foreground">{m.one_time_password_notice()}</p>
	<Button size="sm" variant="outline" onclick={onSaved}>{m.git_account_saved()}</Button>
</section>

<script lang="ts">
	import { Badge } from '#lib/components/ui/badge/index.js';
	import { Skeleton } from '#lib/components/ui/skeleton/index.js';
	import { isGiven, type AppChoices } from '#lib/hooks/use-app-choices.svelte.js';
	import { ArrowRightIcon } from '#lib/icons/index.js';
	import { m } from '#lib/paraglide/messages.js';
	import { getLocale } from '#lib/paraglide/runtime.js';
	import type { User } from '#lib/types/user.js';
	import { accountName, readAccess } from '#lib/utils/account-access.js';
	import { formatRelativeTime } from '#lib/utils/formatting.js';

	import AccountAvatar from './account-avatar.svelte';

	let { user, choices, you, onOpen }: { user: User; choices: AppChoices; you: boolean; onOpen: () => void } = $props();

	const NAMED_APPS = 3;
	const summary = $derived.by(() => {
		const access = readAccess(user);
		if (access === 'none') return m.accounts_sum_none();
		if (access === 'custom') return m.accounts_sum_custom();
		if (access.level === 'admin') return m.accounts_sum_admin();
		const say = access.level === 'operate' ? m.accounts_sum_operate : m.accounts_sum_open;
		if (access.apps === 'all') return say({ apps: m.accounts_sum_all() });
		if (choices.loading) return undefined;
		if (!choices.ready) return say({ apps: m.accounts_sum_count({ count: access.apps.length }) });
		const names = choices.list.filter((app) => !app.isSetAside && isGiven(app, access)).map((app) => app.name);
		if (names.length === 0) return m.accounts_sum_none();
		return say({
			apps:
				names.length > NAMED_APPS
					? m.accounts_sum_count({ count: names.length })
					: new Intl.ListFormat(getLocale(), { type: 'conjunction' }).format(names)
		});
	});
</script>

<button
	type="button"
	onclick={onOpen}
	class="flex w-full items-center gap-3 px-4 py-3 text-left transition-colors outline-none hover:bg-accent/40 focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-inset"
>
	<AccountAvatar {user} />
	<span class="grid min-w-0 flex-1 gap-0.5">
		<span class="flex min-w-0 items-center gap-2">
			<span class="truncate font-medium">{accountName(user)}</span>
			{#if you}<Badge variant="secondary">{m.accounts_you()}</Badge>{/if}
			{#if user.disabled}<Badge variant="outline">{m.common_disabled()}</Badge>{/if}
		</span>
		{#if summary}
			<span class="text-sm wrap-anywhere text-muted-foreground">{summary}</span>
		{:else}
			<Skeleton class="h-5 w-48 max-w-full" />
		{/if}
		{#if !you}
			<span class="text-xs text-muted-foreground">
				{user.lastLogin ? m.accounts_last({ when: formatRelativeTime(user.lastLogin) }) : m.accounts_never()}
			</span>
		{/if}
	</span>
	<ArrowRightIcon class="size-4 shrink-0 text-muted-foreground" />
</button>

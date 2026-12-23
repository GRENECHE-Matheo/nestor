<script lang="ts">
	import * as Avatar from '#lib/components/ui/avatar/index.js';
	import type { User } from '#lib/types/user.js';
	import { accountName } from '#lib/utils/account-access.js';

	let { user }: { user: User } = $props();

	const name = $derived(accountName(user));
</script>

<Avatar.Root class="size-10" aria-hidden="true">
	{#if user.avatarUrl}
		<Avatar.Image src={`${user.avatarUrl}?t=${user.updatedAt}`} alt="" />
	{/if}
	<Avatar.Fallback>{name.charAt(0).toUpperCase()}</Avatar.Fallback>
</Avatar.Root>

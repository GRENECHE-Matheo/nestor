<script lang="ts">
	import { toast } from 'svelte-sonner';

	import { openConfirmDialog } from '#lib/components/confirm-dialog/index.js';
	import { Button } from '#lib/components/ui/button/index.js';
	import * as DropdownMenu from '#lib/components/ui/dropdown-menu/index.js';
	import { EllipsisIcon, LockIcon, TrashIcon, UserIcon } from '#lib/icons/index.js';
	import { m } from '#lib/paraglide/messages.js';
	import type { FileSharing, FileSharingChange } from '#lib/types/file-sharing.js';
	import { levelOf } from '#lib/utils/file-sharing.js';

	import PasswordDialog from './password-dialog.svelte';

	let {
		sharing,
		locked,
		save
	}: {
		sharing: FileSharing;
		locked: boolean;
		save: (change: FileSharingChange) => Promise<string>;
	} = $props();

	let changing = $state<string>();
	let open = $state(false);

	const opens = (person: string) => sharing.shares.filter((share) => levelOf(share, person) !== 'none').map(({ name }) => name);

	function remove(person: string) {
		const { shares, people, revision } = sharing;
		openConfirmDialog({
			title: m.sharing_person_remove_title({ name: person }),
			message: m.sharing_person_remove_text(),
			confirm: {
				label: m.common_remove(),
				destructive: true,
				action: async () => {
					const others = (names: string[]) => names.filter((name) => name !== person);
					const problem = await save({
						revision,
						shares: shares.map((share) => ({
							...share,
							writers: others(share.writers),
							readers: others(share.readers)
						})),
						people: others(people).map((name) => ({ name }))
					});
					if (problem) toast.error(m.common_action_failed(), { description: problem });
				}
			}
		});
	}
</script>

<section class="flex flex-col gap-3" aria-labelledby="sharing-people">
	<div>
		<h2 id="sharing-people" class="font-semibold">{m.sharing_people()}</h2>
		<p class="text-sm text-muted-foreground">{m.sharing_people_text()}</p>
	</div>
	<ul class="divide-y overflow-hidden rounded-2xl border bg-card mobile-layout:rounded-3xl mobile-layout:border-0">
		{#each sharing.people as person (person)}
			{@const folders = opens(person)}
			<li class="flex items-center gap-3 px-4 py-3">
				<span class="grid size-10 shrink-0 place-items-center rounded-xl bg-primary/10 text-primary-text">
					<UserIcon class="size-5" />
				</span>
				<div class="min-w-0 flex-1">
					<p class="truncate font-medium">{person}</p>
					<p class="text-sm wrap-anywhere text-muted-foreground">
						{folders.length > 0 ? folders.join(', ') : m.sharing_person_nothing()}
					</p>
				</div>
				<DropdownMenu.Root>
					<DropdownMenu.Trigger>
						{#snippet child({ props })}
							<Button
								{...props}
								variant="ghost"
								size="icon"
								class="size-9 shrink-0 mobile-layout:size-11"
								disabled={locked}
								aria-label={m.sharing_person_options({ name: person })}
							>
								<EllipsisIcon class="size-4" />
							</Button>
						{/snippet}
					</DropdownMenu.Trigger>
					<DropdownMenu.Content align="end">
						<DropdownMenu.Item
							onclick={() => {
								changing = person;
								open = true;
							}}
						>
							<LockIcon class="size-4" />{m.accounts_new_password()}
						</DropdownMenu.Item>
						<DropdownMenu.Separator />
						<DropdownMenu.Item variant="destructive" onclick={() => remove(person)}>
							<TrashIcon class="size-4" />{m.common_remove()}
						</DropdownMenu.Item>
					</DropdownMenu.Content>
				</DropdownMenu.Root>
			</li>
		{/each}
	</ul>
</section>

{#if changing && open}
	<PasswordDialog bind:open person={changing} {sharing} {save} />
{/if}

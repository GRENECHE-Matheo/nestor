<script lang="ts">
	import { Badge } from '#lib/components/ui/badge/index.js';
	import { m } from '#lib/paraglide/messages.js';
	import type { BackupStatus } from '#lib/types/backup.js';
	import { backupStatusLabel, backupStatusVariant } from '#lib/utils/backups.js';

	// gap is what a good copy lacks.
	let { status, gap }: { status: BackupStatus; gap?: string } = $props();
</script>

{#if gap}
	<Badge variant="amber" title={gap}>{m.incomplete()}</Badge>
{:else}
	<Badge variant={backupStatusVariant(status)}>{backupStatusLabel(status)}</Badge>
{/if}

<script lang="ts">
	import { resolve } from '$app/paths';

	import ResourceErrorPage from '#lib/components/resource-error-page.svelte';
	import { m } from '#lib/paraglide/messages.js';
</script>

<ResourceErrorPage
	fallbackTitle={m.common_load_failed({ resource: m.project() })}
	backLabel={m.back_to_apps()}
	backHref={resolve('/(app)/projects')}
/>

<script lang="ts">
	import { resolve } from '$app/paths';

	import SettingsIndexPage from '#lib/components/settings/settings-index-page.svelte';
	import { getSettingsSubpageUrlsInNavOrder } from '#lib/config/navigation-config.js';
	import { UserIcon, UsersIcon } from '#lib/icons/index.js';
	import { m } from '#lib/paraglide/messages.js';
	import { canReachAccessSurfaceUrl } from '#lib/utils/auth.js';

	import type { PageProps } from './$types';

	let { data }: PageProps = $props();

	const accountPreferencesUrl = '/account?tab=preferences';
	const accountsUrl = resolve('/(app)/accounts');
	const canSeeAccounts = $derived(canReachAccessSurfaceUrl(data.permissionsManifest, accountsUrl, data.user));
</script>

<SettingsIndexPage
	rootUrl={resolve('/(app)/settings')}
	title={m.settings()}
	searchPlaceholder={m.settings_search_placeholder()}
	groups={[
		{ id: 'people', title: m.settings_people(), urls: [accountsUrl, accountPreferencesUrl] },
		{
			id: 'technical',
			title: m.settings_technical(),
			urls: getSettingsSubpageUrlsInNavOrder().filter((url) => url !== accountsUrl)
		}
	]}
	extraCategories={[
		...(canSeeAccounts
			? [
					{
						id: 'accounts',
						title: m.accounts_title(),
						description: m.accounts_description(),
						icon: UsersIcon,
						href: accountsUrl
					}
				]
			: []),
		{
			id: 'account-preferences',
			title: m.account_preferences(),
			description: m.account_preferences_desc(),
			icon: UserIcon,
			href: accountPreferencesUrl
		}
	]}
	user={data.user}
	permissionsManifest={data.permissionsManifest}
/>

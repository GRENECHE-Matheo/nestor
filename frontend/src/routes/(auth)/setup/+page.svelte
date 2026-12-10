<script lang="ts">
	import { goto, refreshAll } from '$app/navigation';
	import { resolve } from '$app/paths';
	import { createMutation, useQueryClient } from '@tanstack/svelte-query';
	import { mode } from 'mode-watcher';

	import { ArcaneButton } from '#lib/components/arcane-button/index.js';
	import AuthAmbient from '#lib/components/auth/auth-ambient.svelte';
	import RememberMeCheckbox from '#lib/components/auth/remember-me-checkbox.svelte';
	import * as Alert from '#lib/components/ui/alert/index.js';
	import * as Card from '#lib/components/ui/card/index.js';
	import * as InputGroup from '#lib/components/ui/input-group/index.js';
	import { Label } from '#lib/components/ui/label/index.js';
	import { AlertIcon, ApiKeyIcon, LockIcon, UserIcon } from '#lib/icons/index.js';
	import { m } from '#lib/paraglide/messages.js';
	import { queryKeys } from '#lib/query/query-keys.js';
	import { APIError } from '#lib/services/api-service.js';
	import { authService } from '#lib/services/auth-service.js';
	import { cn } from '#lib/utils.js';
	import { extractApiErrorMessage } from '#lib/utils/api.js';
	import { normalizeAuthenticationError } from '#lib/utils/auth.js';
	import { logoBranding } from '#lib/utils/branding.js';
	import { getApplicationLogo } from '#lib/utils/docker.js';
	import { getEffectiveLandingPage } from '#lib/utils/navigation.js';
	import { passwordRequirements } from '#lib/utils/password-policy.js';
	import { resolveLogoColor } from '#lib/utils/theme.svelte.js';

	import type { PageProps } from './$types';

	let { data }: PageProps = $props();

	let username = $state('');
	let password = $state('');
	let confirmPassword = $state('');
	let setupCode = $state('');
	let rememberMe = $state(true);
	let error = $state<string | null>(null);
	const queryClient = useQueryClient();

	const logoColor = $derived(resolveLogoColor(mode.current === 'dark'));
	const branding = $derived(logoBranding());
	const markUrl = $derived(getApplicationLogo(false, logoColor, logoColor, { animated: true, ...branding }));

	const setupMutation = createMutation(() => ({
		mutationFn: () =>
			authService.setupFirstAdmin({
				username: username.trim(),
				password,
				rememberMe,
				setupCode: data.codeRequired ? setupCode.trim() : undefined
			}),
		onSuccess: async () => {
			await refreshAll();
			await queryClient.invalidateQueries({ queryKey: queryKeys.auth.all });
			await goto(getEffectiveLandingPage(), { replace: true });
		},
		onError: async (err) => {
			if (err instanceof APIError && err.status === 409) {
				// Someone already created the first account: sign in instead.
				await goto(resolve('/(auth)/login/[[mode]]', {}), { replace: true });
				return;
			}
			if (err instanceof APIError && err.status === 403) {
				error = m.setup_code_wrong();
				return;
			}
			if (err instanceof APIError && err.status === 422) {
				error = extractApiErrorMessage(err);
				return;
			}
			error = normalizeAuthenticationError(err, m.auth_unexpected_error()).message;
		}
	}));

	const isLoading = $derived(setupMutation.isPending);

	function handleSetup(event: Event) {
		event.preventDefault();

		if (!username.trim() || !password) {
			error = m.auth_credentials_required();
			return;
		}
		if (password !== confirmPassword) {
			error = m.setup_passwords_do_not_match();
			return;
		}

		error = null;
		setupMutation.mutate();
	}
</script>

<svelte:head>
	<title>{m.layout_title()}</title>
</svelte:head>

<AuthAmbient />

<div class="relative z-(--arcane-z-raised) flex min-h-dvh items-center justify-center p-6">
	<div class="w-full max-w-sm md:max-w-3xl">
		<Card.Root variant="glass">
			<div class="pointer-events-none absolute inset-0 z-1 animate-border-beam rounded-xl border-beam"></div>
			<div class="grid md:grid-cols-2">
				<div class="p-6 md:p-8">
					<div class="mb-7 flex flex-col items-start text-left">
						<img
							class={cn('mb-4 object-contain md:hidden', branding.development ? 'size-14' : 'size-10')}
							src={markUrl}
							alt={m.layout_title()}
						/>
						<h1 class="text-2xl font-semibold tracking-tight">
							{m.setup_title()}
						</h1>
						<p class="mt-1.5 text-sm text-balance text-muted-foreground">
							{m.setup_subtitle()}
						</p>
					</div>

					<div class="space-y-4">
						{#if error}
							<Alert.Root variant="destructive" icon={AlertIcon} heading={m.auth_failed_title()} description={error} />
						{/if}

						<form id="setup-form" name="setup" action="" method="post" onsubmit={handleSetup} class="space-y-4">
							{#if data.codeRequired}
								<div class="space-y-2">
									<Label for="setup-code">{m.setup_code()}</Label>
									<InputGroup.Root role={undefined}>
										<InputGroup.Addon role={undefined}>
											<ApiKeyIcon />
										</InputGroup.Addon>
										<InputGroup.Input
											id="setup-code"
											name="setup-code"
											type="text"
											autocomplete="one-time-code"
											spellcheck={false}
											aria-label={m.setup_code()}
											required
											bind:value={setupCode}
											placeholder="XXXX-XXXX-XXXX"
											disabled={isLoading}
										/>
									</InputGroup.Root>
									<p class="text-xs text-muted-foreground">{m.setup_code_hint()}</p>
								</div>
							{/if}
							<div class="space-y-2">
								<Label for="username">{m.common_username()}</Label>
								<InputGroup.Root role={undefined}>
									<InputGroup.Addon role={undefined}>
										<UserIcon />
									</InputGroup.Addon>
									<InputGroup.Input
										id="username"
										name="username"
										type="text"
										autocomplete="username"
										aria-label={m.common_username()}
										required
										bind:value={username}
										placeholder={m.setup_choose_username_placeholder()}
										disabled={isLoading}
									/>
								</InputGroup.Root>
							</div>
							<div class="space-y-2">
								<Label for="password">{m.common_password()}</Label>
								<InputGroup.Root role={undefined}>
									<InputGroup.Addon role={undefined}>
										<LockIcon />
									</InputGroup.Addon>
									<InputGroup.Input
										id="password"
										name="password"
										type="password"
										autocomplete="new-password"
										aria-label={m.common_password()}
										required
										bind:value={password}
										placeholder={m.setup_choose_password_placeholder()}
										disabled={isLoading}
									/>
								</InputGroup.Root>
								<p class="text-xs text-muted-foreground">{passwordRequirements()}</p>
							</div>
							<div class="space-y-2">
								<Label for="confirm-password">{m.setup_confirm_password()}</Label>
								<InputGroup.Root role={undefined}>
									<InputGroup.Addon role={undefined}>
										<LockIcon />
									</InputGroup.Addon>
									<InputGroup.Input
										id="confirm-password"
										name="confirm-password"
										type="password"
										autocomplete="new-password"
										aria-label={m.setup_confirm_password()}
										required
										bind:value={confirmPassword}
										placeholder={m.setup_repeat_password_placeholder()}
										disabled={isLoading}
									/>
								</InputGroup.Root>
							</div>
							<RememberMeCheckbox bind:checked={rememberMe} disabled={isLoading} />
							<ArcaneButton
								type="submit"
								action="login"
								customLabel={m.setup_create_button()}
								loading={isLoading}
								disabled={isLoading}
								hoverEffect="none"
							/>
						</form>
					</div>
				</div>

				<div class="relative hidden flex-col items-center justify-center gap-3 border-l border-border/60 bg-muted/20 md:flex">
					<img class="size-32 object-contain" src={markUrl} alt={m.layout_title()} />
					{#if data.versionInformation?.displayVersion}
						<span class="font-mono text-xs text-muted-foreground">{data.versionInformation.displayVersion}</span>
					{/if}
				</div>
			</div>
		</Card.Root>
	</div>
</div>

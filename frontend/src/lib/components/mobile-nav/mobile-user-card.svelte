<script lang="ts">
	import { ArcaneButton } from '#lib/components/arcane-button/index.js';
	import ReportProblemDialog from '#lib/components/dialogs/report-problem-dialog.svelte';
	import LocalePicker from '#lib/components/locale-picker.svelte';
	import ThemeModeSelector from '#lib/components/theme-mode/theme-mode-selector.svelte';
	import { Button } from '#lib/components/ui/button/index.js';
	import { Switch } from '#lib/components/ui/switch/index.js';
	import {
		ArrowDownIcon,
		EditIcon,
		FeedbackIcon,
		HistoryIcon,
		LogoutIcon,
		LanguageIcon,
		WidgetAddIcon
	} from '#lib/icons/index.js';
	import { m } from '#lib/paraglide/messages.js';
	import settingsStore from '#lib/stores/config-store.svelte.js';
	import { releaseNotesView } from '#lib/stores/release-notes.store.svelte.js';
	import userStore from '#lib/stores/user-store.svelte.js';
	import type { User } from '#lib/types/user.js';
	import { cn } from '#lib/utils.js';
	import { interfaceMode } from '#lib/utils/interface-mode.svelte.js';

	type Props = {
		user: User;
		expanded?: boolean;
		class?: string;
	};

	let { user, expanded = $bindable(false), class: className = '' }: Props = $props();

	const autoLoginEnabled = settingsStore.autoLoginEnabled;

	let reportOpen = $state(false);

	const effectiveUser = $derived(user);
</script>

<div class={`overflow-hidden rounded-3xl bg-(--m3-surface-container-high) ${className}`}>
	<button
		type="button"
		class="flex w-full items-center gap-3.5 p-4 text-left transition-colors duration-150 hover:bg-muted/35"
		onclick={() => (expanded = !expanded)}
	>
		<div class="flex size-12 shrink-0 items-center justify-center rounded-full bg-primary/15 text-primary ring-1 ring-primary/20">
			<span class="text-lg font-semibold">
				{(effectiveUser.displayName || effectiveUser.username)?.charAt(0).toUpperCase() || 'U'}
			</span>
		</div>
		<div class="min-w-0 flex-1">
			<h3 class="truncate text-base font-semibold text-foreground">{effectiveUser.displayName || effectiveUser.username}</h3>
			<p class="text-xs text-muted-foreground">
				{userStore.isGlobalAdmin() ? m.common_admin() : m.common_user()}
			</p>
		</div>
		<div class="flex items-center gap-1.5">
			<span
				aria-hidden="true"
				class={cn(
					'flex size-8 items-center justify-center rounded-full text-muted-foreground transition-transform duration-150',
					expanded && 'rotate-180'
				)}
			>
				<ArrowDownIcon class="size-5" />
			</span>
			{#if !autoLoginEnabled.current}
				<form action="/logout" method="POST">
					<ArcaneButton
						action="base"
						tone="ghost"
						size="icon"
						type="submit"
						title={m.common_logout()}
						class="size-10 rounded-full text-muted-foreground hover:bg-destructive/12 hover:text-destructive"
						onclick={(e) => e.stopPropagation()}
					>
						<LogoutIcon class="size-5" />
					</ArcaneButton>
				</form>
			{/if}
		</div>
	</button>

	{#if expanded}
		<div class="space-y-3 border-t border-border/30 bg-(--m3-surface-container)/60 p-3.5">
			<div class="grid grid-cols-1 gap-2.5 sm:grid-cols-2">
				<div class="rounded-2xl bg-(--m3-surface-container-high) p-3.5">
					<div class="flex h-full items-center gap-3">
						<div class="flex aspect-square size-8 items-center justify-center rounded-full bg-primary/12 text-primary">
							<LanguageIcon class="size-4" />
						</div>
						<div class="min-w-0 flex-1">
							<div class="text-xs font-medium text-muted-foreground">
								{m.common_select_locale()}
							</div>
						</div>
						<LocalePicker
							inline={true}
							id="mobileLocalePicker"
							class="h-9 w-32 rounded-full border-border/40 bg-(--m3-surface) text-sm font-medium text-foreground"
						/>
					</div>
				</div>

				<div class="rounded-2xl bg-(--m3-surface-container-high) p-3.5">
					<div class="flex h-full flex-col justify-center gap-2">
						<div class="text-xs font-medium text-muted-foreground">
							{m.common_toggle_theme()}
						</div>
						<ThemeModeSelector class="grid w-full grid-cols-3" />
					</div>
				</div>
			</div>
			{#if interfaceMode.adjustable}
				<label class="flex items-center justify-between gap-3 rounded-2xl bg-(--m3-surface-container-high) p-3.5">
					<span class="text-sm font-medium">{m.interface_simple_mode()}</span>
					<Switch checked={interfaceMode.simple} onCheckedChange={(simple) => void interfaceMode.setSimple(simple)} />
				</label>
			{/if}
			<div class="grid grid-cols-2 gap-2">
				{#if interfaceMode.adjustable}
					<Button variant="secondary" onclick={() => (interfaceMode.menuEditor = true)}>
						<EditIcon class="size-4" /><span class="truncate">{m.menu_customize()}</span>
					</Button>
					<Button variant="secondary" onclick={() => (interfaceMode.assistant = true)}>
						<WidgetAddIcon class="size-4" /><span class="truncate">{m.interface_assistant()}</span>
					</Button>
				{/if}
				<Button variant="secondary" onclick={() => (releaseNotesView.history = true)}>
					<HistoryIcon class="size-4" /><span class="truncate">{m.release_notes_title()}</span>
				</Button>
				<Button variant="secondary" onclick={() => (reportOpen = true)}>
					<FeedbackIcon class="size-4" /><span class="truncate">{m.feedback_button()}</span>
				</Button>
			</div>
		</div>
	{/if}
</div>

<ReportProblemDialog bind:open={reportOpen} />

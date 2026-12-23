// Simple or advanced interface, and the optional parts of Nestor ("modules") turned off, for the signed-in user.
// Both live in the user's preferences: simpleMode and disabledModules.

import { goto } from '$app/navigation';
import { resolve } from '$app/paths';
import { page } from '$app/state';
import { toast } from 'svelte-sonner';

import { m } from '#lib/paraglide/messages.js';
import userStore from '#lib/stores/user-store.svelte.js';
import type { MenuLayout } from '#lib/types/user.js';
import { onlyUsesApps } from '#lib/utils/auth.js';
import { tryCatch } from '#lib/utils/try-catch.js';
import { saveUserPreferences } from '#lib/utils/user-preferences.js';

export const NESTOR_MODULES = ['computers', 'minecraft'] as const;
export type NestorModule = (typeof NESTOR_MODULES)[number];

export function moduleEnabled(disabled: string[] | undefined, id: NestorModule): boolean {
	return !disabled?.includes(id);
}

class InterfaceMode {
	/** Whether the welcome assistant is open, from the first visit or the account menu. */
	assistant = $state(false);
	/** Whether the menu editor is open. */
	menuEditor = $state(false);
	/** Single-use request to reveal a specific app on Home. Never an instruction to change it. */
	requestedApp = $state<{ userId: string; tileId: string; containerId: string } | null>(null);

	async showApp(request: NonNullable<InterfaceMode['requestedApp']>) {
		if (page.url.pathname !== resolve('/(app)/home')) {
			const { error } = await tryCatch(goto(resolve('/(app)/home')));
			if (error || page.url.pathname !== resolve('/(app)/home')) {
				toast.error(m.app_no_longer_available());
				return;
			}
		}
		this.requestedApp = request;
	}

	/** People who only use apps always have the simple interface, without its modules: the rest is out of their reach. */
	get adjustable(): boolean {
		return !onlyUsesApps(userStore.current);
	}

	get simple(): boolean {
		return !this.adjustable || userStore.current?.preferences?.simpleMode === true;
	}

	get menuLayout(): MenuLayout | undefined {
		return userStore.current?.preferences?.menuLayout;
	}

	get disabledModules(): string[] | undefined {
		return userStore.current?.preferences?.disabledModules;
	}

	setSimple(simple: boolean): Promise<boolean> {
		return saveUserPreferences({ simpleMode: simple });
	}
}

export const interfaceMode = new InterfaceMode();

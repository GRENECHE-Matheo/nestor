// Simple or advanced interface, and the optional parts of Nestor ("modules") turned off, for the signed-in user.
// Both live in the user's preferences: simpleMode and disabledModules.

import userStore from '#lib/stores/user-store.svelte.js';
import { saveUserPreferences } from '#lib/utils/user-preferences.js';

export const NESTOR_MODULES = ['computers', 'minecraft'] as const;
export type NestorModule = (typeof NESTOR_MODULES)[number];

export function moduleEnabled(disabled: string[] | undefined, id: NestorModule): boolean {
	return !disabled?.includes(id);
}

class InterfaceMode {
	/** Whether the welcome assistant is open, from the first visit or the account menu. */
	assistant = $state(false);

	get simple(): boolean {
		return userStore.current?.preferences?.simpleMode === true;
	}

	get disabledModules(): string[] | undefined {
		return userStore.current?.preferences?.disabledModules;
	}

	setSimple(simple: boolean): Promise<boolean> {
		return saveUserPreferences({ simpleMode: simple });
	}
}

export const interfaceMode = new InterfaceMode();

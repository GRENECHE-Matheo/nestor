// Optional parts of Nestor (« modules »): built into Nestor, reviewed and signed with it. Adding one turns it on for the
// user: its page joins the menu. Nothing is downloaded.

import { resolve } from '$app/paths';
import type { ResolvedPathname } from '$app/types';
import type { Component } from 'svelte';
import type { SVGAttributes } from 'svelte/elements';

import { ComputerIcon, GamepadIcon } from '#lib/icons/index.js';
import { m } from '#lib/paraglide/messages.js';
import type { NestorModule } from '#lib/utils/interface-mode.svelte.js';

export type ModuleInfo = {
	id: NestorModule;
	icon: Component<SVGAttributes<SVGSVGElement>>;
	title: () => string;
	text: () => string;
	/** The first thing to do once the module is added. */
	start: { label: () => string; url: ResolvedPathname };
};

export const MODULES: ModuleInfo[] = [
	{
		id: 'computers',
		icon: ComputerIcon,
		title: m.welcome_module_computers_title,
		text: m.welcome_module_computers_text,
		start: { label: m.modules_start_computers, url: resolve('/(app)/pc') }
	},
	{
		id: 'minecraft',
		icon: GamepadIcon,
		title: m.welcome_module_minecraft_title,
		text: m.welcome_module_minecraft_text,
		start: { label: m.modules_start_minecraft, url: resolve('/(app)/minecraft') }
	}
];

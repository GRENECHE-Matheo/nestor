import { m } from '#lib/paraglide/messages.js';

/** When Docker starts a container again by itself. */
export function restartPolicies(): { value: string; label: string }[] {
	return [
		{ value: 'no', label: m.common_no() },
		{ value: 'always', label: m.common_always() },
		{ value: 'unless-stopped', label: m.restart_policy_unless_stopped() },
		{ value: 'on-failure', label: m.restart_policy_on_failure() }
	];
}

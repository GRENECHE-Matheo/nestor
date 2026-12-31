import { m } from '#lib/paraglide/messages.js';
import type { UsageAlert } from '#lib/types/usage.js';

import { memory } from './amounts.js';

/** What is running out, in one sentence. */
export function alertText(alert: UsageAlert, app: string): string {
	const used = memory(alert.used);
	const total = memory(alert.limit);
	switch (alert.code) {
		case 'disk-full':
			return m.usage_alert_disk({ free: memory(Math.max(0, alert.limit - alert.used)) });
		case 'server-memory':
			return m.usage_alert_memory({ used, total });
		case 'server-cpu':
			return m.usage_alert_cpu();
		case 'app-memory':
			return m.usage_alert_app_memory({ app, used, total });
		case 'app-cpu':
			return m.usage_alert_app_cpu({ app });
	}
}

/** What it means, and what to do about it. */
export function alertHint(alert: UsageAlert, app: string): string {
	const most = app ? `${m.usage_alert_most({ app })} ` : '';
	switch (alert.code) {
		case 'disk-full':
			return m.usage_alert_disk_hint();
		case 'server-memory':
			return most + m.usage_alert_memory_hint();
		case 'server-cpu':
			return most + m.usage_alert_cpu_hint();
		case 'app-memory':
			return m.usage_alert_app_memory_hint();
		case 'app-cpu':
			return m.usage_alert_app_cpu_hint();
	}
}

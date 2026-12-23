import { m } from '#lib/paraglide/messages.js';

type RoleText = { name: () => string; description: () => string };

// The server only knows the English names of its own roles.
const BUILT_IN_ROLES: Record<string, RoleText> = {
	role_admin: { name: m.account_role_administrator, description: m.role_admin_text },
	role_editor: { name: m.account_role_editor, description: m.role_editor_text },
	role_no_shell_editor: { name: m.role_no_shell_editor, description: m.role_no_shell_editor_text },
	role_deployer: { name: m.account_role_deployer, description: m.role_deployer_text },
	role_monitor: { name: m.role_monitor, description: m.role_monitor_text },
	role_viewer: { name: m.account_role_viewer, description: m.role_viewer_text },
	role_app_operator: { name: m.role_app_operator, description: m.role_app_operator_text },
	role_app_user: { name: m.role_app_user, description: m.role_app_user_text }
};

export function roleName(role: { id: string; name?: string }): string {
	return BUILT_IN_ROLES[role.id]?.name() ?? role.name ?? role.id;
}

export function roleDescription(role: { id: string; description?: string | null }): string | undefined {
	return BUILT_IN_ROLES[role.id]?.description() ?? role.description ?? undefined;
}

// What a person can do, in the plain words of the « Comptes » page, and the role assignments it stands for.

import { LOCAL_DOCKER_ENVIRONMENT_ID } from '#lib/stores/environment.store.svelte.js';
import { BUILT_IN_ROLE_ADMIN, BUILT_IN_ROLE_APP_OPERATOR, BUILT_IN_ROLE_APP_USER } from '#lib/types/role.js';
import type { UserRoleAssignmentInput } from '#lib/types/role.js';
import type { User } from '#lib/types/user.js';

/** An app someone can be given: one Nestor manages, or a container it only sees. */
export type AppKey = `project:${string}` | `container:${string}`;

export type AccessLevel = 'open' | 'operate' | 'admin';

export type AccountAccess = {
	level: AccessLevel;
	/** Every app, or only these. An administrator has them all. */
	apps: 'all' | AppKey[];
};

const ROLES: Record<AccessLevel, string> = {
	open: BUILT_IN_ROLE_APP_USER,
	operate: BUILT_IN_ROLE_APP_OPERATOR,
	admin: BUILT_IN_ROLE_ADMIN
};

/** The access as the page can show it; « custom » when it was set in more detail than that. */
export function readAccess(user: User): AccountAccess | 'none' | 'custom' {
	if (user.isGlobalAdmin) return { level: 'admin', apps: 'all' };
	const assignments = user.roleAssignments;
	const [first] = assignments;
	if (!first) return user.groups?.length ? 'custom' : 'none';
	const level = (['open', 'operate'] as const).find((entry) => ROLES[entry] === first.roleId);
	const plain = assignments.every(
		(entry) =>
			entry.source === 'manual' &&
			entry.roleId === first.roleId &&
			(entry.environmentId ?? LOCAL_DOCKER_ENVIRONMENT_ID) === LOCAL_DOCKER_ENVIRONMENT_ID
	);
	if (!level || !plain || user.groups?.length) return 'custom';
	if (assignments.some((entry) => !entry.resourceType)) return { level, apps: 'all' };
	const apps = assignments.flatMap((entry): AppKey[] =>
		(entry.resourceType === 'project' || entry.resourceType === 'container') && entry.resourceId
			? [`${entry.resourceType}:${entry.resourceId}`]
			: []
	);
	return apps.length === assignments.length ? { level, apps } : 'custom';
}

/** Access from a group, a directory or a sign-in service stays whatever is chosen here. */
export function keepsOtherAccess(user: User): boolean {
	return !!user.groups?.length || user.roleAssignments.some((entry) => entry.source !== 'manual');
}

export function toAssignments({ level, apps }: AccountAccess): UserRoleAssignmentInput[] {
	const roleId = ROLES[level];
	if (level === 'admin') return [{ roleId }];
	if (apps === 'all') return [{ roleId, environmentId: LOCAL_DOCKER_ENVIRONMENT_ID }];
	return apps.map((key) => {
		const resourceType = key.startsWith('project:') ? 'project' : 'container';
		return {
			roleId,
			environmentId: LOCAL_DOCKER_ENVIRONMENT_ID,
			resourceType,
			resourceId: key.slice(resourceType.length + 1)
		};
	});
}

export function accountName(user: User): string {
	return user.displayName?.trim() || user.username;
}

/** What someone types to sign in: « Léa Marie » gives « lea-marie ». */
export function loginFrom(name: string): string {
	return name
		.normalize('NFD')
		.replace(/\p{M}/gu, '')
		.toLowerCase()
		.replace(/[^a-z0-9]+/g, '-')
		.replace(/^-+|-+$/g, '');
}

const CONSONANTS = 'bcdfghjkmnpqrstvwz';
const VOWELS = 'aeiu';
const DIGITS = '23456789';

/** A password easy to read out and to type, such as « Kivu-tame-rexa-59 ». */
export function easyPassword(minLength: number): string {
	const pick = (from: string) => from[crypto.getRandomValues(new Uint32Array(1))[0]! % from.length]!;
	const word = () => pick(CONSONANTS) + pick(VOWELS) + pick(CONSONANTS) + pick(VOWELS);
	const words = [word(), word(), word()];
	const ending = pick(DIGITS) + pick(DIGITS);
	while ([...words, ending].join('-').length < minLength) words.push(word());
	const [first, ...others] = words as [string, ...string[]];
	return [first[0]!.toUpperCase() + first.slice(1), ...others, ending].join('-');
}

import { createQuery, useQueryClient } from '@tanstack/svelte-query';
import { toast } from 'svelte-sonner';

import { openConfirmDialog } from '#lib/components/confirm-dialog/index.js';
import { MIB, NANO_PER_CPU } from '#lib/components/hosting/amounts.js';
import { refusalText } from '#lib/components/hosting/reasons.js';
import { trialCopies } from '#lib/components/trial/trial.js';
import { m } from '#lib/paraglide/messages.js';
import { hostingGroupsQuery } from '#lib/query/hosting.js';
import { queryKeys } from '#lib/query/query-keys.js';
import { APIError } from '#lib/services/api-service.js';
import { hostingService } from '#lib/services/hosting-service.js';
import { projectService } from '#lib/services/project-service.js';
import { LOCAL_DOCKER_ENVIRONMENT_ID } from '#lib/stores/environment.store.svelte.js';
import userStore from '#lib/stores/user-store.svelte.js';
import type { HostingGroup, SaveHostingGroup } from '#lib/types/hosting.js';
import type { AppReference } from '#lib/types/install.js';
import type { HomeBoard } from '#lib/types/user.js';
import { extractApiErrorField, extractApiErrorMessage } from '#lib/utils/api.js';
import { hasPermission } from '#lib/utils/auth.js';
import {
	addSection,
	changeApp,
	DEFAULT_SECTION_ID,
	moveTiles,
	newId,
	orderTiles,
	removeSection,
	replaceSection,
	sectionAfter,
	spaceSectionId,
	type HomeGroup,
	type HomeLayout,
	type HomeSpaces,
	type HomeTile
} from '#lib/utils/home-board.svelte.js';
import { saveUserPreferences } from '#lib/utils/user-preferences.js';

/** What a group should be, as filled in its window. */
export type GroupDraft = {
	name: string;
	/** The tiles the user wants in it. */
	tileIds: string[];
	/** Its share of the server, and the Nestor projects held to it. */
	share?: { cpus: number; memoryMiB: number; projectIds: string[]; trialDays?: number };
};

/**
 * The groups of the home page. A simple group only arranges the user's own page. A group with a share of the server is a
 * hosting space: everyone sees it, and an app that enters or leaves it gets other limits.
 */
export function useHomeGroups(options: {
	layout: () => HomeLayout;
	apps: () => AppReference[] | undefined;
	/** The group an app was moved to has too little memory for it. */
	onTooSmall: (group: HomeGroup, tile: HomeTile) => void;
}) {
	const env = LOCAL_DOCKER_ENVIRONMENT_ID;
	const queryClient = useQueryClient();
	const query = createQuery(() => ({ ...hostingGroupsQuery(env), refetchInterval: 30_000 }));
	const managed = $derived(hasPermission('projects:update', env) && hasPermission('containers:update', env));
	let moving = $state<Record<string, string>>({});
	let busy = $state<string[]>([]);
	const spaces = $derived<HomeSpaces>({ groups: query.data, managed, moving });

	const board = () => userStore.current?.preferences?.homeBoard;
	const save = (next: HomeBoard) => void saveUserPreferences({ homeBoard: next });

	// One server change at a time, so each starts from what the one before left.
	let last: Promise<unknown> = Promise.resolve();
	function inTurn<T>(groupIds: string[], change: () => Promise<T>): Promise<T> {
		busy = [...busy, ...groupIds];
		const turn = last.then(change).finally(() => {
			const remaining = [...busy];
			for (const id of groupIds) remaining.splice(remaining.indexOf(id), 1);
			busy = remaining;
		});
		last = turn.catch(() => undefined);
		return turn;
	}

	async function refresh() {
		void queryClient.invalidateQueries({ queryKey: queryKeys.hostingOverview(env) });
		await query.refetch();
	}

	/** Changes a group with a share as it is now; if someone else has just changed it, reads it again once. */
	async function changeSpace<T>(id: string, change: (space: HostingGroup) => Promise<T>): Promise<T> {
		const current = () => {
			const space = query.data?.find((item) => item.id === id);
			if (!space) throw new Error(m.home_group_gone());
			return space;
		};
		try {
			return await change(current());
		} catch (error) {
			if (!(error instanceof APIError) || error.status !== 409 || extractApiErrorField(error)) throw error;
			await query.refetch();
			return change(current());
		}
	}

	function setApps(space: HostingGroup, projectIds: string[]): Promise<HostingGroup> {
		const group: SaveHostingGroup = {
			name: space.name,
			projectIds,
			cpus: space.cpuNano / NANO_PER_CPU,
			memoryMiB: Math.round(space.memoryBytes / MIB),
			revision: space.revision
		};
		return hostingService.saveGroup(env, space.id, group).then(warnAboutLimits);
	}

	function warnAboutLimits(group: HostingGroup): HostingGroup {
		if (group.problem) toast.warning(m.home_group_limits_later());
		return group;
	}

	/** The Nestor project behind a tile; none for a link, or an app Nestor does not manage. */
	function projectOf(tile: HomeTile): AppReference | undefined {
		const compose = tile.detected?.project;
		return compose ? options.apps()?.find((app) => (app.composeProjectName || app.name) === compose) : undefined;
	}

	const projectIds = (space: HostingGroup) => space.apps.map((app) => app.projectId);

	const idsOf = (group: HomeGroup | undefined) => group?.tiles.map((item) => item.id) ?? [];

	/** Moves a tile to a group, in this order: last if none is given. With a share on either side, its whole app moves. */
	async function move(tile: HomeTile, target: HomeGroup, order = [...idsOf(target).filter((id) => id !== tile.id), tile.id]) {
		const place = (ids: string[], section: string | undefined) =>
			save(changeApp(orderTiles(moveTiles(board(), ids, section), order), tile.id, { hidden: false }));
		const project = managed ? projectOf(tile) : undefined;
		const to = target.space?.id;
		if (!project || tile.space === to) {
			place([tile.id], project && to ? undefined : target.id);
			if (managed && to && !project && tile.detected) toast.info(m.home_group_app_unlimited({ name: tile.name }));
			return;
		}
		if (target.space && !target.space.cpuNano) {
			options.onTooSmall(target, tile);
			return;
		}
		const ids = options
			.layout()
			.tiles.filter((item) => item.detected?.project === tile.detected?.project)
			.map((item) => item.id);
		const before = idsOf(options.layout().groups.find((group) => group.id === tile.section));
		// Shown at its new place at once, while the server works.
		save(orderTiles(board(), order));
		moving = { ...moving, ...Object.fromEntries(ids.map((id) => [id, target.id])) };
		try {
			await inTurn([target.id], async () => {
				if (to) await changeSpace(to, (space) => setApps(space, [...projectIds(space), project.id]));
				else if (tile.space) {
					await changeSpace(tile.space, (space) =>
						setApps(
							space,
							projectIds(space).filter((id) => id !== project.id)
						)
					);
				}
				await refresh();
			});
			place(ids, to ? undefined : target.id);
		} catch (error) {
			save(orderTiles(board(), before));
			if (extractApiErrorField(error) === 'share') options.onTooSmall(target, tile);
			else toast.error(m.spaces_action_failed(), { description: refusalText(error) });
		} finally {
			moving = Object.fromEntries(Object.entries(moving).filter(([id]) => !ids.includes(id)));
		}
	}

	/** Makes a group what its window says, and returns its ID; throws when the server refuses, and then nothing has changed. */
	async function update(group: HomeGroup | null, draft: GroupDraft): Promise<string> {
		// Its translated name is not a name the user chose.
		if (group?.id === DEFAULT_SECTION_ID && group.name === draft.name) return group.id;
		const before = options.layout();
		const chosen = before.tiles.filter((tile) => draft.tileIds.includes(tile.id));
		let id = group?.id ?? newId('s-');
		let held = new Set<string>();
		if (draft.share) {
			const saved = await saveShare(group?.space?.id, draft.name, draft.share);
			id = spaceSectionId(saved.id);
			held = new Set(saved.apps.map((app) => app.composeProject));
		} else if (managed) {
			if (group?.space) {
				await dropShare(group.space.id);
				id = newId('s-');
			}
			await leaveSpaces(chosen.filter((tile) => tile.space && tile.space !== group?.space?.id));
		}

		let next: HomeBoard = board() ?? {};
		if (group) next = replaceSection(next, before.groups, group.id, draft.share ? { id } : { id, name: draft.name });
		else if (!draft.share) next = addSection(next, before.groups, id, draft.name);
		const ids = (tiles: HomeTile[]) => tiles.map((tile) => tile.id);
		// The apps held to the share follow the group by themselves.
		const isHeld = (tile: HomeTile) => !!tile.detected?.project && held.has(tile.detected.project);
		next = moveTiles(next, ids(chosen.filter(isHeld)), undefined);
		next = moveTiles(next, ids(chosen.filter((tile) => !isHeld(tile) && tile.section !== id)), id);
		const left = (group?.tiles ?? []).filter((tile) => !draft.tileIds.includes(tile.id));
		next = moveTiles(next, ids(left), sectionAfter(group?.id ?? ''));
		// Those that were there already keep their places.
		save(orderTiles(next, ids((group?.tiles ?? []).filter((tile) => draft.tileIds.includes(tile.id)))));
		return id;
	}

	function saveShare(spaceId: string | undefined, name: string, share: NonNullable<GroupDraft['share']>): Promise<HostingGroup> {
		const ended = !!query.data?.find((space) => space.id === spaceId)?.trialEndedAt;
		return inTurn(spaceId ? [spaceSectionId(spaceId)] : [], async () => {
			const saved = spaceId
				? await changeSpace(spaceId, (space) =>
						hostingService.saveGroup(env, spaceId, { name, ...share, revision: space.revision })
					)
				: await hostingService.saveGroup(env, undefined, { name, ...share });
			await refresh();
			if (ended && share.trialDays !== undefined) void startAgain(saved);
			return warnAboutLimits(saved);
		});
	}

	/** Starts the apps that the end of a trial had stopped. */
	async function startAgain(space: HostingGroup) {
		for (const app of space.apps) {
			try {
				await projectService.deployProject(app.projectId, 'up', undefined, env);
			} catch (error) {
				toast.error(m.trial_restart_failed({ name: app.name }), { description: extractApiErrorMessage(error) });
			}
		}
		await queryClient.invalidateQueries({ queryKey: queryKeys.containers.listPrefix(env) });
	}

	/** Makes a trial stop in some days from now, or never with 0; its apps start again if it was over. */
	async function setTrial(group: HomeGroup, days: number): Promise<void> {
		const space = group.space;
		if (!space) return;
		await inTurn([group.id], async () => {
			const saved = await hostingService.setTrial(env, space.id, days);
			await refresh();
			if (space.trialEndedAt) await startAgain(saved);
		});
	}

	/** Erases the copies of a trial with their data, then the group unless other apps are in it. */
	async function removeTrial(group: HomeGroup): Promise<void> {
		const space = group.space;
		if (!space) return;
		const copies = trialCopies(space);
		await inTurn([group.id], async () => {
			for (const copy of copies) await projectService.destroyProject(copy.projectId, true, env, true);
			await refresh();
			if (copies.length === space.apps.length) {
				await changeSpace(space.id, (current) => hostingService.deleteSpace(env, space.id, current.revision));
				await refresh();
				save(removeSection(board(), options.layout().groups, group.id));
			}
			await queryClient.invalidateQueries({ queryKey: queryKeys.containers.listPrefix(env) });
		});
		toast.success(copies.length === space.apps.length ? m.home_group_deleted({ name: group.name }) : m.trial_copies_deleted());
	}

	function dropShare(spaceId: string): Promise<void> {
		return inTurn([spaceSectionId(spaceId)], async () => {
			await changeSpace(spaceId, (space) => hostingService.deleteSpace(env, spaceId, space.revision));
			await refresh();
		});
	}

	/** Takes the apps of these tiles out of the groups that hold them. */
	async function leaveSpaces(tiles: HomeTile[]) {
		for (const spaceId of new Set(tiles.map((tile) => tile.space))) {
			if (!spaceId) continue;
			const leaving = new Set(tiles.filter((tile) => tile.space === spaceId).map((tile) => tile.detected?.project));
			await inTurn([spaceSectionId(spaceId)], async () => {
				await changeSpace(spaceId, (space) =>
					setApps(
						space,
						space.apps.filter((app) => !leaving.has(app.composeProject)).map((app) => app.projectId)
					)
				);
				await refresh();
			});
		}
	}

	/** Deletes a group; its apps stay, and go back where they were found. */
	function remove(group: HomeGroup) {
		const space = group.space;
		if (!space) {
			const previous = board() ?? {};
			save(removeSection(previous, options.layout().groups, group.id));
			toast(m.home_group_deleted({ name: group.name }), {
				duration: 10_000,
				action: { label: m.undo(), onClick: () => save(previous) }
			});
			return;
		}
		openConfirmDialog({
			title: m.spaces_delete_title({ name: group.name }),
			message: m.spaces_delete_text(),
			confirm: {
				label: m.common_delete(),
				destructive: true,
				action: async () => {
					const groups = options.layout().groups;
					try {
						await dropShare(space.id);
						save(removeSection(board(), groups, group.id));
						toast.success(m.home_group_deleted({ name: group.name }));
					} catch (error) {
						toast.error(m.spaces_action_failed(), { description: refusalText(error) });
					}
				}
			}
		});
	}

	return {
		get spaces() {
			return spaces;
		},
		/** The user can give a group a share of the server, and move apps in and out of one. */
		get managed() {
			return managed;
		},
		/** Still unknown, so the page can wait instead of making tiles jump; it does not wait for a server in trouble. */
		get loading() {
			return query.isLoading && query.failureCount === 0;
		},
		canShare: (group: HomeGroup | null) => managed && (!!group?.space || hasPermission('projects:create', env)),
		canEdit: (group: HomeGroup) => managed || !group.space,
		isBusy: (groupId: string) => busy.includes(groupId),
		move,
		update,
		setTrial,
		remove,
		removeTrial
	};
}

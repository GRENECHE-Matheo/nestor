/** Why an app cannot have a copy running beside it. */
export type TrialObstacle = 'unique' | 'network' | 'device' | 'docker' | 'shared' | 'files' | 'server' | 'disk' | 'crash';

export type ProjectTrialCheck = {
	/** Missing when a copy can run. */
	obstacle?: TrialObstacle;
	/** What exactly is in the way, as the server says it. */
	reason?: string;
	/** The last copy asked for since Nestor started, and how it goes. */
	copy?: ProjectTrial;
};

export type StartProjectTrial = {
	name: string;
	groupName: string;
	/** The backup to copy; one is made now without it. */
	backupId?: string;
	days: number;
	/** Runs the newest versions instead of those of the backup. */
	newest?: boolean;
};

export type ProjectTrial = {
	state: 'running' | 'done' | 'failed';
	/** The copy and its group, once it runs. */
	projectId?: string;
	groupId?: string;
	name: string;
	/** Why it could not be made. */
	obstacle?: TrialObstacle;
	reason?: string;
	/** What was begun could not be removed yet. */
	left?: boolean;
	/** Folders of the original that the copy reads without being able to change them. */
	readOnly: string[];
	/** What the copy starts without, because the backup does not hold it. */
	empty: string[];
};

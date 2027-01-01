import type { BackupStatus, SystemBackupDestination, SystemVolumeSelectionMode, UpdateBackupPolicy } from './backup';
import type { ImageUpdateInfo } from './image';
import type { BackupRun } from './ui/backup';
import type { WorkspaceFileChange } from './workspace';

export interface ProjectIncludeFile {
	path: string;
	relativePath: string;
	content?: string;
}

export interface ServicePort {
	mode?: string;
	host_ip?: string;
	target: number;
	published?: string;
	protocol?: string;
}

export interface ServiceVolume {
	type: string;
	source: string;
	target: string;
	read_only?: boolean;
	volume?: Record<string, unknown>;
	bind?: Record<string, unknown>;
}

export interface ProjectPreStartHook {
	image?: string;
	command?: string[] | string | null;
	per_replica?: boolean;
	[key: string]: unknown;
}

export interface ProjectService {
	name?: string;
	image?: string;
	build?: string | Record<string, unknown>;
	container_name?: string;
	command?: string[] | string | null;
	entrypoint?: string[] | string | null;
	environment?: Record<string, string>;
	env_file?: string[];
	ports?: ServicePort[];
	volumes?: ServiceVolume[];
	networks?: Record<string, unknown>;
	restart?: string;
	depends_on?: Record<string, unknown>;
	labels?: Record<string, string>;
	healthcheck?: Record<string, unknown>;
	deploy?: Record<string, unknown>;
	pre_start?: ProjectPreStartHook[];
	[key: string]: unknown;
}

export interface ProjectJobSchedule {
	cron: string;
	timezone?: string;
}

export interface ProjectJob {
	name: string;
	image?: string;
	profiles?: string[];
	schedules: ProjectJobSchedule[];
	manualAllowed: boolean;
	disabled: boolean;
	hasBuild: boolean;
}

export type ProjectTagSource = 'ui' | 'compose';

export type ProjectTagColor = 'gray' | 'purple' | 'blue' | 'green' | 'yellow' | 'orange' | 'red' | 'pink';

export interface ProjectTag {
	name: string;
	color: ProjectTagColor;
	sources: ProjectTagSource[];
}

export interface ProjectTagOption {
	name: string;
	color: ProjectTagColor;
}

export interface ProjectRuntimeService {
	name: string;
	image: string;
	status: string;
	containerId?: string;
	containerName?: string;
	ports?: string[];
	health?: string;
	iconLightUrl?: string;
	iconDarkUrl?: string;
	serviceConfig?: ProjectService;
	redeployDisabled?: boolean;
}

export interface ProjectServiceUpdateInfo {
	imageRef: string;
	updateInfo?: ImageUpdateInfo;
}

export interface ProjectUpdateInfo {
	status: 'has_update' | 'up_to_date' | 'not_pulled' | 'unknown' | 'error';
	hasUpdate: boolean;
	imageCount: number;
	checkedImageCount: number;
	imagesWithUpdates: number;
	imagesNotPulled: number;
	errorCount: number;
	errorMessage?: string;
	imageRefs?: string[];
	updatedImageRefs?: string[];
	notPulledImageRefs?: string[];
	updateInfoByRef?: Record<string, ImageUpdateInfo>;
	serviceUpdates?: Record<string, ProjectServiceUpdateInfo>;
	lastCheckedAt?: string;
}

export type ProjectConfigurationError = {
	code: 'env_file_unreadable';
	path: string;
	uid: number;
	gid: number;
	blocksOperations: boolean;
};

export interface ProjectUrl {
	url: string;
	label?: string;
}

export interface Project {
	id: string;
	name: string;
	composeName?: string;
	dirName?: string;
	relativePath?: string;
	projectsRoot?: string;
	path: string;
	iconLightUrl?: string;
	iconDarkUrl?: string;
	urls?: ProjectUrl[];
	tags: ProjectTag[];
	runningCount: number;
	serviceCount: number;
	status: string;
	statusReason?: string;
	configurationError?: ProjectConfigurationError;
	updatedAt: string;
	createdAt: string;
	isArchived: boolean;
	isDiscovered?: boolean;
	archivedAt?: string;
	gitOpsManagedBy?: string;
	gitOpsSyncMode?: string;
	lastSyncCommit?: string;
	gitRepositoryURL?: string;
	gitRepositoryProvider?: string;
	hasBuildDirective?: boolean;
	redeployDisabled?: boolean;
	activityId?: string;
	updateInfo?: ProjectUpdateInfo;
	services?: ProjectService[];
	runtimeServices?: ProjectRuntimeService[];
	jobs?: ProjectJob[];
	composeContent?: string;
	composeFileName?: string;
	composeFiles?: string[];
	overrideContent?: string;
	overrideFileName?: string;
	envFileExists?: boolean;
	envContent?: string;
	includeFiles?: ProjectIncludeFile[];
}

export interface ProjectStatusCounts {
	runningProjects: number;
	stoppedProjects: number;
	totalProjects: number;
	archivedProjects: number;
	updatesAvailable: number;
}

export type ProjectDeployOptions = {
	pullPolicy?: 'missing' | 'always' | 'never';
	forceRecreate?: boolean;
	removeOrphans?: boolean;
	recreateVolumes?: boolean;
};

export interface ProjectWorkspaceUpdateManifest {
	fileChanges: WorkspaceFileChange[];
}

export interface ProjectsDirectoryStatus {
	path: string;
	containerPath: string;
	primary: boolean;
	enabled: boolean;
	exists: boolean;
	error?: string;
	notMounted?: boolean;
}

export type ProjectTransferMode = 'copy' | 'move';

export interface ProjectTransferRequest {
	targetEnvironmentId: string;
	mode: ProjectTransferMode;
	name: string;
	includeVolumes: boolean;
	start: boolean;
}

export interface ProjectTransferVolume {
	key: string;
	sourceName: string;
	targetName: string;
}

export interface ProjectTransferCheck {
	code: string;
	severity: 'error' | 'warning';
	message: string;
	resource?: string;
}

export interface ProjectTransferResource {
	targetEnvironmentId: string;
	kind: 'volume' | 'network';
	name: string;
}

export interface ProjectTransferPreflight {
	projectName: string;
	volumes: ProjectTransferVolume[];
	checks: ProjectTransferCheck[];
	sourceRunning: boolean;
	allowed: boolean;
}

export interface ProjectTransferStarted {
	activityId: string;
}

export type ProjectVolumeKind = 'named' | 'external' | 'driverOpts';

export interface ProjectVolume {
	key: string;
	name: string;
	kind: ProjectVolumeKind;
	driver?: string;
	labels?: Record<string, string>;
	archive?: string;
	included: boolean;
	missing?: boolean;
	inUse?: boolean;
	backupStore?: boolean;
}

export interface ProjectExportOptions {
	volumes: ProjectVolume[];
	running: boolean;
}

export interface ExportProjectArchiveRequest {
	volumes?: string[];
	stopProject?: boolean;
}

export interface CreateProjectBackupRequest {
	volumes?: string[];
	stopContainers?: boolean;
	destination?: SystemBackupDestination;
	s3DestinationId?: string;
	/** Go on without data the latest backup holds and that is gone now. */
	allowMissing?: boolean;
}

/** Why a backup leaves some data out. */
export type ProjectBackupSkip = 'readOnly' | 'tooBig' | 'missing' | 'excluded' | 'protected';

export interface ProjectBackupVolume {
	key: string;
	name: string;
	kind?: ProjectVolumeKind;
	skipped?: ProjectBackupSkip;
	size?: number;
	included: boolean;
}

/** A folder, or a single file, of the server that the project's services mount. */
export interface ProjectBackupFolder {
	key: string;
	path: string;
	/** Path inside the project's own folder, for a folder it holds. */
	projectPath?: string;
	skipped?: ProjectBackupSkip;
	/** Containers of other apps that write to it too. */
	sharedWith?: string[];
	size?: number;
	file?: boolean;
	included: boolean;
	/** The backup keeps it on its own, so it can be restored without the project files. */
	apart?: boolean;
}

export interface RestoreProjectBackupRequest {
	files?: boolean;
	volumes?: string[];
	/** Keys of the folders kept apart to restore; omitted means every one the project uses, or none when volumes are listed. */
	folders?: string[];
	redeploy?: boolean;
	/** Bring back the images it ran when it was backed up; omitted does it with the files. */
	versions?: boolean;
}

/** What someone decided about a project's data; the backup decides for the rest. */
export interface ProjectBackupChoices {
	/** Whether to copy a folder of the server, by path. */
	folders?: Record<string, boolean>;
	/** Whether to copy a volume, by compose key. */
	volumes?: Record<string, boolean>;
	/** Copy the project's own folder however big it is. */
	files?: boolean;
}

/** An image that a service of a project runs. */
export interface ProjectImage {
	service: string;
	ref: string;
	/** The version it says it is, or that its name tells. */
	version?: string;
}

/** How the latest return of a project to one of its backups went. */
export interface ProjectRestoreStatus {
	backedUpAt: string;
	startedAt: string;
	endedAt?: string;
	/** Set while the project is still stopped because of a failed return, this one or one before it. */
	downSince?: string;
	backupId: string;
	status: BackupStatus;
	error?: string;
	/** What was in the way, when it is one of the known reasons, and its name. */
	obstacle?: string;
	obstacleBy?: string;
	/** Images it brought back in place of others, and the names of those it left alone as another app runs them too. */
	images?: ProjectImage[];
	shared?: string[];
	/** It went back to how the project was before the previous restore. */
	undo: boolean;
	/** The project is still not as it was, because of this return or a failed one before it. */
	unsettled: boolean;
}

export interface ProjectBackupStatus {
	projectId: string;
	projectName: string;
	/** Newest backup that can be restored, safety backups aside. */
	lastGood?: ProjectBackup;
	/** Newest backup when it is still running or failed. */
	lastRun?: ProjectBackup;
	lastRestore?: ProjectRestoreStatus;
	/** Latest backup that held far more than the newest one does of the same data, for a month. */
	fuller?: ProjectBackup;
	/** When the newest backup that is also kept away from this server was made. */
	awayAt?: string;
	/** Safety backup that puts things back as they were before the latest restore, or before the failed ones in a row. */
	undo?: ProjectBackup;
	/** When a schedule backs the project up next; missing when none does. */
	nextRun?: string;
	/** The project has a schedule of its own, which replaces those of every project. */
	ownSchedule: boolean;
	/** Its schedule went by twice since its latest backup. */
	late: boolean;
	/** On a recovered server, the project still has to come back from a backup. */
	lost: boolean;
	/** What the latest backup could not start again and still is not: the app, or the saves of its Minecraft server. */
	asleep?: 'restart' | 'saving';
	choices: ProjectBackupChoices;
	/** Backups that can be restored, safety backups aside. */
	count: number;
}

export interface ProjectBackupStore {
	/** Bytes the backups take on this server, bytes left on the disk that holds them, and its size. */
	used: number;
	free: number;
	total: number;
	/** They sit on the same disk as Docker's data, and are lost with it. */
	sameDisk: boolean;
}

export interface ProjectBackupsOverview {
	apps: ProjectBackupStatus[];
	/** Missing for an account that only sees some of the apps. */
	store?: ProjectBackupStore;
	/** Minutes the clock the schedules follow is ahead of UTC. */
	clockOffset: number;
	/** On a server that was just recovered, the latest backups are still being looked for. */
	searching: boolean;
	/** The encryption key of the recovered server is still to be noted where Nestor was installed from. */
	keyUnsaved: boolean;
}

export interface RestoreProjectBackupAsNewRequest {
	name: string;
	volumes?: string[];
	start?: boolean;
	shareExternalVolumes?: boolean;
}

export type ProjectBackup = BackupRun & {
	projectId: string;
	projectName: string;
	composeName: string;
	completedAt?: string;
	/** What went wrong, when it is one of the known reasons, and the folder or volume it is about. */
	errorCode?: ProjectBackupErrorCode;
	errorAbout?: string;
	/** One of the files it misses because they could not be read. */
	unread?: string;
	volumes: ProjectBackupVolume[];
	folders: ProjectBackupFolder[];
	/** What its services ran; missing from a copy made before Nestor noted it. */
	images?: ProjectImage[];
	stoppedContainers: boolean;
	files: boolean;
};

export type ProjectBackupErrorCode =
	| 'diskFull'
	| 'tooBig'
	| 'missing'
	| 'compose'
	| 'interrupted'
	| 'restart'
	| 'saving'
	| 'unread'
	| 'version'
	| 'named';

export interface ProjectBackupPolicy {
	lastRun?: ProjectBackup;
	id: string;
	projectId: string;
	schedule: string;
	s3DestinationId?: string;
	s3DestinationName?: string;
	/** Omitted follows the volumes a manual backup includes by default; empty backs up only the files. */
	volumes?: string[];
	retentionCount: number;
	enabled: boolean;
	stopContainers: boolean;
	localEnabled: boolean;
	s3Enabled: boolean;
}

export interface ProjectBackupPolicyCollection {
	policies: ProjectBackupPolicy[];
	s3Available: boolean;
}

export type UpdateProjectBackupPolicy = UpdateBackupPolicy & { volumes?: string[] };

/** Backs up all or selected projects on this server; a project's own enabled policy replaces it for that project. */
export interface GlobalProjectBackupPolicy {
	lastRun?: ProjectBackup;
	id: string;
	schedule: string;
	s3DestinationId?: string;
	s3DestinationName?: string;
	selectionMode: SystemVolumeSelectionMode;
	projectIds: string[];
	volumeSelectionMode: SystemVolumeSelectionMode;
	volumes: GlobalProjectVolume[];
	retentionCount: number;
	enabled: boolean;
	stopContainers: boolean;
	localEnabled: boolean;
	s3Enabled: boolean;
}

export interface GlobalProjectBackupPolicyCollection {
	policies: GlobalProjectBackupPolicy[];
}

export type UpdateGlobalProjectBackupPolicy = UpdateBackupPolicy & {
	selectionMode: SystemVolumeSelectionMode;
	projectIds: string[];
	volumeSelectionMode: SystemVolumeSelectionMode;
	volumes: GlobalProjectVolume[];
};

export interface GlobalProjectVolume {
	environmentId?: string;
	projectId: string;
	key: string;
}

export interface GlobalProjectBackupOption {
	environmentId?: string;
	environmentName?: string;
	id: string;
	name: string;
	volumes: ProjectVolume[];
	available: boolean;
}

export interface ImportProjectArchiveRequest {
	name: string;
	start?: boolean;
}

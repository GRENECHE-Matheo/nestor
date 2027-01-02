/** How the person reaches Nestor, and who they are: it fills an app's addresses, time zone and admin account. */
export interface InstallContext {
	host: string;
	timeZone?: string;
	email?: string;
	username?: string;
}

export type InstallQuestionKind = 'folder' | 'email' | 'url' | 'secret' | 'text' | 'port' | 'keep' | 'terms';

/** A setting Nestor could not guess. */
export interface InstallQuestion {
	key: string;
	kind: InstallQuestionKind;
	/** Value used when left empty. */
	default?: string;
	/** Example given by the app. */
	hint?: string;
	required: boolean;
}

export interface InstallPort {
	service: string;
	host: number;
	container: number;
	/** Whether Nestor moved it off a port already taken. */
	moved?: boolean;
}

/** What installing a catalogue app does. */
export interface InstallPlan {
	account?: { login?: string; secret: string; username?: string; email: boolean };
	base: string;
	settings: { key: string; kind: 'folder' | 'text' | 'toggle' | 'secret'; value?: string }[];
	name: string;
	iconUrl?: string;
	project: string;
	url?: string;
	questions: InstallQuestion[];
	ports: InstallPort[];
	/** Settings Nestor filled by itself, by name. */
	filled: string[];
	/** Projects of this app already on the server: installing it again makes another copy. */
	installed: string[];
}

export interface InstallCredentials {
	username?: string;
	password: string;
}

export interface AppReference {
	id: string;
	name: string;
	isArchived: boolean;
	composeProjectName?: string;
}

export interface AppChangePlan {
	name: string;
	revision: string;
	services: string[];
	containers: string[];
	volumes: string[];
	busyPorts?: { app: string; port: number }[];
	external: boolean;
	archived: boolean;
	retainContainers: boolean;
	canErase: boolean;
}

export interface AppChange {
	action: 'keep' | 'erase' | 'restore';
	revision: string;
	confirmation?: string;
}

export interface AdGuardState {
	configured: boolean;
	credentials?: InstallCredentials;
}

/** An install running in the background. */
export interface InstallJob {
	id: string;
	/** Name of the app. */
	name: string;
	state: 'preparing' | 'building' | 'starting' | 'checking' | 'done' | 'failed';
	projectId?: string;
	projectName?: string;
	url?: string;
	error?: string;
	ports?: InstallPort[];
	/** The admin account Nestor made, given once. */
	credentials?: InstallCredentials;
	/** Last lines of what building or starting the app wrote. */
	log?: string;
	/** The app runs, but no page answered at its port. */
	silent?: boolean;
	/** It is a website dropped on Nestor. */
	site?: boolean;
	/** It changes the version of an app that is on the server already. */
	moving?: boolean;
	/** The new version did not start, and the app runs its former one. */
	restored?: boolean;
}

export type RepositoryRisk = 'docker' | 'privileged' | 'network' | 'folders';

export interface GitCommit {
	hash: string;
	title: string;
	date: string;
	author?: string;
}

export interface RepositorySource {
	commit: GitCommit;
	url: string;
	page?: string;
	branch: string;
	file?: string;
	files: string[];
	built: string[];
	risks: RepositoryRisk[];
	private?: boolean;
}

/** What installing an app from the code of a Git repository does. */
export interface RepositoryPlan extends InstallPlan {
	obstacle?: 'address' | 'access' | 'branch' | 'nothing' | 'unsupported';
	reason?: string;
	repository: RepositorySource;
}

export interface OriginVersion extends GitCommit {
	installedAt: string;
	/** Still on the server; it is built again otherwise. */
	ready: boolean;
}

/** The repository an app came from, and the version it runs. */
export interface ProjectOrigin {
	url: string;
	page?: string;
	branch: string;
	file: string;
	latest?: string;
	error?: string;
	/** Change of version in progress. */
	job?: string;
	current: GitCommit;
	versions: OriginVersion[];
	built: boolean;
}

export interface OriginChange {
	commit: GitCommit;
	compare?: string;
	questions: InstallQuestion[];
	/** What the version asks for that the one in use does not. */
	risks: RepositoryRisk[];
	fileChanged: boolean;
}

export type SiteObstacle = 'unbuilt' | 'php' | 'nothing' | 'locked' | 'tooBig' | 'broken';

/** The website found in what someone dropped. */
export interface SitePlan {
	obstacle?: SiteObstacle;
	/** What its first page calls itself. */
	title?: string;
	/** Folder it was found in, when it is inside what was dropped. */
	folder?: string;
	pages: number;
	files: number;
	size: number;
	/** Its PHP pages are left out. */
	partial?: boolean;
}

/** What the install window needs of an app, wherever it comes from. */
export interface InstallSource {
	key: string;
	name: string;
	/** Set for an app of the catalogue. */
	templateId?: string;
	repository?: RepositorySource;
	plan: (context: InstallContext) => Promise<InstallPlan>;
	install: (
		context: InstallContext,
		answers: Record<string, string>,
		ports: Record<string, number>,
		anotherCopy: boolean
	) => Promise<InstallJob>;
}

export interface ForgeSetup {
	host: string;
	address?: string;
	https?: boolean;
}

export interface ForgeRepo {
	name: string;
	url: string;
	private: boolean;
}

export interface ForgeStatus {
	webProxy?: 'nginx' | 'busy';
	address?: string;
	local?: string;
	job?: string;
	projects: ForgeRepo[];
	https: boolean;
}

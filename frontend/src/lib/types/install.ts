/** How the person reaches Nestor, and who they are: it fills an app's addresses, time zone and admin account. */
export interface InstallContext {
	host: string;
	timeZone?: string;
	email?: string;
	username?: string;
}

export type InstallQuestionKind = 'folder' | 'email' | 'url' | 'secret' | 'text';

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
	name: string;
	iconUrl?: string;
	project: string;
	url?: string;
	questions: InstallQuestion[];
	ports: InstallPort[];
	/** Settings Nestor filled by itself, by name. */
	filled: string[];
}

export interface InstallCredentials {
	username?: string;
	password: string;
}

/** An install running in the background. */
export interface InstallJob {
	id: string;
	state: 'preparing' | 'starting' | 'done' | 'failed';
	projectId?: string;
	projectName?: string;
	url?: string;
	error?: string;
	ports?: InstallPort[];
	/** The admin account Nestor made, given once. */
	credentials?: InstallCredentials;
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

import type { FileShare } from '#lib/types/file-sharing.js';

/** What someone may do with a shared folder. */
export type ShareLevel = 'none' | 'read' | 'write';

/** Same rules as the server: a name that Windows, Mac and phones all take as it is. */
const SHARE_NAME = /^[\p{L}\p{N}](?:[\p{L}\p{N} ._'’&()-]{0,38}[\p{L}\p{N})])?$/u;
const RESERVED_SHARES = ['global', 'globals', 'homes', 'printers'];
const PERSON_NAME = /^[a-z](?:[a-z0-9-]{0,29}[a-z0-9])?$/;
const RESERVED_PEOPLE = ['root', 'nobody'];

export const MIN_SHARE_PASSWORD = 10;

export function isShareName(name: string): boolean {
	return SHARE_NAME.test(name) && !RESERVED_SHARES.includes(name.toLowerCase().replaceAll(' ', ''));
}

export function isPersonName(name: string): boolean {
	return PERSON_NAME.test(name);
}

/** Someone has this name already, or the server keeps it for itself. */
export function isTakenPerson(name: string, people: string[]): boolean {
	return people.includes(name) || RESERVED_PEOPLE.includes(name);
}

/** A name to propose for a folder that is already on the server. */
export function shareNameFrom(path: string): string {
	const last = (path.split('/').at(-1) ?? '').normalize('NFC');
	return last
		.replace(/[^\p{L}\p{N} ._'’&()-]+/gu, ' ')
		.replace(/^[^\p{L}\p{N}]+/u, '')
		.slice(0, 40)
		.replace(/[^\p{L}\p{N})]+$/u, '');
}

export function levelOf(share: FileShare | undefined, person: string): ShareLevel {
	if (share?.writers.includes(person)) return 'write';
	return share?.readers.includes(person) ? 'read' : 'none';
}

/** Names and addresses that only mean something on a home or private network. */
const HOME_HOST =
	/^(?:[^.:]+|.+\.(?:local|lan|home|internal|home\.arpa|localdomain|box|ts\.net)|(?:10|192\.168|172\.(?:1[6-9]|2\d|3[01])|100\.(?:6[4-9]|[7-9]\d|1[01]\d|12[0-7]))\.[\d.]+)$/i;

/** Whether a page opened at this address comes from the device itself: the address means nothing to another one. */
export const onThisDevice = (host: string) => /^(localhost$|127\.|\[::1\])/.test(host);

/** What to type on each device to reach the shared folders of this server. */
export function shareAddresses(host: string, port: number) {
	const here = onThisDevice(host);
	return {
		windows: `\\\\${host}`,
		others: port === 445 ? `smb://${host}` : `smb://${host}:${port}`,
		here,
		/** This page may come through the Internet, where the shared folders do not open. */
		doubtful: !here && !HOME_HOST.test(host)
	};
}

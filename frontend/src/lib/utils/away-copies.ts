import { m } from '#lib/paraglide/messages.js';
import { s3DestinationService } from '#lib/services/s3-destination-service.js';
import type { S3Destination } from '#lib/types/backup.js';
import type { S3DestinationCreate } from '#lib/types/ui/backup.js';
import { extractApiErrorMessage } from '#lib/utils/api.js';

/** An online storage as people copy it from their provider, or a shared folder of the home network. */
export type StorageForm = {
	kind?: 'share';
	/** For a share, its whole address: the device, the name of the share, then a folder if there is one. */
	address: string;
	space: string;
	/** For a share, the user and the password. */
	keyId: string;
	secret: string;
	/** Empty until it differs from the one the address tells. */
	region: string;
};

/** What to copy a share from, as Windows writes it. */
export const SHARE_EXAMPLE = '\\\\192.168.1.50\\copies';

export const emptyStorage: StorageForm = { kind: 'share', address: '', space: '', keyId: '', secret: '', region: '' };

const RECOVERY_KEY_GROUP = 6;
const RECOVERED = 'nestor-recovered';

/** The parts of an address, such as « https://s3.example.com », « \\192.168.1.50\copies » or « smb://192.168.1.50/copies ». */
function partsOf(address: string): string[] {
	return address
		.trim()
		.replace(/^(?:https?|smb):/i, '')
		.split(/[\\/]/)
		.filter(Boolean);
}

const hostOf = (address: string) => partsOf(address)[0] ?? '';

/** The region a provider writes in its address, such as « s3.fr-par.example.com »; the usual one for the others. */
export function regionOf(address: string): string {
	const labels = hostOf(address).replace(/:\d+$/, '').toLowerCase().split('.');
	if (labels[0] === 's3' && labels.length > 3) return labels[1]!;
	if (labels.slice(1).join('.') === 'your-objectstorage.com') return labels[0]!;
	return 'us-east-1';
}

/** Whether a storage is this very server, whose disk the copies are to outlive. */
export function isThisServer(address: string): boolean {
	const name = hostOf(address).replace(/:\d+$/, '').toLowerCase();
	return ['localhost', '127.0.0.1', '[::1]', window.location.hostname.toLowerCase()].includes(name);
}

/** Where a storage is, in the words of the person who chose it. */
export function placeOf({ kind, name, endpoint = '', bucket, prefix = '' }: S3Destination): string {
	if (kind !== 'share') return `${name} (${bucket})`;
	return `\\\\${[endpoint, bucket, ...partsOf(prefix)].join('\\')}`;
}

function toDestination(form: StorageForm): S3DestinationCreate {
	const [host = '', share = '', ...folders] = partsOf(form.address);
	if (form.kind === 'share') {
		if (!share) throw new Error(m.share_error_address({ example: SHARE_EXAMPLE }));
		return {
			kind: form.kind,
			name: host,
			endpoint: host,
			bucket: share,
			accessKeyId: form.keyId.trim(),
			secretAccessKey: form.secret,
			prefix: folders.join('/')
		};
	}
	return {
		name: host,
		endpoint: host,
		bucket: form.space.trim(),
		region: form.region.trim() || regionOf(form.address),
		accessKeyId: form.keyId.trim(),
		secretAccessKey: form.secret.trim(),
		prefix: '',
		// Only an address that says so goes without a protected connection, as a storage at home may need.
		useSsl: !/^http:\/\//i.test(form.address.trim()),
		forcePathStyle: true
	};
}

/**
 * Keeps a storage once it was really written to and read from, and tells its ID. One already known there gets the new
 * access, and the share « movedId » the new address of its device.
 */
export async function keepStorage(form: StorageForm, movedId?: string): Promise<string> {
	const wanted = toDestination(form);
	await s3DestinationService.testConfiguration(wanted);
	const destinations = await s3DestinationService.listAll();
	const sameInside = destinations.filter(
		({ kind, bucket, prefix = '' }) => kind === wanted.kind && bucket === wanted.bucket && prefix === wanted.prefix
	);
	const known =
		sameInside.find(({ endpoint = '' }) => hostOf(endpoint) === wanted.endpoint) ?? sameInside.find(({ id }) => id === movedId);
	if (known) {
		const name = known.name === known.endpoint ? wanted.name : known.name;
		return (await s3DestinationService.update(known.id, { ...wanted, name })).id;
	}
	// Names are unique, and a device or a provider may hold several storages.
	const taken = destinations.some(({ name }) => name === wanted.name);
	const inside = [wanted.bucket, wanted.prefix].filter(Boolean).join('/');
	return (await s3DestinationService.create({ ...wanted, name: taken ? `${wanted.name} (${inside})` : wanted.name })).id;
}

/** Why a share could not be used, as the server says it. */
const SHARE_ERRORS: [string, () => string][] = [
	['has a name that this server does not know', m.share_error_name],
	['the network share does not answer', m.share_error_silent],
	['does not speak SMB 2 or 3', m.share_error_protocol],
	['the network share refuses this user name or password', m.share_error_login],
	['has no network share with this name', m.share_error_missing],
	['this user may not write where the backups go', m.share_error_rights],
	['the network share is full', m.share_error_full]
];

/** Why a storage could not be used, in plain words for the usual reasons. */
export function knownStorageError(error: unknown): string | undefined {
	const message = typeof error === 'string' ? error : extractApiErrorMessage(error);
	if (isOtherKey(error)) return m.away_taken();
	if (/already running|wait for the running/.test(message)) return m.away_wait();
	for (const [reason, text] of SHARE_ERRORS) if (message.includes(reason)) return text();
	if (/InvalidAccessKeyId|SignatureDoesNotMatch|InvalidSecurity|StatusCode: 401/.test(message)) return m.storage_error_key();
	if (/AccessDenied|StatusCode: 403/.test(message)) return m.storage_error_rights();
	if (/NoSuchBucket|InvalidBucketName/.test(message)) return m.storage_error_space();
	if (/AuthorizationHeaderMalformed|PermanentRedirect|region/i.test(message)) return m.storage_error_region();
	if (/server gave HTTP response to HTTPS client/.test(message)) return m.storage_error_unprotected();
	if (/x509|certificate/.test(message)) return m.storage_error_certificate();
	if (/dial tcp|no such host|request send failed|error sending request|timeout|deadline exceeded/i.test(message)) {
		return m.storage_error_address();
	}
	return undefined;
}

export const storageErrorText = (error: unknown) => knownStorageError(error) ?? extractApiErrorMessage(error);

/** Whether copies are there, closed by another recovery key. */
export function isOtherKey(error: unknown): boolean {
	return /does not open the backup repository/.test(typeof error === 'string' ? error : extractApiErrorMessage(error));
}

/** A recovery key as the server writes it, however it was typed. */
export function readRecoveryKey(typed: string): string {
	const characters = typed.toUpperCase().replace(/[^A-Z0-9]/g, '');
	return characters.match(new RegExp(`.{1,${RECOVERY_KEY_GROUP}}`, 'g'))?.join('-') ?? '';
}

export const isRecoveryKey = (key: string) => /^[A-Z2-7]{6}(-[A-Z2-7]{6}){7}$/.test(key);

/** Remembers in this tab that Nestor is becoming the one of a former server, whose accounts replace those of this one. */
export function expectOldServer(expected: boolean): void {
	if (expected) sessionStorage.setItem(RECOVERED, 'true');
	else sessionStorage.removeItem(RECOVERED);
}

export const isOldServerBack = () => sessionStorage.getItem(RECOVERED) !== null;

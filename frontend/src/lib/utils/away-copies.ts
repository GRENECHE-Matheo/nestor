import { m } from '#lib/paraglide/messages.js';
import type { S3Destination } from '#lib/types/backup.js';
import type { S3DestinationCreate } from '#lib/types/ui/backup.js';
import { extractApiErrorMessage } from '#lib/utils/api.js';

/** An online storage as people copy it from their provider. */
export type StorageForm = {
	address: string;
	space: string;
	keyId: string;
	secret: string;
	/** Empty until it differs from the one the address tells. */
	region: string;
};

export const emptyStorage: StorageForm = { address: '', space: '', keyId: '', secret: '', region: '' };

const RECOVERY_KEY_GROUP = 6;
const RECOVERED = 'nestor-recovered';

function hostOf(address: string): string {
	return (
		address
			.trim()
			.replace(/^https?:\/\//i, '')
			.split('/')[0] ?? ''
	);
}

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

export function toDestination(form: StorageForm): S3DestinationCreate {
	const host = hostOf(form.address);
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

/** The storage already known at the same place, whose access key is then replaced. */
export function sameStorage(destinations: S3Destination[], wanted: S3DestinationCreate): S3Destination | undefined {
	return destinations.find(
		({ endpoint, bucket, prefix }) => hostOf(endpoint ?? '') === wanted.endpoint && bucket === wanted.bucket && !prefix
	);
}

/** Why a storage could not be used, in plain words for the usual reasons. */
export function knownStorageError(error: unknown): string | undefined {
	const message = typeof error === 'string' ? error : extractApiErrorMessage(error);
	if (isOtherKey(error)) return m.away_taken();
	if (/already running|wait for the running/.test(message)) return m.away_wait();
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

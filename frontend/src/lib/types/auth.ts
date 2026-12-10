import type { PublicKeyCredentialRequestOptionsJSON } from '@simplewebauthn/browser';

import type { Environment } from '#lib/types/environment.js';

import type { Paginated } from './base';
import type { User } from './user';
import type { VersionInfo } from './version';

export interface AuthLogin {
	username: string;
	password: string;
	/** False asks for a session that ends when the browser closes. */
	rememberMe?: boolean;
}

export type AuthenticationStatus = 'authenticated' | 'mfa_required';

export type SetupStatus = {
	required: boolean;
	/** The visitor is away from the local network (or behind a proxy): the setup code from the server logs is needed. */
	codeRequired: boolean;
};

export type AuthSetup = AuthLogin & {
	setupCode?: string;
};

export type PasskeyLoginAvailability = {
	available: boolean;
};

export type PasskeyChallenge<TOptions> = {
	ceremonyId: string;
	transactionId?: string;
	options: TOptions;
	expiresAt: string;
};

export type MobilePasskeyCompletion = {
	transactionId: string;
	expiresAt: string;
};

export type MFAChallenge = {
	transactionId: string;
	method: string;
	options: PublicKeyCredentialRequestOptionsJSON;
	expiresAt: string;
};

export type AuthenticationResponse = {
	success: boolean;
	status: AuthenticationStatus;
	token?: string;
	expiresAt?: string;
	user?: User;
	mfa?: MFAChallenge;
};

export type Passkey = {
	id: string;
	name: string;
	rpId: string;
	aaguid?: string;
	transports?: string[];
	backupEligible: boolean;
	backupState: boolean;
	cloneWarning: boolean;
	authenticatorAttachment?: string;
	createdAt: string;
	updatedAt?: string;
	lastUsedAt?: string;
};

export type PasskeyCapabilities = {
	passkeyMfaEnabled: boolean;
	passkeyCount: number;
	hasLocalPassword: boolean;
	hasOidcFallback: boolean;
	canEnrollWithActiveSession: boolean;
	canDeleteLastPasskey: boolean;
	requiresStepUp: boolean;
};

export type MFAStatus = {
	enabled: boolean;
	passkeyCount: number;
	recoveryCodesRemaining: number;
};

export type RecoveryCodesResponse = {
	codes: string[];
};

export type StepUpGrant = {
	token: string;
	expiresAt: string;
};

export interface AutoLoginConfig {
	enabled: boolean;
	username: string;
}

export interface OidcStatusInfo {
	mergeAccounts: boolean;
	providerName?: string;
	providerLogoUrl?: string;
}

export type SessionBootstrap = {
	user: User;
	version: VersionInfo;
	environments: Paginated<Environment>;
};

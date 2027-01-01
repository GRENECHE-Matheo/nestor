/** A phone whose Nestor app is linked to the account. */
export interface Phone {
	id: string;
	name: string;
	linkedAt: string;
	/** Last time it asked Nestor something, within five minutes. */
	seenAt?: string;
}

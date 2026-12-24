/**
 * Whether this page came through the private address of « Accéder de partout ». Nestor itself says so in its answers: a
 * server can have other addresses of the same network, where the apps answer over plain HTTP.
 */
export const privateAddress = $state({ here: false });

export function notePrivateAddress(headers: Headers) {
	if (!privateAddress.here && headers.has('X-Nestor-Private-Address')) privateAddress.here = true;
}

/** Nestor itself holds the ports 80 and 443 of its private address: an app that has one of them answers beside. */
export function appPort(port: number): number {
	return privateAddress.here && (port === 80 || port === 443) ? port + 10_000 : port;
}

/** Address of an app by the port it publishes; the private address answers over HTTPS on all of them. */
export function appOrigin(host: string, port: number): string {
	return `${privateAddress.here ? 'https' : 'http'}://${host}:${appPort(port)}`;
}

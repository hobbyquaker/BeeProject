/** What the service worker does with a request. Pure, so the rules can be tested. */

export type Strategy =
	/** Not ours: the browser handles it as if there were no service worker. */
	| 'pass'
	/** A page of the app: from the server, so a deploy shows at once; the kept shell if it does not answer. */
	| 'page'
	/** A file with its content hash in the name, or one kept for this version: from the cache. */
	| 'asset';

export interface RequestInfo {
	method: string;
	mode: string;
	url: URL;
}

export function strategyFor(
	{ method, mode, url }: RequestInfo,
	origin: string,
	known: ReadonlySet<string>
): Strategy {
	if (method !== 'GET' || url.origin !== origin) return 'pass';
	// Data, uploads, live updates, the sign-in and the calendar links never touch a cache.
	if (/^\/(api|auth|calendar)(\/|$)/.test(url.pathname)) return 'pass';
	// Also of an older version: a tab that is still open on it may ask for one of its parts.
	if (known.has(url.pathname) || url.pathname.startsWith('/_app/immutable/')) return 'asset';
	if (mode === 'navigate') return 'page';
	return 'pass';
}

/**
 * The caches to delete: all of the app's but the current one and the one before it. A tab that is
 * still open on the previous version keeps loading its parts from there.
 */
export function outdated(names: readonly string[], prefix: string, current: string): string[] {
	const others = names.filter((n) => n.startsWith(prefix) && n !== current);
	return others.slice(0, -1);
}

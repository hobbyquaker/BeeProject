/**
 * Notifications (item 100). The server sends a declarative push message (Push API, section 3.3).
 * Safari from iOS 18.4 on shows it and opens its address without asking us; every other browser hands
 * it to the worker, which does the same here. Pure, so the rules can be tested.
 */

export interface Shown {
	title: string;
	options: NotificationOptions & { data: { path: string } };
}

const text = (v: unknown) => (typeof v === 'string' ? v : '');

/** The path of an address of this app; another origin (the app is open under a second name) does not count. */
export function pathOf(address: unknown): string {
	try {
		const url = new URL(text(address));
		return url.pathname + url.search + url.hash;
	} catch {
		return '/';
	}
}

/** What to show. Always something: a push without a notification costs the permission in Safari. */
export function shownFor(message: string | undefined): Shown {
	let n: Record<string, unknown> = {};
	try {
		n =
			(JSON.parse(message ?? '') as { notification?: Record<string, unknown> }).notification ?? {};
	} catch {
		// not one of ours, or damaged
	}
	return {
		title: text(n.title) || 'BeeProject',
		options: {
			body: text(n.body),
			lang: text(n.lang),
			tag: text(n.tag),
			icon: '/icon-192.png',
			data: { path: pathOf(n.navigate) }
		}
	};
}

/** The window to open it in: the one in use, else one that can be seen, else any. */
export function pickWindow<T extends { focused: boolean; visibilityState: string }>(
	windows: readonly T[]
): T | undefined {
	return (
		windows.find((w) => w.focused) ??
		windows.find((w) => w.visibilityState === 'visible') ??
		windows[0]
	);
}

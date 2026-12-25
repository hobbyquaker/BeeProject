/**
 * Makes the app installable and lets it start without a connection: then the shopping lists work,
 * everything else says that there is none. It keeps the built app itself and nothing else: no answer
 * of the API is ever stored here, what a person needs offline is kept by the app (`stores/kept.ts`), and
 * the app also sends what has waited (Safari has no Background Sync). SvelteKit registers it; in
 * development there is none.
 */
import { version } from '$app/env';
import { assets, immutable } from '$app/manifest';
import { self } from '$app/service-worker';
import { pickWindow, shownFor } from './push';
import { outdated, strategyFor } from './strategy';

const PREFIX = 'bee-app-';
const CACHE = PREFIX + version;
const SHELL = '/';
/** On a bad line the kept shell comes after this long; the page then loads its data or says why not. */
const PATIENCE = 4000;

const path = (p: string) => new URL(p, self.location.origin).pathname;
const files = [...immutable, ...assets]
	.map((f) => path(f.path))
	// Only for link previews; and the manifest, which the server picks by the browser's language.
	.filter((p) => p !== '/og-image.png' && !p.endsWith('.webmanifest'));
const known = new Set(files);

self.addEventListener('install', (event) => {
	event.waitUntil(
		(async () => {
			const cache = await caches.open(CACHE);
			await cache.addAll([SHELL, ...files].map((url) => new Request(url, { cache: 'no-cache' })));
			await self.skipWaiting();
		})()
	);
});

self.addEventListener('activate', (event) => {
	event.waitUntil(
		(async () => {
			const old = outdated(await caches.keys(), PREFIX, CACHE);
			await Promise.all(old.map((name) => caches.delete(name)));
			await self.clients.claim();
		})()
	);
});

async function asset(request: Request): Promise<Response> {
	// In any version's cache: names with a hash are the same everywhere, icons hardly change.
	const own = await (await caches.open(CACHE)).match(request, { ignoreSearch: true });
	return own ?? (await caches.match(request)) ?? fetch(request);
}

async function page(request: Request): Promise<Response> {
	const shell = async () => (await caches.open(CACHE)).match(SHELL);
	const fresh = fetch(request);
	let timer: ReturnType<typeof setTimeout> | undefined;
	const late = new Promise<null>((resolve) => (timer = setTimeout(() => resolve(null), PATIENCE)));
	try {
		const answer = await Promise.race([fresh, late]);
		if (answer && answer.status < 500) return answer;
		// Restarting, or the proxy in front of it is alone: the app can say so in its own words.
		return (await shell()) ?? answer ?? (await fresh);
	} catch (e) {
		const kept = await shell();
		if (kept) return kept;
		throw e;
	} finally {
		clearTimeout(timer);
		fresh.catch(() => {});
	}
}

self.addEventListener('fetch', (event) => {
	const { request } = event;
	const url = new URL(request.url);
	switch (
		strategyFor({ method: request.method, mode: request.mode, url }, self.location.origin, known)
	) {
		case 'asset':
			event.respondWith(asset(request));
			break;
		case 'page':
			event.respondWith(page(request));
			break;
	}
});

self.addEventListener('push', (event) => {
	const { title, options } = shownFor(event.data?.text());
	event.waitUntil(self.registration.showNotification(title, options));
});

self.addEventListener('notificationclick', (event) => {
	event.notification.close();
	const path = (event.notification.data as { path?: string } | null)?.path ?? '/';
	event.waitUntil(
		(async () => {
			const open = pickWindow(await self.clients.matchAll({ type: 'window' }));
			if (!open) return void (await self.clients.openWindow(path));
			// The app goes there itself (features/push/open.ts), without loading everything anew.
			await open.focus().catch(() => {});
			open.postMessage({ type: 'bee.open', path });
		})()
	);
});

/** The browser gave this device a new address (Firefox does): the server has to know. */
self.addEventListener('pushsubscriptionchange', (e) => {
	const event = e as ExtendableEvent & {
		oldSubscription?: PushSubscription | null;
		newSubscription?: PushSubscription | null;
	};
	const old = event.oldSubscription;
	if (!old) return; // the next start of the app finds out
	event.waitUntil(
		(async () => {
			const now =
				event.newSubscription ?? (await self.registration.pushManager.subscribe(old.options));
			await fetch('/api/v1/me/push/devices', {
				method: 'POST',
				headers: { 'Content-Type': 'application/json' },
				body: JSON.stringify({ ...now.toJSON(), replaces: old.endpoint })
			});
		})()
	);
});

/**
 * Notifications on this device (item 100). The app calls `start()` after the sign-in, the settings
 * `load()`; `leave()` after signing out. The browser holds the subscription, the server knows
 * whose it is. Nothing here asks for the permission except `turnOn()`, which a tap calls.
 */
import { api, isApiError, type PushDevice } from '$lib/api';
import { deviceName, obstacle, type Obstacle, type Surroundings } from './device';

let loaded = $state(false);
let error = $state.raw<unknown>(null);
let devices = $state.raw<readonly PushDevice[]>([]);
/** This device's entry in the list. */
let mine = $state<number | null>(null);
let blocked = $state(false);
/** Everything a tap needs is here: iOS allows the question only right in the tap, not after a wait. */
let registration: ServiceWorkerRegistration | null = null;
let ready = $state(false);
let publicKey = new Uint8Array<ArrayBuffer>(new ArrayBuffer(0));

export function surroundings(): Surroundings {
	return {
		userAgent: navigator.userAgent,
		touchPoints: navigator.maxTouchPoints ?? 0,
		standalone:
			matchMedia('(display-mode: standalone)').matches ||
			matchMedia('(display-mode: fullscreen)').matches ||
			(navigator as { standalone?: boolean }).standalone === true,
		secure: window.isSecureContext,
		capable: 'serviceWorker' in navigator && 'PushManager' in window && 'Notification' in window
	};
}

/** The first visit installs the worker, which takes a moment; in development there is none at all. */
const INSTALLING = 10_000;

async function worker(patience = 0): Promise<ServiceWorkerRegistration | null> {
	if (obstacle(surroundings())) return null;
	const { serviceWorker } = navigator;
	if (await serviceWorker.getRegistration()) return serviceWorker.ready;
	const never = new Promise<null>((resolve) => setTimeout(() => resolve(null), patience));
	return Promise.race([serviceWorker.ready, never]);
}

function fromBase64url(text: string): Uint8Array<ArrayBuffer> {
	const raw = atob(text.replace(/-/g, '+').replace(/_/g, '/'));
	return Uint8Array.from(raw, (c) => c.charCodeAt(0));
}

const same = (a: Uint8Array, b: Uint8Array) =>
	a.length === b.length && a.every((v, i) => v === b[i]);

/** The browser forgets the subscription. If that fails, no harm: the server has nothing to send to it. */
async function unsubscribe(): Promise<void> {
	try {
		await (await (await worker())?.pushManager.getSubscription())?.unsubscribe();
	} catch {
		// see above
	}
}

/** The entry of a subscription the browser has. One the server does not know (any more) is ended. */
async function known(subscription: PushSubscription | null): Promise<PushDevice | null> {
	if (!subscription) return null;
	try {
		return await api.push.seen(subscription.endpoint);
	} catch (e) {
		if (!isApiError(e, 'not_found')) throw e;
		await subscription.unsubscribe().catch(() => false);
		return null;
	}
}

export type TurnedOn = 'on' | 'blocked' | 'dismissed' | 'failed';
export type Tested = 'sent' | 'soon' | 'gone' | 'failed';

export const push = {
	get loaded(): boolean {
		return loaded;
	},
	get error(): unknown {
		return error;
	},
	/** Why it cannot work here; `null` when it can. */
	get obstacle(): Obstacle {
		return obstacle(surroundings()) ?? (loaded && !ready ? 'unsupported' : null);
	},
	/** The person (or the system) said no: only the settings of the device can change that. */
	get blocked(): boolean {
		return blocked;
	},
	get on(): boolean {
		return mine !== null;
	},
	/** The person's other devices. */
	get others(): readonly PushDevice[] {
		return devices.filter((d) => d.id !== mine);
	},
	get any(): boolean {
		return devices.length > 0;
	},

	/** The app was opened: the server hears that this device is still in use, and by whom. */
	async start(): Promise<void> {
		try {
			await known((await (await worker())?.pushManager.getSubscription()) ?? null);
		} catch {
			// No connection, no push service: the next start says it.
		}
	},

	async load(): Promise<void> {
		try {
			registration = await worker(INSTALLING);
			let subscription = (await registration?.pushManager.getSubscription()) ?? null;
			let info = await api.push.get();
			publicKey = fromBase64url(info.public_key);
			const key = subscription?.options?.applicationServerKey;
			if (subscription && key && !same(new Uint8Array(key), publicKey)) {
				// Made for another key of this server, which it does not have any more.
				await subscription.unsubscribe();
				subscription = null;
			}
			const here = await known(subscription);
			if (subscription) info = await api.push.get();
			mine = here?.id ?? null;
			devices = info.devices;
			blocked = registration !== null && Notification.permission === 'denied';
			ready = registration !== null;
			error = null;
			loaded = true;
		} catch (e) {
			error = e;
		}
	},

	/** Call it right in a tap: the browser asks for the permission, and iOS only then. */
	async turnOn(): Promise<TurnedOn> {
		if (!registration) return 'failed';
		let subscription: PushSubscription;
		try {
			// Nothing may be waited for before this call.
			subscription = await registration.pushManager.subscribe({
				userVisibleOnly: true,
				applicationServerKey: publicKey
			});
		} catch {
			blocked = Notification.permission === 'denied';
			if (blocked) return 'blocked';
			return Notification.permission === 'default' ? 'dismissed' : 'failed';
		}
		try {
			const { endpoint, keys } = subscription.toJSON();
			const device = await api.push.add({
				endpoint: endpoint ?? '',
				keys: { p256dh: keys?.p256dh ?? '', auth: keys?.auth ?? '' },
				name: deviceName(surroundings())
			});
			mine = device.id;
			blocked = false;
			devices = [device, ...devices.filter((d) => d.id !== device.id)];
			return 'on';
		} catch {
			await subscription.unsubscribe().catch(() => false);
			return 'failed';
		}
	},

	/** Also this device. Throws when the server did not do it. */
	async remove(id: number): Promise<void> {
		try {
			await api.push.remove(id);
		} catch (e) {
			if (!isApiError(e, 'not_found')) throw e;
		}
		devices = devices.filter((d) => d.id !== id);
		if (id !== mine) return;
		mine = null;
		await unsubscribe();
	},
	async turnOff(): Promise<void> {
		if (mine !== null) await push.remove(mine);
	},

	async test(): Promise<Tested> {
		if (mine === null) return 'gone';
		try {
			await api.push.test(mine);
			return 'sent';
		} catch (e) {
			const status = isApiError(e) ? e.status : 0;
			if (status === 429) return 'soon';
			if (status !== 404 && status !== 409) return 'failed';
			await push.load();
			return 'gone';
		}
	},

	/** Signed out: the server has forgotten this device with the session, now the browser does too. */
	async leave(): Promise<void> {
		loaded = false;
		mine = null;
		devices = [];
		await unsubscribe();
	}
};

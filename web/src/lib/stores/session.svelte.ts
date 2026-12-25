/** Who is signed in. Loaded once by the app layout; `session.user` is set on every app route. */
import { api, auth, type User } from '$lib/api';
import { isApiError, isUnreachable } from '$lib/api/http';
import { kept } from './kept';

export type SessionStatus = 'unknown' | 'loading' | 'authenticated' | 'anonymous' | 'error';

let user = $state<User | null>(null);
let status = $state<SessionStatus>('unknown');
/** Whose session it was, for what is still being put away after it ended. */
let lastId = 0;
let pending: Promise<User | null> | null = null;
/** Nobody has confirmed the session: the app started without a connection. */
let restored = $state(false);

function take(u: User) {
	user = u;
	lastId = u.id;
	status = 'authenticated';
	restored = kept.away = false;
	kept.keepUser(u);
}

/** Without an answer: whoever was signed in on this device the last time. */
function restore(): boolean {
	const known = user ?? kept.user();
	if (!known) return false;
	user = known;
	lastId = known.id;
	status = 'authenticated';
	restored = kept.away = true;
	pending = null;
	return true;
}

export const session = {
	get user(): User | null {
		return user;
	},
	get status(): SessionStatus {
		return status;
	},
	/** Started from what this device has kept: only the shopping lists can be shown. */
	get restored(): boolean {
		return restored;
	},
	/** True when the given user id is the signed-in user. */
	isMe(id: number | null | undefined): boolean {
		return user !== null && id === user.id;
	},
	/**
	 * Under whose id unsaved texts are kept. Outlives the session: when it ends in the middle of
	 * work, the editors keep their drafts while they close, after `user` is gone.
	 */
	get ownerId(): number {
		return user?.id ?? lastId;
	},
	/** Ask the server who we are. Never redirects; resolves to `null` when signed out. */
	load(force = false): Promise<User | null> {
		if (pending && !force) return pending;
		status = user ? status : 'loading';
		const ask = api
			.me({ quiet: true })
			.then(take)
			.catch((e) => {
				if (isUnreachable(e) && restore()) return;
				if (isApiError(e, 'unauthorized')) return session.expire();
				user = null;
				restored = kept.away = false;
				status = 'error';
				pending = null;
			});
		pending = kept.meanwhile(ask, () => user === null && restore()).then(() => user);
		return pending;
	},
	/** Take a newer version of the signed-in user (after changing the picture). */
	update(u: User) {
		if (user && user.id === u.id) user = { ...u, admin: user.admin };
	},
	/** Mark the session as gone (after a 401). */
	expire() {
		kept.lock();
		user = null;
		restored = kept.away = false;
		status = 'anonymous';
		pending = null;
	},
	/** Throws, and stays signed in, when the server did not do it. */
	async logout() {
		await auth.logout();
		session.expire();
		kept.wipe();
	},
	/** End all sessions of the user. Throws, and stays signed in, when the server did not do it. */
	async logoutAll() {
		await auth.logoutAll();
		session.expire();
		kept.wipe();
	}
};

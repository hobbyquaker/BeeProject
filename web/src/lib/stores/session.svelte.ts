/** Who is signed in. Loaded once by the app layout; `session.user` is set on every app route. */
import { api, auth, type User } from '$lib/api';
import { isApiError } from '$lib/api/http';

export type SessionStatus = 'unknown' | 'loading' | 'authenticated' | 'anonymous' | 'error';

let user = $state<User | null>(null);
let status = $state<SessionStatus>('unknown');
/** Whose session it was, for what is still being put away after it ended. */
let lastId = 0;
let pending: Promise<User | null> | null = null;

export const session = {
	get user(): User | null {
		return user;
	},
	get status(): SessionStatus {
		return status;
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
		pending = api
			.me({ quiet: true })
			.then((u) => {
				user = u;
				lastId = u.id;
				status = 'authenticated';
				return u;
			})
			.catch((e) => {
				user = null;
				status = isApiError(e, 'unauthorized') ? 'anonymous' : 'error';
				pending = null;
				return null;
			});
		return pending;
	},
	/** Take a newer version of the signed-in user (after changing the picture). */
	update(u: User) {
		if (user && user.id === u.id) user = { ...u, admin: user.admin };
	},
	/** Mark the session as gone (after a 401). */
	expire() {
		user = null;
		status = 'anonymous';
		pending = null;
	},
	async logout() {
		try {
			await auth.logout();
		} finally {
			session.expire();
		}
	},
	/** End all sessions of the user. Throws, and stays signed in, when the server did not do it. */
	async logoutAll() {
		await auth.logoutAll();
		session.expire();
	}
};

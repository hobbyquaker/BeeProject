/**
 * The newest picture of every user that changed it while this tab was open (item 40).
 *
 * A `User` is embedded in many answers (assignee, author, member, …), and those copies stay
 * in stores and components. `<Avatar>` asks here, so a new picture shows everywhere at once
 * without anything being refetched. `user.updated` events and, after a reconnect, the user
 * list keep it current (see live.svelte.ts).
 */
import { SvelteMap } from 'svelte/reactivity';
import { api, type User } from '$lib/api';

const pictures = new SvelteMap<number, string | null>();

export const people = {
	/** The picture to show for a user object from any answer of the API. */
	avatarUrl(user: Pick<User, 'id' | 'avatar_url'>): string | null {
		const known = pictures.get(user.id);
		return known === undefined ? (user.avatar_url ?? null) : known;
	},
	/** A user as the server has it now. */
	apply(user: Pick<User, 'id' | 'avatar_url'>): void {
		if (pictures.get(user.id) !== user.avatar_url) pictures.set(user.id, user.avatar_url);
	},
	/** Events may have been missed: ask for everybody. Failing is fine, the next answer is fresh. */
	async refresh(): Promise<void> {
		try {
			for (const u of await api.users.list()) people.apply(u);
		} catch {
			// keep what we have
		}
	},
	/** For tests. */
	reset(): void {
		pictures.clear();
	}
};

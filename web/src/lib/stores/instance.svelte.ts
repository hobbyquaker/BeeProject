/** What the server says about itself: so far only where its source code is (AGPL, section 13). */
import { auth } from '$lib/api';

let sourceUrl = $state<string | null>(null);

export const instance = {
	/** Null when the server names no address (`BEE_SOURCE_URL`): then no link is shown. */
	get sourceUrl(): string | null {
		return sourceUrl;
	},
	async load(): Promise<void> {
		try {
			sourceUrl = (await auth.config()).source_url ?? null;
		} catch {
			// Only a link in a menu: the next start asks again.
		}
	}
};

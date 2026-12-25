import { SvelteMap } from 'svelte/reactivity';
import type { Id } from '$lib/api';

/** The column each project's board shows, so coming back to the tab finds it again. */
export const columnOnScreen = new SvelteMap<Id, Id>();

/** Narrower than this a title breaks after every word. */
const NARROWEST = 215;
/** So much of the next column shows at the edge: it goes on there. */
const PEEK = 20;

/** The columns side by side on a phone lying on its side, and how wide each is. */
export function columnsIn(room: number, of: number): { count: number; width: number } {
	const count = Math.max(1, Math.min(3, of, Math.floor((room - PEEK) / NARROWEST)));
	return { count, width: (room - (of > count ? PEEK : 0)) / count };
}

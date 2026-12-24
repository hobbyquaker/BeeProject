/**
 * What suggests itself after a change of a booking: the task is done too, or its dates are those
 * of the appointment. Only offers: asked once per booking (and per appointment) in this browser,
 * shown by `Suggestions.svelte` where the change was made, gone when they no longer fit.
 */
import { SvelteMap } from 'svelte/reactivity';
import type { Commission, Id, TaskSummary } from '$lib/api';
import { fitsStill, suggestionFor, suggestionKey, type Suggestion } from './logic';

const STORE = 'bee.bookings.asked';
/** Enough to remember; the oldest ones are forgotten. */
const KEEP = 200;

const open = new SvelteMap<Id, Suggestion>();

function read(): string[] {
	try {
		const list: unknown = JSON.parse(localStorage.getItem(STORE) ?? '[]');
		return Array.isArray(list) ? list.filter((x) => typeof x === 'string') : [];
	} catch {
		return [];
	}
}
function write(keys: string[]) {
	try {
		localStorage.setItem(STORE, JSON.stringify(keys.slice(-KEEP)));
	} catch {
		// Without storage it is asked again after a reload; no harm.
	}
}

/** The questions about bookings that this browser has asked. Also used by `taskdone.ts`. */
export const memory = {
	has: (key: string): boolean => read().includes(key),
	add: (key: string): void => write([...read(), key]),
	remove: (key: string): void => write(read().filter((x) => x !== key))
};

export const suggestions = {
	/** After a change: `before` is `null` for a new booking, `siblings` are all of its task. */
	consider(
		before: Commission | null,
		after: Commission,
		siblings: readonly Commission[],
		task: TaskSummary | undefined
	): void {
		const s = task && suggestionFor(before, after, siblings, task);
		if (!s) return;
		const key = suggestionKey(s, after);
		if (memory.has(key)) return;
		memory.add(key);
		open.set(after.id, s);
	},
	/** The open one for this booking, if it still fits. */
	of(c: Commission, task: TaskSummary | undefined): Suggestion | null {
		const s = open.get(c.id);
		return s && task && fitsStill(s, c, task) ? s : null;
	},
	drop(id: Id): void {
		open.delete(id);
	},
	reset(): void {
		open.clear();
	}
};

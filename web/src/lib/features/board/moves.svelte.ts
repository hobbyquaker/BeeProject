/**
 * Moving cards: the card shows at its new place at once (an override on top of the task
 * cache), the request follows, and if the server refuses, the override goes and the card is
 * back where it was. Moves of one card are sent one after another, so a quick second drag
 * cannot overtake the first.
 */
import { SvelteMap } from 'svelte/reactivity';
import type { Id, TaskMove, TaskSummary } from '$lib/api';
import type { Placement } from './model';

export interface MoverOptions {
	send: (id: Id, data: TaskMove) => Promise<TaskSummary>;
	/** Put the server's answer into the cache. */
	apply: (task: TaskSummary) => void;
	/** The card as the server last sent it. */
	current?: (id: Id) => TaskSummary | undefined;
	/** All changes of a card are through: how it was before the first and is after the last of them. */
	settled?: (before: TaskSummary, after: TaskSummary) => void;
	onError: (error: unknown, taskId: Id) => void;
}

export function createMover(opts: MoverOptions) {
	const overrides = new SvelteMap<Id, Placement>();
	interface Entry {
		chain: Promise<void>;
		latest: number;
		before?: TaskSummary;
		after?: TaskSummary;
	}
	const queue = new Map<Id, Entry>();
	let seq = 0;

	function push(id: Id, placement: Placement, send: () => Promise<TaskSummary>): Promise<void> {
		const mine = ++seq;
		overrides.set(id, placement);
		const entry: Entry = queue.get(id) ?? {
			chain: Promise.resolve(),
			latest: mine,
			before: opts.current?.(id)
		};
		entry.latest = mine;
		entry.chain = entry.chain.then(async () => {
			let result: TaskSummary | null = null;
			let error: unknown = null;
			try {
				result = await send();
			} catch (e) {
				error = e ?? new Error('move failed');
			}
			const last = queue.get(id)?.latest === mine;
			if (result) opts.apply((entry.after = result));
			if (last) {
				overrides.delete(id);
				queue.delete(id);
			}
			if (error) opts.onError(error, id);
			if (last && entry.before && entry.after) opts.settled?.(entry.before, entry.after);
		});
		queue.set(id, entry);
		return entry.chain;
	}

	return {
		/** Unconfirmed placements, by task id. */
		overrides: overrides as ReadonlyMap<Id, Placement>,
		get busy(): boolean {
			return overrides.size > 0;
		},
		move(id: Id, statusId: Id, beforeId: Id | null, position: number): Promise<void> {
			return push(id, { status_id: statusId, position }, () =>
				opts.send(id, { status_id: statusId, before_task_id: beforeId })
			);
		},
		/** The same for a request of your own (a subtask that only changes its status). */
		push
	};
}

export type Mover = ReturnType<typeof createMover>;

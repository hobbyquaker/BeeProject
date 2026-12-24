/**
 * A subtask's name outside its parent: "Gästezimmer: Vorhänge montieren" (roadmap item 47).
 * Several rooms have a subtask "Wände streichen", so the bare title says too little wherever
 * the subtask stands alone. Display only: the stored title stays the subtask's own.
 *
 * This file is the plain-text side (tab title, toasts, aria labels, the palette); the visible
 * side is `TaskTitle.svelte`, which uses the same parts.
 */
import { isRestricted, type Id, type TaskLink } from '$lib/api';
import { tasks } from '$lib/stores/tasks.svelte';

/** What a title needs to know about a task; a `TaskSummary` and a restricted link both fit. */
export type Titled = Pick<TaskLink, 'ref'> & { title?: string; restricted?: true };

/** The parent's part of the name: its title, or only its ref when the viewer may not see it. */
export function parentPart(parent: Titled | null | undefined): string | null {
	if (!parent) return null;
	if (isRestricted(parent as TaskLink)) return parent.ref;
	return parent.title?.trim() || parent.ref;
}

/** The least that stays of a shortened parent part, the ellipsis included. */
export const MIN_PARENT_CHARS = 6;

/**
 * Shorten the parent part so that the whole name fits in `max` characters. The subtask's own
 * title is never cut: when it alone is too long, the parent part shrinks to its minimum and
 * the result is longer than `max`.
 */
export function shortenParent(parent: string, own: string, max: number): string {
	const room = max - own.length - 2; // ": "
	if (parent.length <= room) return parent;
	const keep = Math.max(MIN_PARENT_CHARS, room);
	if (parent.length <= keep) return parent;
	return parent.slice(0, keep - 1).trimEnd() + '…';
}

/**
 * The name as one string: "Parent: Subtask", or the title alone for a task without a (known)
 * parent. With `max`, the parent part is shortened first (see `shortenParent`).
 */
export function fullTitle(
	task: { title: string },
	parent: Titled | null | undefined,
	opts: { max?: number } = {}
): string {
	const part = parentPart(parent);
	if (part === null) return task.title;
	const shown = opts.max === undefined ? part : shortenParent(part, task.title, opts.max);
	return `${shown}: ${task.title}`;
}

/**
 * `fullTitle` with the parent from the task cache (reactive: inside a `$derived` or the markup
 * it follows the cache). Pass `parent` when an overview sent it along.
 */
export function titleOf(
	task: { title: string; parent_id?: Id | null },
	parent?: Titled | null,
	opts: { max?: number } = {}
): string {
	return fullTitle(task, parent !== undefined ? parent : tasks.parentOf(task), opts);
}

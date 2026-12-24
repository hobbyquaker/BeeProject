/**
 * Where the board shows subtasks: in a list on their task's card, as cards of their own, or not
 * at all. Remembered per user and project, in this browser.
 */
import type { Id } from '$lib/api';

export const SUBTASK_VIEWS = ['own', 'card', 'hidden'] as const;
export type SubtaskView = (typeof SUBTASK_VIEWS)[number];
/** For everybody who has not chosen (D-43). */
const DEFAULT_VIEW: SubtaskView = 'own';

const name = (userId: Id, projectId: Id) => `bee.board.subtasks.${userId}.${projectId}`;

export function readView(userId: Id | undefined, projectId: Id): SubtaskView {
	try {
		const v = localStorage.getItem(name(userId ?? 0, projectId));
		return SUBTASK_VIEWS.find((x) => x === v) ?? DEFAULT_VIEW;
	} catch {
		return DEFAULT_VIEW;
	}
}

export function saveView(userId: Id | undefined, projectId: Id, view: SubtaskView): void {
	try {
		localStorage.setItem(name(userId ?? 0, projectId), view);
	} catch {
		// not remembered
	}
}

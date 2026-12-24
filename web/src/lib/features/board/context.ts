/** What the board hands down to its columns and cards. */
import { getContext, setContext } from 'svelte';
import type { Id, Status, TaskSummary } from '$lib/api';
import type { Drag } from './drag.svelte';
import type { SubtaskView } from './view';

export interface PendingCard {
	key: number;
	statusId: Id;
	title: string;
	/** The task it becomes a subtask of. */
	parentId: Id | null;
	/** The quick-add it came from, with the last task created there: this one goes below it. */
	run: { last: Id | null };
}

export interface BoardContext {
	readonly drag: Drag;
	readonly canEdit: boolean;
	readonly statuses: readonly Status[];
	/** The card that holds the board's tab stop. */
	readonly tabStop: Id | null;
	/** The card whose move menu is open. */
	menuFor: Id | null;
	/** The column whose quick-add is open. */
	addingIn: Id | null;
	/** The task the quick-add writes subtasks for; `null`: it writes tasks. */
	readonly addingTo: TaskSummary | null;
	readonly pending: readonly PendingCard[];
	readonly filtering: boolean;
	/** Where subtasks are shown. */
	readonly view: SubtaskView;
	/** The subtasks of a task in order, with moves that are still on their way. */
	subtasksOf(id: Id): readonly TaskSummary[];
	parentOf(task: TaskSummary): TaskSummary | undefined;
	/** Is this what the text filter looks for? False without a text. */
	matchesText(task: TaskSummary): boolean;
	/** The colour the cards of one task's subtasks share ('own'). */
	accent(parentId: Id): string;
	/** The task whose family is lit up, because one of its cards is pointed at or focused. */
	readonly family: Id | null;
	pointAt(family: Id | null): void;
	focusIn(family: Id | null): void;
	/** The lists on the cards: which are unfolded, and which rows were ticked off here. */
	readonly lists: { expanded: Set<Id>; keep: Set<Id> };
	/** The subtask whose status menu is open. */
	subtaskMenu: Id | null;
	tick(task: TaskSummary): void;
	setStatus(task: TaskSummary, status: Status): void;
	open(task: TaskSummary, e?: MouseEvent): void;
	focused(task: TaskSummary): void;
	keydown(e: KeyboardEvent, task: TaskSummary): void;
	moveTo(task: TaskSummary, statusId: Id, where: 'top' | 'bottom'): void;
	pickUp(task: TaskSummary): void;
	/** Write down one more subtask of this card's task, in the column of the card. */
	addSubtask(task: TaskSummary): void;
	create(statusId: Id, title: string): Promise<boolean>;
	focusCard(id: Id): void;
}

const KEY = Symbol('board');

export function setBoard(ctx: BoardContext): BoardContext {
	return setContext(KEY, ctx);
}
export function getBoard(): BoardContext {
	return getContext<BoardContext>(KEY);
}

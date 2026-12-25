/**
 * Tasks that depend on a decision (D-46), in words: they wait while it is open, and those that depend on
 * one of its options are not needed when another one was chosen. The server says which (`waiting_decisions`,
 * `not_needed`); the board, the todo view, the timeline and the task use the same sentences.
 */
import type {
	Decision,
	DecisionRef,
	NotNeeded,
	OptionDependency,
	TaskLink,
	TaskSummary
} from '$lib/api';
import { t } from './messages';

/** Struck out and quiet wherever it is listed: done, or not needed. */
export const isOver = (task: Pick<TaskSummary, 'status_category' | 'not_needed'>): boolean =>
	task.status_category === 'done' || !!task.not_needed;

/** The question, or where the decision is when the reader may not see it. */
export const questionOf = (d: Pick<DecisionRef, 'question' | 'ref'>): string =>
	d.question ?? t('need.elsewhere', { ref: d.ref });

export const waitText = (d: DecisionRef): string =>
	d.question === null
		? t('need.waitsElsewhere', { ref: d.ref })
		: t('need.waits', { question: d.question });

export const notNeededText = (n: NotNeeded): string =>
	n.question === null || n.chosen === null
		? t('need.notElsewhere', { ref: n.ref })
		: t('need.not', { question: n.question, chosen: n.chosen });

/** The options a task depends on, those of one decision together: one of them has to be chosen. */
export interface DependencyGroup {
	decisionId: number;
	first: OptionDependency;
	options: OptionDependency[];
	/** open, chosen: one of them was, not_chosen: another one was. */
	state: OptionDependency['state'];
}

export function groupOptions(list: readonly OptionDependency[]): DependencyGroup[] {
	const out = new Map<number, DependencyGroup>();
	for (const o of list) {
		const g = out.get(o.decision_id);
		if (!g) {
			out.set(o.decision_id, {
				decisionId: o.decision_id,
				first: o,
				options: [o],
				state: o.state
			});
			continue;
		}
		g.options.push(o);
		if (o.state === 'chosen') g.state = 'chosen';
	}
	return [...out.values()];
}

/** How many other tasks depend on a decision, whichever way: what deleting it changes. */
export const dependentCount = (d: Decision): number =>
	new Set(
		[...d.tasks, ...d.options.flatMap((o) => o.tasks)]
			.map((x) => x.id)
			.filter((id) => id !== d.task_id)
	).size;

/** The other tasks that wait for it whatever is chosen. That its own task does stands with that task's dependencies. */
export const waitingTasks = (d: Decision): TaskLink[] => d.tasks.filter((x) => x.id !== d.task_id);

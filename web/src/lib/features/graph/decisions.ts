/**
 * Decisions in the graph (D-46): a decision is a node, each of its options a small one it branches
 * into, and from there the lines lead to the tasks that are only needed if that option is chosen. What
 * waits for the decision whatever is chosen hangs on the decision itself.
 * For the layout they are cards with an id of their own beside the tasks; ids of tasks are
 * positive, these are negative. Pure functions.
 */
import {
	isRestricted,
	type DependencyEdge,
	type GraphDecision,
	type GraphOption,
	type Id
} from '$lib/api';

export const DECISION_W = 240;
export const DECISION_H = 88;
export const OPTION_W = 188;
export const OPTION_H = 44;
/** More unused options than this become one "+3", so the picture does not fill with dead ends. */
const MAX_STUBS = 2;

export const decisionNode = (id: Id): Id => -2 * id;
const optionNode = (id: Id): Id => -2 * id - 1;
const moreNode = (decisionId: Id): Id => -2 * decisionId - 0.5;

export const isTask = (id: Id): boolean => id > 0;
const isDecision = (id: Id): boolean => id < 0 && id % 2 === 0;

/** The size of a node, for the layout and for what goes by it. */
export function sizeOf(id: Id, card: { width: number; height: number }) {
	if (isTask(id)) return card;
	return isDecision(id)
		? { width: DECISION_W, height: DECISION_H }
		: { width: OPTION_W, height: OPTION_H };
}

export type BranchState = 'open' | 'chosen' | 'lost';
export type ForkNode =
	| { kind: 'decision'; decision: GraphDecision }
	| {
			kind: 'option';
			decision: GraphDecision;
			option: GraphOption;
			state: BranchState;
			/** The tasks it leads to in this picture. */
			taskIds: Id[];
	  }
	/** Options nobody depends on, too many to show each. */
	| { kind: 'more'; decision: GraphDecision; options: GraphOption[] };

export interface Forks {
	nodes: Map<Id, ForkNode>;
	lines: DependencyEdge[];
}

/**
 * The state of a branch. An open decision on a task that is not needed itself is nothing anybody has to take:
 * all its branches are lost.
 */
export function branchState(d: GraphDecision, o: GraphOption): BranchState {
	if (d.state === 'open') return isRestricted(d.task) || !d.task.not_needed ? 'open' : 'lost';
	return o.chosen ? 'chosen' : 'lost';
}

/** The same for the lines to what waits for the decision whatever is chosen: they are free once it is taken. */
const wholeState = (d: GraphDecision): BranchState =>
	d.state === 'decided' ? 'chosen' : isRestricted(d.task) || !d.task.not_needed ? 'open' : 'lost';

/** All tasks that depend on a decision, whichever way. */
export const dependentsOf = (d: GraphDecision): Set<Id> =>
	new Set([...d.task_ids, ...d.options.flatMap((o) => o.task_ids)]);

/** The nodes and lines of the decisions. `shows`: whether a task that depends on one is in the picture. */
export function forksOf(
	decisions: readonly GraphDecision[],
	shows: (taskId: Id, d: GraphDecision) => boolean = () => true
): Forks {
	const nodes: Forks['nodes'] = new Map();
	const lines: DependencyEdge[] = [];
	for (const d of decisions) {
		const root = decisionNode(d.id);
		nodes.set(root, { kind: 'decision', decision: d });
		for (const to of d.task_ids) if (shows(to, d)) lines.push({ from: root, to });
		const all = d.options.map((option) => ({
			option,
			taskIds: option.task_ids.filter((id) => shows(id, d))
		}));
		const unused = all.filter((o) => !o.taskIds.length);
		const folded =
			unused.length > MAX_STUBS ? unused.filter((o) => !o.option.chosen).map((o) => o.option) : [];
		for (const { option, taskIds } of all) {
			if (folded.includes(option)) continue;
			const id = optionNode(option.id);
			nodes.set(id, {
				kind: 'option',
				decision: d,
				option,
				state: branchState(d, option),
				taskIds
			});
			lines.push({ from: root, to: id }, ...taskIds.map((to) => ({ from: id, to })));
		}
		if (folded.length) {
			nodes.set(moreNode(d.id), { kind: 'more', decision: d, options: folded });
			lines.push({ from: root, to: moreNode(d.id) });
		}
	}
	return { nodes, lines };
}

/** The state of the branch a line belongs to; null for a line between tasks. */
export function lineState(nodes: Forks['nodes'], e: DependencyEdge): BranchState | null {
	const node = nodes.get(e.to) ?? nodes.get(e.from);
	if (!node) return null;
	if (node.kind === 'option') return node.state;
	if (node.kind === 'decision') return wholeState(node.decision);
	return node.decision.state === 'open' ? 'open' : 'lost';
}

/** What belongs into the graph of one task: decisions on it or its subtasks, and those they depend on. */
export function decisionsFor(
	parent: Id,
	own: ReadonlySet<Id>,
	decisions: readonly GraphDecision[]
): { decisions: GraphDecision[]; held: ReadonlySet<Id> } {
	const mine = (id: Id) => id === parent || own.has(id);
	const held = new Set(decisions.filter((d) => mine(d.task.id)).map((d) => d.id));
	return {
		held,
		decisions: decisions.filter(
			(d) => held.has(d.id) || [...dependentsOf(d)].some((id) => own.has(id))
		)
	};
}

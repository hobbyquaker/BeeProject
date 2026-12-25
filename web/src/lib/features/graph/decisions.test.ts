import { describe, expect, it } from 'vitest';
import type { GraphDecision, TaskSummary } from '$lib/api';
import {
	branchState,
	DECISION_W,
	decisionNode,
	decisionsFor,
	forksOf,
	isTask,
	lineState,
	OPTION_W,
	sizeOf
} from './decisions';
import { focusOn, layoutFocus } from './focus';
import { chainOf, layoutGraph, layoutProjects, neighbour, NODE_W } from './layout';

const holder = (id: number, part: Partial<TaskSummary> = {}) =>
	({
		id,
		ref: `T-${id}`,
		project_id: 1,
		title: `Task ${id}`,
		not_needed: null,
		...part
	}) as TaskSummary;
/** Options as lists of the tasks that depend on them. */
function decision(
	id: number,
	options: number[][],
	chosen = -1,
	on = holder(1),
	whole: number[] = []
): GraphDecision {
	return {
		id,
		question: `Q${id}?`,
		state: chosen < 0 ? 'open' : 'decided',
		task: on,
		parent: null,
		options: options.map((task_ids, i) => ({
			id: id * 10 + i,
			title: `O${i}`,
			chosen: i === chosen,
			task_ids
		})),
		task_ids: whole
	};
}

describe('decisions in the graph', () => {
	it('branches into the options, and from there to the tasks', () => {
		const { nodes, lines } = forksOf([decision(1, [[5], [6, 7]])]);
		expect([...nodes.values()].map((n) => n.kind)).toEqual(['decision', 'option', 'option']);
		expect(lines).toHaveLength(5);
		expect(lines.filter((e) => isTask(e.to)).map((e) => e.to)).toEqual([5, 6, 7]);
		expect([...nodes.keys()].every((id) => !isTask(id))).toBe(true);
	});
	it('keeps nodes of different decisions and options apart', () => {
		const list = [1, 2, 3, 10, 11, 20].map((id) => decision(id, [[5], [], [], [], []]));
		const { nodes } = forksOf(list);
		expect(nodes.size).toBe(6 * 3); // the decision, the used option, the others as one
	});
	it('shows two unused options, folds more, and never the chosen one', () => {
		const kinds = (d: GraphDecision) =>
			[...forksOf([d]).nodes.values()].map((n) =>
				n.kind === 'option' ? n.option.title : n.kind === 'more' ? `+${n.options.length}` : '?'
			);
		expect(kinds(decision(1, [[5], [], []]))).toEqual(['?', 'O0', 'O1', 'O2']);
		expect(kinds(decision(1, [[5], [], [], []]))).toEqual(['?', 'O0', '+3']);
		expect(kinds(decision(1, [[5], [], [], []], 2))).toEqual(['?', 'O0', 'O2', '+2']);
	});
	it('knows what became of a branch', () => {
		const d = decision(1, [[5], [6]], 1);
		expect(d.options.map((o) => branchState(d, o))).toEqual(['lost', 'chosen']);
		const open = decision(2, [[5]]);
		expect(branchState(open, open.options[0])).toBe('open');
		const reason = { id: 1, task_id: 1, ref: 'T-1', question: null, chosen: null };
		const moot = decision(3, [[5]], -1, holder(1, { not_needed: reason }));
		expect(branchState(moot, moot.options[0])).toBe('lost');
		const { nodes, lines } = forksOf([d]);
		expect(lines.map((e) => lineState(nodes, e))).toEqual(['lost', 'lost', 'chosen', 'chosen']);
		expect(lineState(nodes, { from: 5, to: 6 })).toBeNull();
	});
	it('leads from the decision itself to what waits for it whatever is chosen', () => {
		const states = (chosen: number, on?: TaskSummary) => {
			const { nodes, lines } = forksOf([decision(1, [[5], []], chosen, on, [6, 1])]);
			const mine = lines.filter((e) => e.from === decisionNode(1) && isTask(e.to));
			expect(mine.map((e) => e.to)).toEqual([6, 1]);
			return mine.map((e) => lineState(nodes, e));
		};
		expect(states(-1)).toEqual(['open', 'open']);
		expect(states(1)).toEqual(['chosen', 'chosen']); // whichever it is
		const reason = { id: 1, task_id: 1, ref: 'T-1', question: null, chosen: null };
		expect(states(-1, holder(1, { not_needed: reason }))).toEqual(['lost', 'lost']);
		// It takes part in the focus on one task through it, too.
		const d = decision(2, [[]], -1, holder(3), [6]);
		expect(decisionsFor(1, new Set([6]), [d]).decisions).toEqual([d]);
	});
	it('is laid out left to right, with room for every node', () => {
		const { nodes, lines } = forksOf([decision(1, [[5], [6]])]);
		const l = layoutGraph([5, 6, ...nodes.keys()], lines);
		const at = new Map(l.nodes.map((n) => [n.id, n]));
		const root = at.get(decisionNode(1))!;
		const option = l.nodes.find((n) => sizeOf(n.id, { width: 0, height: 0 }).width === OPTION_W)!;
		expect(option.x).toBeGreaterThanOrEqual(root.x + DECISION_W);
		expect(at.get(5)!.x).toBeGreaterThanOrEqual(option.x + OPTION_W);
		expect(l.width).toBeGreaterThanOrEqual(DECISION_W + OPTION_W + NODE_W);
		// The arrow keys follow the branches and go up and down within the options.
		expect(neighbour(l, decisionNode(1), 'right')).not.toBeNull();
		expect(neighbour(l, 5, 'left')).toBeLessThan(0);
		expect(neighbour(l, 5, 'down') ?? neighbour(l, 5, 'up')).toBe(6);
	});
	it('highlights all its branches', () => {
		const { lines } = forksOf([decision(1, [[5], [6]])]);
		const all = [...lines, { from: 6, to: 8 }];
		expect([...chainOf(decisionNode(1), all).after].filter(isTask).sort()).toEqual([5, 6, 8]);
	});
	it('stands in the frame of the project of its task', () => {
		const { nodes, lines } = forksOf([decision(1, [[5], [9]])]);
		const l = layoutProjects(
			[
				{ key: '1', ids: [5, ...nodes.keys()] },
				{ key: '2', ids: [9] }
			],
			lines
		);
		expect(l.frames.map((f) => f.key)).toEqual(['1', '2']);
		expect(l.edges).toHaveLength(lines.length);
	});
	it('takes part in the focus on one task', () => {
		const own = new Set([5, 6]);
		const outside = decision(2, [[6], [8]], -1, holder(3));
		const elsewhere = decision(4, [[8]], -1, holder(3));
		const mine = decisionsFor(1, own, [decision(1, [[5], [7]]), outside, elsewhere]);
		expect(mine.decisions.map((d) => d.id)).toEqual([1, 2]);
		expect([...mine.held]).toEqual([1]);
		const { nodes, lines } = forksOf(mine.decisions, (id, d) => mine.held.has(d.id) || own.has(id));
		expect(lines.filter((e) => isTask(e.to)).map((e) => e.to)).toEqual([5, 7, 6]);
		const f = focusOn(1, [5, 6, ...nodes.keys()], [5, 6, ...nodes.keys()], lines);
		expect(f.loose).toEqual([]);
		expect(f.after).toEqual([7]);
		for (const vertical of [false, true]) {
			const l = layoutFocus(f, vertical);
			expect(l.nodes.filter((n) => !n.outside)).toHaveLength(2 + nodes.size);
			for (const n of l.nodes) {
				const s = sizeOf(n.id, { width: 208, height: 80 });
				expect(n.x + s.width).toBeLessThanOrEqual(l.width + 0.5);
				expect(n.y + s.height).toBeLessThanOrEqual(l.height + 0.5);
			}
		}
	});
});

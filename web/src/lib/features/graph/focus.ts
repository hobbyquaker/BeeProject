/**
 * The graph of one task: its subtasks and the dependencies among them, with whatever leads out
 * of it one step far. Pure functions: which cards and arrows there are (`focusOn`), where they
 * go (`layoutFocus`), and what a click or a dropped arrow means.
 *
 * The picture: what the subtasks wait for on the left, the subtasks in a frame, what waits for
 * them on the right; subtasks without any dependency in rows of their own below. On a phone the
 * same from top to bottom.
 */
import type { DependencyEdge, Id, TaskLink, TaskSummary } from '$lib/api';
import { isRestricted } from '$lib/api';
import { isTask, sizeOf } from './decisions';
import {
	arrange,
	chainOf,
	curve,
	type Direction,
	type GraphLayout,
	type Placed,
	type PlacedEdge,
	type Point
} from './layout';

export const FOCUS_W = 208;
export const FOCUS_H = 80;
const PAD = 24;
const LOOSE_GAP = 20;
/** Room for the line of text above the loose cards. */
const LOOSE_HEAD = 34;
const SECTION_GAP = 44;

/** The task a `?focus=` means: a subtask stands for its parent. */
export function focusTask(
	ref: string,
	byRef: (ref: string) => TaskSummary | undefined,
	get: (id: Id) => TaskSummary | undefined
): TaskSummary | undefined {
	const task = byRef(ref.toUpperCase());
	return task?.parent_id ? get(task.parent_id) : task;
}

/** Which task to focus on for this card: its parent, itself when it has subtasks, or none. */
export function focusFor(
	task: TaskLink,
	parentOf: (task: TaskSummary) => TaskSummary | undefined
): TaskSummary | null {
	if (isRestricted(task)) return null;
	if (task.parent_id) return parentOf(task) ?? null;
	return task.subtask_count > 0 ? task : null;
}

export interface FocusGraph {
	parent: Id;
	/** Subtasks that take part in a dependency, and those that do not; in the order of the list. */
	linked: Id[];
	loose: Id[];
	/** Outside the task: what is waited for, and what waits. A task can be in both. */
	before: Id[];
	after: Id[];
	/** The arrows to draw. An end that is the focused task itself stands for the frame. */
	edges: DependencyEdge[];
	/**
	 * The arrows to follow for "waits for": what blocks the task blocks each of its subtasks, and
	 * what waits for the task waits for all of them.
	 */
	reach: DependencyEdge[];
}

/**
 * `shown`: the subtasks to show; `own`: all of them, so that a hidden (done) one is not taken
 * for a task from elsewhere. `edges`: those of the whole project.
 */
export function focusOn(
	parent: Id,
	shown: readonly Id[],
	own: readonly Id[],
	edges: readonly DependencyEdge[]
): FocusGraph {
	const inside = new Set(shown);
	const hidden = new Set(own.filter((id) => !inside.has(id)));
	const mine = edges.filter(
		(e) =>
			!hidden.has(e.from) &&
			!hidden.has(e.to) &&
			[e.from, e.to].some((id) => inside.has(id) || id === parent)
	);
	const before = new Set<Id>();
	const after = new Set<Id>();
	const linked = new Set<Id>();
	for (const { from, to } of mine) {
		if (inside.has(from)) linked.add(from);
		else if (inside.has(to) || from !== parent) before.add(from);
		if (inside.has(to)) linked.add(to);
		else if (inside.has(from) || to !== parent) after.add(to);
	}
	const whole = (e: DependencyEdge) =>
		(e.to === parent && !inside.has(e.from)) || (e.from === parent && !inside.has(e.to));
	const reach = edges.flatMap((e) => {
		if (!whole(e)) return [e];
		return shown.map((id) => (e.to === parent ? { from: e.from, to: id } : { from: id, to: e.to }));
	});
	return {
		parent,
		linked: shown.filter((id) => linked.has(id)),
		loose: shown.filter((id) => !linked.has(id)),
		before: [...before],
		after: [...after],
		edges: mine,
		reach
	};
}

export interface FocusEdge extends PlacedEdge {
	/** Halfway along the line: the place for its button. */
	mid: Point;
}
export interface Box {
	x: number;
	y: number;
	width: number;
	height: number;
}
export interface FocusLayout extends GraphLayout {
	edges: FocusEdge[];
	vertical: boolean;
	/** Around the subtasks, when something outside is shown too. */
	frame: Box | null;
	/** Where the heading of the loose cards goes. */
	loose: { x: number; y: number; width: number } | null;
}

const START = '#start';
const END = '#end';
const LOOSE = '#loose';

export function layoutFocus(f: FocusGraph, vertical = false): FocusLayout {
	const inside = new Set([...f.linked, ...f.loose]);
	const outside = f.before.length + f.after.length > 0;
	const gaps = vertical ? { rank: 40, node: 20 } : { rank: 52, node: 20 };
	// Everything is laid out from left to right; for a phone it is turned at the end.
	const card = { width: FOCUS_W, height: FOCUS_H };
	/** The size of a node along the way and across it. Keys are ids, with a mark behind those outside. */
	const dims = (key: string) => {
		const { width, height } = sizeOf(parseFloat(key), card);
		return vertical ? { long: height, across: width } : { long: width, across: height };
	};

	/** The key of an end of an arrow; null: the frame. */
	const start = (e: DependencyEdge) =>
		inside.has(e.from)
			? `${e.from}`
			: e.from === f.parent && !inside.has(e.to)
				? null
				: `${e.from}<`;
	const end = (e: DependencyEdge) =>
		inside.has(e.to) ? `${e.to}` : e.to === f.parent && !inside.has(e.from) ? null : `${e.to}>`;

	const nodes: Placed[] = [];
	const edges: FocusEdge[] = [];
	let frame: Box | null = null;
	let width = 0;
	let height = 0;
	const turn = <T extends Point>(p: T): T => (vertical ? { ...p, x: p.y, y: p.x } : p);
	const draw = (e: DependencyEdge, points: Point[]) => {
		const i = Math.floor((points.length - 1) / 2);
		edges.push({
			from: e.from,
			to: e.to,
			path: curve(points, vertical),
			mid: { x: (points[i].x + points[i + 1].x) / 2, y: (points[i].y + points[i + 1].y) / 2 }
		});
	};

	const columns = vertical ? 2 : 4;
	const grid = (cols: number) => {
		const n = Math.min(cols, f.loose.length);
		const rows = Math.ceil(f.loose.length / cols);
		return {
			width: n * FOCUS_W + (n - 1) * LOOSE_GAP,
			height: LOOSE_HEAD + rows * FOCUS_H + (rows - 1) * LOOSE_GAP
		};
	};
	let loose: FocusLayout['loose'] = null;
	const placeLoose = (x: number, y: number, cols: number) => {
		loose = { x, y, width: grid(cols).width };
		f.loose.forEach((id, i) =>
			nodes.push({
				key: `${id}`,
				id,
				x: x + (i % cols) * (FOCUS_W + LOOSE_GAP),
				y: y + LOOSE_HEAD + Math.floor(i / cols) * (FOCUS_H + LOOSE_GAP)
			})
		);
	};
	/** Nothing has an order yet, but the task as a whole does: the loose cards fill the frame. */
	const filled = f.linked.length === 0 && outside && f.loose.length > 0;

	if (f.linked.length || outside) {
		const boxes = [
			...[
				...f.before.map((id) => `${id}<`),
				...f.linked.map(String),
				...f.after.map((id) => `${id}>`)
			].map((key) => ({ key, width: dims(key).long, height: dims(key).across }))
		];
		const g = grid(columns);
		if (filled)
			boxes.push({
				key: LOOSE,
				width: vertical ? g.height : g.width,
				height: vertical ? g.width : g.height
			});
		// Two posts keep the outside cards out of the columns of the subtasks.
		const order: { from: string; to: string }[] = [];
		const core = [...f.linked.map(String), ...(filled ? [LOOSE] : [])];
		const inner = f.edges.filter((e) => inside.has(e.from) && inside.has(e.to));
		if (f.before.length) {
			boxes.push({ key: START, width: 0, height: 0 });
			order.push(...f.before.map((id) => ({ from: `${id}<`, to: START })));
			const later = new Set(inner.map((e) => `${e.to}`));
			order.push(...core.filter((k) => !later.has(k)).map((k) => ({ from: START, to: k })));
		}
		if (f.after.length) {
			boxes.push({ key: END, width: 0, height: 0 });
			order.push(...f.after.map((id) => ({ from: END, to: `${id}>` })));
			const earlier = new Set(inner.map((e) => `${e.from}`));
			const last = core.filter((k) => !earlier.has(k));
			// An option nobody depends on is a short stub: it stays beside the others.
			const cards = last.filter((k) => k === LOOSE || isTask(parseFloat(k)));
			order.push(...(cards.length ? cards : last).map((k) => ({ from: k, to: END })));
		}
		const links = f.edges.flatMap((e) => {
			const from = start(e);
			const to = end(e);
			return from !== null && to !== null ? [{ from, to }] : [];
		});
		const a = arrange(boxes, links, gaps, order);
		const at = new Map(a.nodes.map((n) => [n.key, n]));

		if (outside) {
			const cards = core.map((k) => ({ ...at.get(k)!, ...boxes.find((b) => b.key === k)! }));
			const x1 = Math.min(...cards.map((c) => c.x)) - PAD;
			const x2 = Math.max(...cards.map((c) => c.x + c.width)) + PAD;
			const ys = [
				...cards.flatMap((c) => [c.y, c.y + c.height]),
				...a.lines.flatMap((l) => l.points.filter((p) => p.x > x1 && p.x < x2).map((p) => p.y))
			];
			const y1 = Math.min(...ys) - PAD;
			const y2 = Math.max(...ys) + PAD;
			frame = { x: x1, y: y1, width: x2 - x1, height: y2 - y1 };
		}
		for (const n of a.nodes) {
			if (n.key === START || n.key === END || n.key === LOOSE) continue;
			const id = parseFloat(n.key);
			nodes.push({ ...turn(n), key: n.key, id, outside: !/\d$/.test(n.key) });
		}
		const lines = new Map(a.lines.map((l) => [`${l.from}|${l.to}`, l.points]));
		for (const e of f.edges) {
			const from = start(e);
			const to = end(e);
			let points: Point[];
			if (from !== null && to !== null) points = lines.get(`${from}|${to}`)!;
			else {
				const card = at.get((from ?? to)!)!;
				const { long, across } = dims((from ?? to)!);
				const y = card.y + across / 2;
				const border = Math.min(Math.max(y, frame!.y + 20), frame!.y + frame!.height - 20);
				points =
					to === null
						? [
								{ x: card.x + long, y },
								{ x: frame!.x, y: border }
							]
						: [
								{ x: frame!.x + frame!.width, y: border },
								{ x: card.x, y }
							];
			}
			draw(e, points.map(turn));
		}
		if (frame && vertical)
			frame = { x: frame.y, y: frame.x, width: frame.height, height: frame.width };
		if (filled) {
			const p = turn(at.get(LOOSE)!);
			placeLoose(p.x, p.y, columns);
		}
		width = vertical ? a.height : a.width;
		height = vertical ? a.width : a.height;
		if (frame) {
			width = Math.max(width, frame.x + frame.width);
			height = Math.max(height, frame.y + frame.height);
		}
	}
	if (f.loose.length && !filled) {
		// Below the subtasks with an order, not below what is outside.
		const box = frame as Box | null;
		const from = box && !vertical ? box.x + PAD : 0;
		const fitting = Math.floor((width - from + LOOSE_GAP) / (FOCUS_W + LOOSE_GAP));
		const cols = vertical ? columns : Math.max(fitting, f.linked.length ? 3 : columns);
		const g = grid(cols);
		const y = height ? height + SECTION_GAP : 0;
		const x = vertical ? (width - g.width) / 2 : from;
		placeLoose(x, y, cols);
		width = Math.max(width, x + g.width);
		height = y + g.height;
	}

	// The frame and centred rows may begin left of or above everything else.
	const f0 = frame as Box | null;
	const l0 = loose as FocusLayout['loose'];
	const dx = -Math.min(0, f0?.x ?? 0, l0?.x ?? 0);
	const dy = -Math.min(0, f0?.y ?? 0);
	if (dx || dy)
		return moved({ nodes, edges, frame: f0, loose: l0, width, height, vertical }, dx, dy);
	return { nodes, edges, frame: f0, loose: l0, width, height, vertical };
}

function moved(l: FocusLayout, dx: number, dy: number): FocusLayout {
	const by = <T extends Point>(p: T): T => ({ ...p, x: p.x + dx, y: p.y + dy });
	return {
		...l,
		nodes: l.nodes.map(by),
		edges: l.edges.map((e) => ({
			...e,
			mid: by(e.mid),
			path: e.path.replace(
				/(-?[\d.]+),(-?[\d.]+)/g,
				(_, x: string, y: string) => `${+(+x + dx).toFixed(1)},${+(+y + dy).toFixed(1)}`
			)
		})),
		frame: l.frame && by(l.frame),
		loose: l.loose && by(l.loose),
		width: l.width + dx,
		height: l.height + dy
	};
}

/**
 * The card an arrow key leads to: along the arrows where there is one, otherwise the nearest
 * card that way, so the loose cards are within reach too.
 */
export function step(l: FocusLayout, id: Id, direction: Direction): Id | null {
	const me = l.nodes.find((n) => n.id === id);
	if (!me) return null;
	const back = direction === 'left' || direction === 'up';
	const sideways = direction === 'left' || direction === 'right';
	const far = (n: Placed) => (sideways ? n.x - me.x : n.y - me.y) * (back ? -1 : 1);
	const off = (n: Placed) => Math.abs(sideways ? n.y - me.y : n.x - me.x);
	const that = l.nodes.filter((n) => n.id !== id && far(n) > 1);
	const joined = new Set(
		l.edges.filter((e) => (back ? e.to : e.from) === id).map((e) => (back ? e.from : e.to))
	);
	const along = sideways !== l.vertical ? that.filter((n) => joined.has(n.id)) : [];
	const best = (list: Placed[]) =>
		[...list].sort((a, b) => far(a) + 3 * off(a) - far(b) - 3 * off(b))[0]?.id ?? null;
	return best(along) ?? best(that);
}

/** The card under a point of the picture, or within `slack` of it. */
export function cardAt(l: GraphLayout, p: Point, slack = 0): Placed | null {
	return (
		l.nodes.find(
			(n) =>
				isTask(n.id) &&
				p.x >= n.x - slack &&
				p.x <= n.x + FOCUS_W + slack &&
				p.y >= n.y - slack &&
				p.y <= n.y + FOCUS_H + slack
		) ?? null
	);
}

/**
 * Where the dot of a card is that arrows are drawn from. In the phone's picture it stands beside
 * the arrow that leaves the card, or a finger's dot would hide arrow and title.
 */
export function portOf(card: Point, vertical: boolean): Point {
	return vertical
		? { x: card.x + FOCUS_W - 26, y: card.y + FOCUS_H }
		: { x: card.x + FOCUS_W, y: card.y + FOCUS_H / 2 };
}

export type Verdict = 'ok' | 'linked' | 'cycle' | 'none';

/** What an arrow from one task to another would mean, as far as one can tell from here. */
export function verdict(
	from: Id,
	to: Id,
	parent: Id | null,
	edges: readonly DependencyEdge[]
): Verdict {
	if (from === to || to === parent) return 'none';
	if (edges.some((e) => e.from === from && e.to === to)) return 'linked';
	return chainOf(from, edges).before.has(to) ? 'cycle' : 'ok';
}

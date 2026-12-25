/**
 * The layout of the dependency graph: layered left to right, blockers before what they block.
 * dagre places each connected group on its own; the groups are then packed in rows, so many
 * small chains do not become one endless column. Also the graph questions the view asks
 * (what is upstream, which card is next in a direction). Pure functions.
 */
import { Graph, layout as dagre } from '@dagrejs/dagre';
import type { DependencyEdge, Id } from '$lib/api';
import { sizeOf } from './decisions';

export const NODE_W = 232;
export const NODE_H = 74;
const CARD = { width: NODE_W, height: NODE_H };
const RANK_GAP = 72;
const NODE_GAP = 18;
const GROUP_GAP = 56;

export interface Placed {
	id: Id;
	/** Top left corner. */
	x: number;
	y: number;
	/** Focus only: a card's own key (a task outside can be shown twice), and that it is outside. */
	key?: string;
	outside?: boolean;
}
export interface PlacedEdge extends DependencyEdge {
	/** An SVG path from the blocker's right side to the left side of the blocked task. */
	path: string;
}
export interface GraphLayout {
	/** In reading order: by column, then from top to bottom. */
	nodes: Placed[];
	edges: PlacedEdge[];
	width: number;
	height: number;
}

/** Split into connected groups, the largest first. */
export function components(ids: readonly Id[], edges: readonly DependencyEdge[]): Id[][] {
	const near = neighbours(ids, edges);
	const seen = new Set<Id>();
	const out: Id[][] = [];
	for (const start of ids) {
		if (seen.has(start)) continue;
		seen.add(start);
		const group = [start];
		for (let i = 0; i < group.length; i++)
			for (const n of near.get(group[i])!)
				if (!seen.has(n)) {
					seen.add(n);
					group.push(n);
				}
		out.push(group);
	}
	return out.sort((a, b) => b.length - a.length);
}

function neighbours(ids: readonly Id[], edges: readonly DependencyEdge[]): Map<Id, Id[]> {
	const near = new Map<Id, Id[]>(ids.map((id) => [id, []]));
	for (const e of edges) {
		near.get(e.from)?.push(e.to);
		near.get(e.to)?.push(e.from);
	}
	return near;
}

export type Point = { x: number; y: number };

/** A smooth line through the points, leaving and arriving horizontally (or vertically). */
export function curve(points: Point[], vertical = false): string {
	const r = (n: number) => Math.round(n * 10) / 10;
	let d = `M${r(points[0].x)},${r(points[0].y)}`;
	for (let i = 1; i < points.length; i++) {
		const a = points[i - 1];
		const b = points[i];
		if (vertical ? a.x === b.x : a.y === b.y) {
			d += `L${r(b.x)},${r(b.y)}`;
			continue;
		}
		if (vertical) {
			const bend = Math.max(Math.abs(b.y - a.y) / 2, 24);
			d += `C${r(a.x)},${r(a.y + bend)} ${r(b.x)},${r(b.y - bend)} ${r(b.x)},${r(b.y)}`;
			continue;
		}
		const bend = Math.max(Math.abs(b.x - a.x) / 2, 24);
		d += `C${r(a.x + bend)},${r(a.y)} ${r(b.x - bend)},${r(b.y)} ${r(b.x)},${r(b.y)}`;
	}
	return d;
}

/** `aspect`: the width to height ratio the whole picture should aim for. */
export function layoutGraph(
	ids: readonly Id[],
	edges: readonly DependencyEdge[],
	aspect = 1.6
): GraphLayout {
	const known = new Set(ids);
	const real = edges.filter((e) => known.has(e.from) && known.has(e.to) && e.from !== e.to);
	const groups = components(ids, real).map((group) => layoutGroup(group, real));

	const area = groups.reduce((sum, g) => sum + (g.width + GROUP_GAP) * (g.height + GROUP_GAP), 0);
	const rowWidth = Math.max(Math.sqrt(area * aspect), ...groups.map((g) => g.width));
	const out: GraphLayout = { nodes: [], edges: [], width: 0, height: 0 };
	let x = 0;
	let y = 0;
	let rowHeight = 0;
	for (const g of groups) {
		if (x > 0 && x + g.width > rowWidth) {
			x = 0;
			y += rowHeight + GROUP_GAP;
			rowHeight = 0;
		}
		out.nodes.push(...g.nodes.map((n) => ({ ...n, x: n.x + x, y: n.y + y })));
		out.edges.push(
			...g.lines.map((l) => ({ from: l.from, to: l.to, path: curve(shift(l, x, y)) }))
		);
		out.width = Math.max(out.width, x + g.width);
		out.height = Math.max(out.height, y + g.height);
		x += g.width + GROUP_GAP;
		rowHeight = Math.max(rowHeight, g.height);
	}
	return out;
}

const shift = (line: { points: Point[] }, dx: number, dy: number): Point[] =>
	line.points.map((p) => ({ x: p.x + dx, y: p.y + dy }));

/** A project in the picture of all of them: a frame around its cards. */
export interface ProjectFrame {
	key: string;
	x: number;
	y: number;
	width: number;
	height: number;
}
export interface FramedLayout extends GraphLayout {
	frames: ProjectFrame[];
}
const FRAME_PAD = 20;
/** Room for the name of the project, also when the picture is small and the name is drawn larger. */
export const FRAME_HEAD = 48;

/**
 * Several projects in one picture: each is laid out on its own in a frame, and the lines between
 * projects run from frame to frame. A project others wait for stands before them.
 */
export function layoutProjects(
	projects: readonly { key: string; ids: readonly Id[] }[],
	edges: readonly DependencyEdge[],
	aspect = 1.6
): FramedLayout {
	const owner = new Map(projects.flatMap((p) => p.ids.map((id) => [id, p.key] as const)));
	const between = edges.filter(
		(e) => owner.has(e.from) && owner.has(e.to) && owner.get(e.from) !== owner.get(e.to)
	);
	const waiting = projects.filter((p) => p.ids.length > 0);
	const boxes: { key: string; inner: GraphLayout; width: number; height: number }[] = [];
	while (waiting.length > 0) {
		const left = new Set(waiting.map((p) => p.key));
		const waitsFor = (key: string) =>
			between.filter((e) => owner.get(e.to) === key && left.has(owner.get(e.from)!)).length;
		// In a circle of projects the one with the fewest open ends goes first.
		const next = waiting.reduce((best, p) => (waitsFor(p.key) < waitsFor(best.key) ? p : best));
		waiting.splice(waiting.indexOf(next), 1);
		const inner = layoutGraph(next.ids, edges, aspect);
		boxes.push({
			key: next.key,
			inner,
			width: inner.width + 2 * FRAME_PAD,
			height: inner.height + FRAME_HEAD + FRAME_PAD
		});
	}

	const area = boxes.reduce((n, b) => n + (b.width + GROUP_GAP) * (b.height + GROUP_GAP), 0);
	const rowWidth = Math.max(Math.sqrt(area * aspect), ...boxes.map((b) => b.width));
	const out: FramedLayout = { nodes: [], edges: [], frames: [], width: 0, height: 0 };
	let [x, y, rowHeight] = [0, 0, 0];
	for (const { key, inner, width, height } of boxes) {
		if (x > 0 && x + width > rowWidth) {
			x = 0;
			y += rowHeight + GROUP_GAP;
			rowHeight = 0;
		}
		out.frames.push({ key, x, y, width, height });
		const [dx, dy] = [x + FRAME_PAD, y + FRAME_HEAD];
		out.nodes.push(...inner.nodes.map((n) => ({ ...n, x: n.x + dx, y: n.y + dy })));
		out.edges.push(...inner.edges.map((e) => ({ ...e, path: shiftPath(e.path, dx, dy) })));
		out.width = Math.max(out.width, x + width);
		out.height = Math.max(out.height, y + height);
		x += width + GROUP_GAP;
		rowHeight = Math.max(rowHeight, height);
	}
	const at = new Map(out.nodes.map((n) => [n.id, n]));
	for (const e of between) {
		const [a, b] = [at.get(e.from)!, at.get(e.to)!];
		out.edges.push({
			from: e.from,
			to: e.to,
			path: curve([
				{ x: a.x + sizeOf(a.id, CARD).width, y: a.y + sizeOf(a.id, CARD).height / 2 },
				{ x: b.x, y: b.y + sizeOf(b.id, CARD).height / 2 }
			])
		});
	}
	return out;
}

/** The paths of `curve` consist of absolute points only. */
const shiftPath = (path: string, dx: number, dy: number): string =>
	path.replace(
		/(-?[\d.]+),(-?[\d.]+)/g,
		(_, x: string, y: string) =>
			`${Math.round((Number(x) + dx) * 10) / 10},${Math.round((Number(y) + dy) * 10) / 10}`
	);

interface Group {
	nodes: Placed[];
	lines: (DependencyEdge & { points: Point[] })[];
	width: number;
	height: number;
}

function layoutGroup(group: readonly Id[], edges: readonly DependencyEdge[]): Group {
	const inside = new Set(group);
	const a = arrange(
		group.map((id) => ({ key: String(id), ...sizeOf(id, CARD) })),
		edges
			.filter((e) => inside.has(e.from))
			.map((e) => ({ from: String(e.from), to: String(e.to) })),
		{ rank: RANK_GAP, node: NODE_GAP }
	);
	return {
		nodes: a.nodes.map((n) => ({ id: Number(n.key), x: n.x, y: n.y })),
		lines: a.lines.map((l) => ({ from: Number(l.from), to: Number(l.to), points: l.points })),
		width: a.width,
		height: a.height
	};
}

export interface Arranged {
	/** Top left corners, by column, then from top to bottom. */
	nodes: { key: string; x: number; y: number }[];
	lines: { from: string; to: string; points: Point[] }[];
	width: number;
	height: number;
}

/**
 * Boxes in columns from left to right along the lines. `order` only keeps boxes in the right
 * columns; it gives no line. The lines keep clear of the boxes they pass.
 */
export function arrange(
	boxes: readonly { key: string; width: number; height: number }[],
	links: readonly { from: string; to: string }[],
	gaps: { rank: number; node: number },
	order: readonly { from: string; to: string }[] = []
): Arranged {
	const g = new Graph();
	g.setGraph({ rankdir: 'LR', ranksep: gaps.rank, nodesep: gaps.node, edgesep: 14 });
	g.setDefaultEdgeLabel(() => ({}));
	for (const b of boxes) g.setNode(b.key, { width: b.width, height: b.height });
	for (const e of order) g.setEdge(e.from, e.to);
	for (const e of links) g.setEdge(e.from, e.to);
	dagre(g);

	const size = new Map(boxes.map((b) => [b.key, b]));
	const centre = new Map<string, Point>();
	for (const b of boxes) {
		const n = g.node(b.key) as unknown as Point;
		centre.set(b.key, { x: n.x, y: n.y });
	}
	const left = Math.min(...boxes.map((b) => centre.get(b.key)!.x - b.width / 2));
	const columns = new Map<number, number>();
	for (const b of boxes) {
		const x = centre.get(b.key)!.x;
		columns.set(x, Math.max(columns.get(x) ?? 0, b.width));
	}
	const stops = [...columns].sort((a, b) => a[0] - b[0]);

	const lines = links.map((e) => {
		const a = centre.get(e.from)!;
		const b = centre.get(e.to)!;
		const via = ((g.edge(e.from, e.to) as { points?: Point[] }).points ?? []).slice(1, -1);
		const points: Point[] = [{ x: a.x + size.get(e.from)!.width / 2, y: a.y }];
		// Where the line passes a column, it runs straight through the gap dagre kept free.
		for (const [x, width] of stops.filter(([c, w]) => w > 0 && c > a.x && c < b.x)) {
			const p = via.reduce<Point | null>(
				(best, q) => (!best || Math.abs(q.x - x) < Math.abs(best.x - x) ? q : best),
				null
			);
			if (p) points.push({ x: x - width / 2, y: p.y }, { x: x + width / 2, y: p.y });
		}
		points.push({ x: b.x - size.get(e.to)!.width / 2, y: b.y });
		return { ...e, points };
	});

	// The outermost lines may run above or below all cards.
	const ys = [
		...boxes.flatMap((b) => {
			const y = centre.get(b.key)!.y;
			return [y - b.height / 2, y + b.height / 2];
		}),
		...lines.flatMap((l) => l.points.map((p) => p.y))
	];
	const top = Math.min(...ys);
	const nodes = boxes
		.map((b) => {
			const c = centre.get(b.key)!;
			return { key: b.key, x: c.x - b.width / 2 - left, y: c.y - b.height / 2 - top };
		})
		.sort((p, q) => p.x - q.x || p.y - q.y);
	return {
		nodes,
		lines: lines.map((l) => ({ ...l, points: shift(l, -left, -top) })),
		width: Math.max(...nodes.map((n) => n.x + size.get(n.key)!.width)),
		height: Math.max(...ys) - top
	};
}

export interface Chain {
	/** Everything that has to be done before, directly or through others. */
	before: Set<Id>;
	/** Everything that waits for it, directly or through others. */
	after: Set<Id>;
}

export function chainOf(id: Id, edges: readonly DependencyEdge[]): Chain {
	const walk = (from: 'from' | 'to', to: 'from' | 'to') => {
		const next = new Map<Id, Id[]>();
		for (const e of edges) {
			const list = next.get(e[from]);
			if (list) list.push(e[to]);
			else next.set(e[from], [e[to]]);
		}
		const seen = new Set<Id>();
		const queue = [id];
		for (let at = queue.pop(); at !== undefined; at = queue.pop())
			for (const n of next.get(at) ?? [])
				if (n !== id && !seen.has(n)) {
					seen.add(n);
					queue.push(n);
				}
		return seen;
	};
	return { before: walk('to', 'from'), after: walk('from', 'to') };
}

export type Direction = 'left' | 'right' | 'up' | 'down';

/**
 * The card to go to with an arrow key: left and right follow the dependencies (the nearest
 * blocker or blocked task), up and down stay in the column. At its end they go on to the nearest card
 * there is, if the picture has frames (`anywhere`).
 */
export function neighbour(
	layout: GraphLayout,
	id: Id,
	direction: Direction,
	anywhere = false
): Id | null {
	const at = new Map(layout.nodes.map((n) => [n.id, n]));
	const me = at.get(id);
	if (!me) return null;
	let options: Placed[];
	if (direction === 'left' || direction === 'right') {
		options = layout.edges
			.filter((e) => (direction === 'left' ? e.to : e.from) === id)
			.map((e) => at.get(direction === 'left' ? e.from : e.to)!);
	} else {
		const beyond = layout.nodes.filter((n) => (direction === 'up' ? n.y < me.y : n.y > me.y));
		// Decisions and their options are not as wide as cards: a column is where the middles meet.
		const middle = (n: Placed) => n.x + sizeOf(n.id, CARD).width / 2;
		options = beyond.filter((n) => Math.abs(middle(n) - middle(me)) < 1);
		if (options.length === 0 && anywhere) options = beyond;
	}
	const distance = (n: Placed) => Math.abs(n.y - me.y) + Math.abs(n.x - me.x) / 4;
	options.sort((a, b) => distance(a) - distance(b));
	return options[0]?.id ?? null;
}

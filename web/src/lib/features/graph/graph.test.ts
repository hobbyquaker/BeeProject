import { describe, expect, it } from 'vitest';
import {
	chainOf,
	components,
	layoutGraph,
	layoutProjects,
	neighbour,
	NODE_H,
	NODE_W
} from './layout';
import { fit, pullAlong, reveal, startAt, wheelMeaning, zoomAt } from './view';

const e = (from: number, to: number) => ({ from, to });
// 1 → 2 → 4 → 5, 1 → 3 → 4, 1 → 5 and the pair 8 → 9
const ids = [5, 4, 3, 2, 1, 9, 8];
const edges = [e(1, 2), e(1, 3), e(2, 4), e(3, 4), e(4, 5), e(1, 5), e(8, 9)];

function overlaps(l: ReturnType<typeof layoutGraph>): boolean {
	return l.nodes.some((a, i) =>
		l.nodes.some((b, j) => i < j && Math.abs(a.x - b.x) < NODE_W && Math.abs(a.y - b.y) < NODE_H)
	);
}

describe('layout', () => {
	it('puts every blocker left of what it blocks, without overlaps', () => {
		const l = layoutGraph(ids, edges);
		const x = new Map(l.nodes.map((n) => [n.id, n.x]));
		for (const { from, to } of edges) expect(x.get(from)! + NODE_W).toBeLessThan(x.get(to)!);
		expect(l.nodes).toHaveLength(ids.length);
		expect(l.edges).toHaveLength(edges.length);
		expect(overlaps(l)).toBe(false);
		for (const n of l.nodes) {
			expect(n.x).toBeGreaterThanOrEqual(0);
			expect(n.y).toBeGreaterThanOrEqual(0);
			expect(n.x + NODE_W).toBeLessThanOrEqual(l.width + 0.01);
			expect(n.y + NODE_H).toBeLessThanOrEqual(l.height + 0.01);
		}
	});
	it('copes with nothing, unknown ends, self references and cycles', () => {
		expect(layoutGraph([], [])).toMatchObject({ nodes: [], edges: [], width: 0, height: 0 });
		const l = layoutGraph([1, 2], [e(1, 2), e(2, 1), e(1, 1), e(1, 77)]);
		expect(l.nodes).toHaveLength(2);
		expect(l.edges).toHaveLength(2);
	});
	it('packs many small groups instead of stacking them', () => {
		const many = Array.from({ length: 40 }, (_, i) => i + 1);
		const pairs = many.filter((n) => n % 2).map((n) => e(n, n + 1));
		const l = layoutGraph(many, pairs);
		expect(overlaps(l)).toBe(false);
		expect(l.width / l.height).toBeGreaterThan(0.8);
		expect(l.width / l.height).toBeLessThan(3);
	});
	it('finds the groups, the largest first', () => {
		expect(components(ids, edges).map((c) => c.length)).toEqual([5, 2]);
	});
});

describe('chains and neighbours', () => {
	it('follows the arrows both ways, also in a cycle', () => {
		const c = chainOf(4, edges);
		expect([...c.before].sort()).toEqual([1, 2, 3]);
		expect([...c.after]).toEqual([5]);
		expect([...chainOf(1, [e(1, 2), e(2, 1)]).before]).toEqual([2]);
	});
	it('goes along dependencies and within the column', () => {
		const l = layoutGraph(ids, edges);
		expect(neighbour(l, 5, 'left')).toBe(4);
		expect(neighbour(l, 8, 'right')).toBe(9);
		expect(neighbour(l, 1, 'left')).toBeNull();
		const [upper, lower] = l.nodes.filter((n) => n.id === 2 || n.id === 3).map((n) => n.id);
		expect(neighbour(l, upper, 'down')).toBe(lower);
		expect(neighbour(l, lower, 'up')).toBe(upper);
	});
});

describe('view', () => {
	it('gives away less of a low screen', () => {
		const [content, low] = [
			{ width: 1000, height: 400 },
			{ width: 740, height: 274 }
		];
		expect(fit(content, low, 0.1, 12).k).toBeCloseTo(0.625);
		expect(fit(content, low, 0.1).k).toBeCloseTo(0.525);
		expect(fit({ width: 2000, height: 900 }, low, 0.6, 12)).toEqual({ k: 0.6, x: 12, y: 12 });
	});
	it('zooms around the pointer', () => {
		const v = zoomAt({ x: 10, y: 20, k: 1 }, 0.5, 110, 220);
		expect(v).toEqual({ k: 0.5, x: 60, y: 120 });
	});
	it('fits everything, or starts top left when that would be too small', () => {
		const frame = { width: 1000, height: 600 };
		expect(fit({ width: 200, height: 100 }, frame)).toEqual({ k: 1, x: 400, y: 250 });
		const all = fit({ width: 4000, height: 1000 }, frame);
		expect(all.k * 4000).toBeLessThanOrEqual(1000);
		expect(fit({ width: 4000, height: 1000 }, frame, 0.5)).toMatchObject({ k: 0.5, x: 32 });
	});
	it('starts at the first card where not everything fits', () => {
		const frame = { width: 390, height: 600 };
		const card = { width: 208, height: 80, y: 0 };
		const wide = { width: 700, height: 300 };
		// On the left, in the middle, on the right of the picture.
		expect(startAt({ ...card, x: 0 }, wide, frame, 0.75)).toMatchObject({ k: 0.75, x: 32 });
		const middle = startAt({ ...card, x: 246 }, wide, frame, 0.75);
		expect(middle.x + (246 + 104) * middle.k).toBe(195);
		expect(middle.y).toBe((600 - 300 * 0.75) / 2);
		expect(startAt({ ...card, x: 492 }, wide, frame, 0.75).x).toBe(390 - 32 - 525);
		// Small enough: as `fit` shows it.
		const small = { width: 300, height: 300 };
		expect(startAt({ ...card, x: 0 }, small, frame, 0.75)).toEqual(fit(small, frame, 0.75));
	});
	it('pulls the picture along when an arrow is drawn to the edge', () => {
		const frame = { width: 1000, height: 600 };
		const content = { width: 3000, height: 400 };
		const v = { x: 32, y: 100, k: 1 };
		const at = (x: number, y: number, ms = 16) => pullAlong(v, { x, y }, content, frame, ms);
		expect(at(500, 300)).toEqual(v);
		expect(at(980, 300).x).toBeLessThan(32);
		expect(at(980, 300).y).toBe(100);
		expect(at(1200, 300).x).toBeLessThan(at(980, 300).x);
		// Not further than to the end of the picture, and not where all of it is in sight.
		expect(at(1200, 300, 60_000).x).toBe(1000 - 32 - 3000);
		expect(at(0, 300)).toEqual(v);
		expect(at(500, 599).y).toBe(100);
	});
	it('moves only as far as needed to reveal a card', () => {
		const frame = { width: 1000, height: 600 };
		const card = { x: 700, y: 100, width: 200, height: 70 };
		const v = { x: 0, y: 0, k: 1 };
		expect(reveal(v, card, frame)).toEqual(v);
		expect(reveal(v, card, frame, 500).x).toBe(-424);
	});
	it('tells a mouse wheel from a trackpad', () => {
		const w = { ctrlKey: false, metaKey: false, deltaX: 0, deltaY: 100, deltaMode: 0 };
		expect(wheelMeaning(w)).toBe('zoom');
		expect(wheelMeaning({ ...w, deltaY: 4.5 })).toBe('pan');
		expect(wheelMeaning({ ...w, deltaX: 12, deltaY: 60 })).toBe('pan');
		expect(wheelMeaning({ ...w, deltaY: 3, ctrlKey: true })).toBe('zoom');
	});
});

describe('all projects in one picture', () => {
	const projects = [
		{ key: 'a', ids: [4, 5] },
		{ key: 'none', ids: [] },
		{ key: 'b', ids: [1, 2, 3] }
	];
	const lines = [e(1, 2), e(2, 3), e(3, 4), e(4, 5)];
	const l = layoutProjects(projects, lines);

	it('keeps each project in a frame of its own', () => {
		expect(l.frames.map((f) => f.key)).toEqual(['b', 'a']); // the one the other waits for first
		expect(overlaps(l)).toBe(false);
		for (const { key, ids } of projects)
			for (const n of l.nodes.filter((x) => ids.includes(x.id))) {
				const f = l.frames.find((x) => x.key === key)!;
				expect(n.x).toBeGreaterThan(f.x);
				expect(n.y).toBeGreaterThan(f.y);
				expect(n.x + NODE_W).toBeLessThan(f.x + f.width);
				expect(n.y + NODE_H).toBeLessThan(f.y + f.height);
			}
	});

	it('draws every arrow, from card to card, also between the frames', () => {
		expect(l.edges).toHaveLength(lines.length);
		const at = new Map(l.nodes.map((n) => [n.id, n]));
		for (const { from, to, path } of l.edges) {
			const numbers = path.match(/-?[\d.]+/g)!.map(Number);
			expect(numbers[0]).toBeCloseTo(at.get(from)!.x + NODE_W, 0);
			expect(numbers[1]).toBeCloseTo(at.get(from)!.y + NODE_H / 2, 0);
			expect(numbers.at(-2)).toBeCloseTo(at.get(to)!.x, 0);
			expect(numbers.at(-1)).toBeCloseTo(at.get(to)!.y + NODE_H / 2, 0);
		}
	});

	it('ends with projects that wait for each other, and with none', () => {
		const circle = layoutProjects(
			[
				{ key: 'a', ids: [1, 2] },
				{ key: 'b', ids: [3, 4] }
			],
			[e(1, 3), e(4, 2)]
		);
		expect(circle.frames).toHaveLength(2);
		expect(layoutProjects([], [])).toMatchObject({ nodes: [], frames: [], width: 0 });
	});

	it('goes on to the next card with the arrow keys where a column ends', () => {
		const two = layoutProjects([{ key: 'a', ids: [1, 2] }], [e(1, 2)]);
		expect(neighbour(two, 1, 'down')).toBeNull();
		const [top, low] = [
			{ id: 1, x: 0, y: 0 },
			{ id: 2, x: 40, y: 300 }
		];
		const picture = { ...two, nodes: [top, low] };
		expect(neighbour(picture, 1, 'down', true)).toBe(2);
	});
});

/** The page tree as plain data: looking pages up, and where a dragged page would land. */
import type { WikiNode } from '$lib/api';

export interface Entry {
	node: WikiNode;
	parent: WikiNode | null;
	siblings: readonly WikiNode[];
	/** Position among the siblings. */
	at: number;
	depth: number;
}
/** All pages by path, in tree order. */
export type TreeIndex = ReadonlyMap<string, Entry>;

export function indexTree(tree: readonly WikiNode[]): TreeIndex {
	const out = new Map<string, Entry>();
	const walk = (siblings: readonly WikiNode[], parent: WikiNode | null, depth: number) => {
		siblings.forEach((node, at) => {
			out.set(node.path, { node, parent, siblings, at, depth });
			walk(node.children, node, depth + 1);
		});
	};
	walk(tree, null, 0);
	return out;
}

export const parentPath = (path: string) => path.slice(0, Math.max(0, path.lastIndexOf('/')));

/** Whether a page is `root` or lies below it. */
export const isWithin = (path: string, root: string) =>
	path === root || path.startsWith(root + '/');

/** The path of a page after `from`, which is that page or one above it, became `to`. */
export function followMove(path: string, from: string, to: string): string {
	return isWithin(path, from) ? to + path.slice(from.length) : path;
}

/** The paths above a page, outermost first. */
export function ancestors(path: string): string[] {
	const parts = path.split('/');
	return parts.slice(1).map((_, i) => parts.slice(0, i + 1).join('/'));
}

export function countBelow(node: WikiNode): number {
	return node.children.reduce((n, c) => n + 1 + countBelow(c), 0);
}

export interface Place {
	parent_path: string;
	/** The page it goes in front of; null: last. */
	before_path: string | null;
}
export type Zone = 'before' | 'inside' | 'after';

/**
 * Where a page goes when it is dropped on another one. `null`: nowhere, because the target is the
 * page itself or below it, or because it is there already.
 */
export function placeFor(
	index: TreeIndex,
	dragged: string,
	over: string,
	zone: Zone,
	overOpen = false
): Place | null {
	const target = index.get(over);
	const source = index.get(dragged);
	if (!target || !source || isWithin(over, dragged)) return null;
	let place: Place;
	if (zone === 'inside') {
		place = { parent_path: over, before_path: null };
	} else if (zone === 'after' && overOpen && target.node.children.length) {
		// Below an open page comes its first subpage, not its next sibling.
		place = { parent_path: over, before_path: target.node.children[0].path };
	} else {
		const next = zone === 'before' ? target.node : target.siblings[target.at + 1];
		place = { parent_path: target.parent?.path ?? '', before_path: next?.path ?? null };
	}
	if (place.before_path === dragged) return null;
	const sameParent = (source.parent?.path ?? '') === place.parent_path;
	const next = source.siblings[source.at + 1]?.path ?? null;
	return sameParent && next === place.before_path ? null : place;
}

/** The tree after a move, before the server has said so. Paths stay as they were. */
export function moveNode(tree: readonly WikiNode[], path: string, place: Place): WikiNode[] {
	const moved = indexTree(tree).get(path)?.node;
	if (!moved) return [...tree];
	const insert = (children: readonly WikiNode[]) => {
		const at = children.findIndex((c) => c.path === place.before_path);
		return at < 0 ? [...children, moved] : children.toSpliced(at, 0, moved);
	};
	const walk = (nodes: readonly WikiNode[]): WikiNode[] =>
		nodes
			.filter((n) => n.path !== path)
			.map((n) => {
				const children = walk(n.children);
				return { ...n, children: n.path === place.parent_path ? insert(children) : children };
			});
	const rest = walk(tree);
	return place.parent_path === '' ? insert(rest) : rest;
}

/** For comparing what people type with titles: no case, no accents, ß as ss. */
export function fold(text: string): string {
	return text.toLowerCase().replace(/ß/g, 'ss').normalize('NFD').replace(/\p{M}/gu, '');
}
/** The same with umlauts written out ("kueche"). */
const spell = (text: string) =>
	fold(text.toLowerCase().replace(/ä/g, 'ae').replace(/ö/g, 'oe').replace(/ü/g, 'ue'));

/** Pages whose title contains the query, the best first; an empty query matches all in tree order. */
export function findPages(index: TreeIndex, query: string, limit = Infinity): Entry[] {
	const q = fold(query.trim());
	const all = [...index.values()];
	if (!q) return all.slice(0, limit);
	const rank = (title: string) => {
		for (const text of [fold(title), spell(title)]) {
			if (text.startsWith(q)) return 0;
			if (text.split(/[^\p{L}\p{N}]+/u).some((w) => w.startsWith(q))) return 1;
			if (text.includes(q)) return 2;
		}
		return 3;
	};
	return all
		.map((entry) => ({ entry, rank: rank(entry.node.title) }))
		.filter((x) => x.rank < 3)
		.sort((a, b) => a.rank - b.rank)
		.slice(0, limit)
		.map((x) => x.entry);
}

/**
 * A markdown text as the editor's document, and back, **without touching what nobody changed**.
 *
 * The text is cut into its top-level blocks. Each block remembers the exact lines it came from and
 * the blank lines after it. Going back, a block that is still the one that was read is written with
 * its own lines, byte for byte; only a block somebody edited is written afresh (`serialize.ts`).
 * So opening a text and typing one word changes one paragraph of the file, nothing else.
 *
 * What the editor has no model for stays a raw block: footnote and link definitions, and any block
 * that would not read back as itself when written afresh. It is shown, it can be moved and deleted,
 * and its text is edited in Markdown mode.
 */
import type { Node } from 'prosemirror-model';
import { parseBlocks } from './convert';
import { schema } from './schema';
import { isBlank, markerOf, same, writeBlock } from './serialize';

const n = schema.nodes;

interface Origin {
	node: Node;
	/** The block's own lines, without the line end of the last one. */
	source: string;
	/** What stands between this block and the next: at least a line end, mostly a blank line too. */
	gap: string;
	index: number;
	/** False for a block that swallows what follows it (a code block that is never closed). */
	closed: boolean;
}

/** What a text looked like when it was read. */
export interface Source {
	text: string;
	doc: Node;
	origins: Origin[];
	byNode: WeakMap<Node, Origin>;
	byShape: Map<string, Origin[]>;
	/** Blank lines before the first block. */
	head: string;
	eol: string;
	/** How many blocks the editor only shows (raw blocks). */
	raw: number;
}

const shape = (node: Node) => `${node.type.name}|${node.nodeSize}|${node.textContent.slice(0, 24)}`;

const blank = (line: string) => line.trim() === '';

export function parseDocument(text: string): Source {
	// Lines with their ends, the way markdown-it counts them.
	const lines = text.match(/[^\r\n]*(?:\r\n?|\n)|[^\r\n]+/g) ?? [];
	const eol = /\r\n/.test(text) ? '\r\n' : '\n';
	const parsed = parseBlocks(text);

	// Lines no block claims and that are not blank: link definitions. They stay as they are.
	const ranges: { node: Node | null; start: number; end: number }[] = [];
	let at = 0;
	const fill = (to: number) => {
		while (at < to) {
			if (blank(lines[at] ?? '')) {
				at++;
				continue;
			}
			let end = at + 1;
			for (let i = at + 1; i < to; i++) if (!blank(lines[i])) end = i + 1;
			ranges.push({ node: null, start: at, end });
			at = end;
		}
	};
	for (const block of parsed.blocks) {
		fill(block.start);
		let end = Math.min(block.end, lines.length);
		while (end > block.start + 1 && blank(lines[end - 1])) end--;
		ranges.push({ node: block.node, start: block.start, end });
		at = Math.max(at, block.end);
	}
	fill(lines.length);

	const origins: Origin[] = [];
	let raw = 0;
	ranges.forEach((range, index) => {
		const whole = lines.slice(range.start, range.end).join('');
		const source = whole.replace(/(?:\r\n?|\n)$/, '');
		const next = ranges[index + 1]?.start ?? lines.length;
		const gap = whole.slice(source.length) + lines.slice(range.end, next).join('');
		let node = range.node;
		// Written afresh, the block must read back as itself; otherwise it is kept as it stands.
		if (node && !writeBlock(node).ok) node = null;
		let closed = true;
		if (node) {
			let fenced = node.type === n.code_block;
			if (!fenced) node.descendants((child) => void (fenced ||= child.type === n.code_block));
			if (fenced) {
				const again = parseBlocks(`${source}\n\nx`, parsed.references).blocks;
				closed = again.length === 2 && !!again[0].node && same(again[0].node, node);
			}
		} else {
			raw++;
			node = n.raw_block.create({ source });
		}
		origins.push({ node, source, gap, index, closed });
	});

	const byNode = new WeakMap<Node, Origin>();
	const byShape = new Map<string, Origin[]>();
	for (const origin of origins) {
		byNode.set(origin.node, origin);
		const key = shape(origin.node);
		byShape.set(key, [...(byShape.get(key) ?? []), origin]);
	}
	const doc = n.doc.create(
		null,
		origins.length ? origins.map((o) => o.node) : [n.paragraph.create()]
	);
	const head = lines.slice(0, ranges[0]?.start ?? lines.length).join('');
	return { text, doc, origins, byNode, byShape, head, eol, raw };
}

/** The block of the original text that this node is: the very node, or one that equals it. */
function originOf(node: Node, source: Source, after: number): Origin | null {
	const exact = source.byNode.get(node);
	if (exact) return exact;
	const alike = source.byShape.get(shape(node))?.filter((o) => o.node.eq(node));
	if (!alike?.length) return null;
	return alike.find((o) => o.index === after + 1) ?? alike[0];
}

/** The document as markdown: original lines for what is unchanged, fresh ones for the rest. */
export function serializeDocument(
	doc: Node,
	source: Source,
	/** For tests: blocks to write afresh although nothing changed in them. */
	rewrite?: (node: Node) => boolean
): string {
	const blocks: Node[] = [];
	doc.forEach((child) => {
		if (!isBlank(child)) blocks.push(child);
	});
	// Nothing in it: empty, or the blank lines it was.
	if (!blocks.length) return source.origins.length ? '' : source.text;
	const local = (text: string) => (source.eol === '\n' ? text : text.replace(/\n/g, source.eol));

	let out = '';
	/** The block before: which original it was written from (if any), and its list sign. */
	let before: { origin: Origin | null; type: unknown; marker: string | null } | null = null;
	blocks.forEach((node, i) => {
		const isList = node.type === n.bullet_list || node.type === n.ordered_list;
		const last = i === blocks.length - 1;
		let origin = originOf(node, source, before?.origin?.index ?? -2);
		const follows = !!origin && !!before?.origin && before.origin.index === origin.index - 1;
		if (origin && !follows) {
			// Out of its old place, an indented block could slip into a list above it.
			if (i > 0 && /^[ \t]/.test(origin.source)) origin = null;
			// Next to a list with the same sign, it would grow into that list.
			else if (isList && before?.type === node.type && before.marker === markerOf(origin.source))
				origin = null;
		}
		if (origin && !origin.closed && !last) origin = null;
		if (origin && rewrite?.(node)) origin = null;

		let text: string;
		if (origin) text = origin.source;
		else {
			const avoid = isList && before?.type === node.type ? before.marker : null;
			text = local(writeBlock(node, avoid).text);
		}
		if (i === 0) out += origin?.index === 0 ? source.head : '';
		else out += follows && origin ? before!.origin!.gap : source.eol + source.eol;
		out += text;
		before = { origin, type: node.type, marker: isList ? markerOf(text) : null };
	});

	// The end of the text as it was: with or without a last line end.
	const lastOrigin = source.origins.at(-1);
	const tail = lastOrigin?.gap ?? '';
	const kept = (before as { origin: Origin | null } | null)?.origin === lastOrigin && !!lastOrigin;
	return out + (kept ? tail : tail ? source.eol : '');
}

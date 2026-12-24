/**
 * Markdown to the editor's document, with the same parser and the same settings as the renderer
 * (`createParser`), so both read a text the same way. Every top-level block comes with the lines
 * of the source it was read from; `document.ts` uses them to give unchanged blocks back verbatim.
 */
import type { MarkdownIt, StateBlock, StateInline, Token } from 'markdown-it';
import { Mark, type Node } from 'prosemirror-model';
import { createParser, TASK_BOX } from '../render';
import { schema, TAG_MARKS, type Align } from './schema';

const FOOTNOTE_DEF = /^\[\^[^\]\s]+\]:/;

/** `[^1]: text`, with the indented lines that belong to it. The editor keeps it as it is. */
function footnoteDefinition(state: StateBlock, start: number, end: number, silent: boolean) {
	const line = (n: number) => state.src.slice(state.bMarks[n] + state.tShift[n], state.eMarks[n]);
	if (state.sCount[start] - state.blkIndent >= 4 || !FOOTNOTE_DEF.test(line(start))) return false;
	if (silent) return true;
	let next = start + 1;
	for (; next < end; next++) {
		if (state.sCount[next] < state.blkIndent) break;
		if (!state.isEmpty(next)) continue;
		// A blank line ends it, unless an indented line goes on with it.
		let after = next;
		while (after < end && state.isEmpty(after)) after++;
		if (after >= end || state.sCount[after] - state.blkIndent < 4) break;
		next = after;
	}
	const token = state.push('bee_raw', '', 0);
	token.map = [start, next];
	state.line = next;
	return true;
}

/** `[^1]` and `^[a note in the text]`: kept as written. */
function footnoteMark(state: StateInline, silent: boolean) {
	const { src, pos } = state;
	let end = -1;
	if (src.charCodeAt(pos) === 0x5b /* [ */ && src.charCodeAt(pos + 1) === 0x5e /* ^ */) {
		const m = /^\[\^[^\]\s]+\]/.exec(src.slice(pos, pos + 200));
		if (m) end = pos + m[0].length;
	} else if (src.charCodeAt(pos) === 0x5e && src.charCodeAt(pos + 1) === 0x5b) {
		const close = state.md.helpers.parseLinkLabel(state, pos + 1);
		if (close >= 0) end = close + 1;
	}
	if (end < 0 || end > state.posMax) return false;
	if (!silent) state.push('bee_raw_inline', '', 0).content = src.slice(pos, end);
	state.pos = end;
	return true;
}

let md: MarkdownIt | undefined;

export function parser(): MarkdownIt {
	if (md) return md;
	md = createParser();
	md.block.ruler.before('reference', 'bee_footnote_def', footnoteDefinition, {
		alt: ['paragraph', 'reference']
	});
	md.inline.ruler.before('link', 'bee_footnote_mark', footnoteMark);
	return md;
}

/** Thrown for anything the document model has no place for; the block then stays raw. */
class Unsupported extends Error {}

const n = schema.nodes;
const m = schema.marks;

/** The tags like `<kbd>` that have a partner in the same text; the others stay as written. */
function pairedTags(tokens: readonly Token[]): Set<Token> {
	const paired = new Set<Token>();
	const open: Token[] = [];
	for (const token of tokens) {
		if (token.type !== 'safe_html') continue;
		const tag = /^<(\/?)(\w+)/.exec(token.content)!;
		if (tag[2] === 'br') continue;
		if (!tag[1]) open.push(token);
		else {
			const at = open.findLastIndex((o) => o.content === `<${tag[2]}>`);
			if (at < 0) continue;
			paired.add(open[at]).add(token);
			open.length = at;
		}
	}
	return paired;
}

function inline(tokens: readonly Token[], startMarks: readonly Mark[] = []): Node[] {
	const out: Node[] = [];
	let marks = startMarks;
	const paired = pairedTags(tokens);
	const add = (type: string) => (marks = schema.mark(type).addToSet(marks));
	const drop = (type: string) => (marks = m[type].removeFromSet(marks));
	const text = (s: string) => s && out.push(schema.text(s, marks));
	const raw = (source: string) => out.push(n.raw_inline.create({ source }, null, marks));

	for (const token of tokens) {
		switch (token.type) {
			case 'text':
			case 'text_special':
				text(token.content);
				break;
			case 'softbreak':
			case 'hardbreak':
				out.push(n.hard_break.create({ kind: token.type === 'softbreak' ? 'soft' : 'hard' }));
				break;
			case 'code_inline':
				out.push(schema.text(token.content, m.code.create().addToSet(marks)));
				break;
			case 'strong_open':
				add('strong');
				break;
			case 'strong_close':
				drop('strong');
				break;
			case 'em_open':
				add('em');
				break;
			case 'em_close':
				drop('em');
				break;
			case 's_open':
				add('strike');
				break;
			case 's_close':
				drop('strike');
				break;
			case 'link_open':
				marks = m.link
					.create({ href: token.attrGet('href') ?? '', title: token.attrGet('title') || null })
					.addToSet(marks);
				break;
			case 'link_close':
				drop('link');
				break;
			case 'image':
				out.push(
					n.image.create(
						{
							src: token.attrGet('src') ?? '',
							alt: token.content,
							title: token.attrGet('title') || null
						},
						null,
						marks
					)
				);
				break;
			case 'safe_html': {
				const tag = /^<(\/?)(\w+)/.exec(token.content)!;
				const name = tag[2];
				if (name === 'br') out.push(n.hard_break.create({ kind: 'html' }));
				else if (!paired.has(token)) raw(token.content);
				else if (tag[1]) drop(TAG_MARKS[name]);
				else add(TAG_MARKS[name]);
				break;
			}
			case 'bee_raw_inline':
				raw(token.content);
				break;
			default:
				throw new Unsupported(token.type);
		}
	}
	return out;
}

/** Take the `[ ] ` off the start of a list item's text: `null` when it is no checklist item. */
function takeBox(token: Token): boolean | null {
	const first = token.children?.[0];
	const box = first?.type === 'text' ? TASK_BOX.exec(token.content) : null;
	if (!first || !box || !/^\[[ xX]\]/.test(first.content)) return null;
	first.content = first.content.slice(3).trimStart();
	// "[ ]" and a line break: the break belongs to the box as well.
	if (!first.content && token.children![1]?.type === 'softbreak') token.children!.splice(1, 1);
	return box[1] !== ' ';
}

function alignOf(token: Token): Align {
	const style = String(token.attrGet('style') ?? '');
	return (/text-align:\s*(left|center|right)/.exec(style)?.[1] as Align | undefined) ?? null;
}

interface Cursor {
	tokens: readonly Token[];
	i: number;
}

/** Read blocks until the token that closes the container. */
function blocks(c: Cursor, until: string | null): Node[] {
	const out: Node[] = [];
	while (c.i < c.tokens.length) {
		const token = c.tokens[c.i];
		if (token.type === until) {
			c.i++;
			return out;
		}
		out.push(block(c));
	}
	if (until) throw new Unsupported(`missing ${until}`);
	return out;
}

function block(c: Cursor): Node {
	const token = c.tokens[c.i++];
	switch (token.type) {
		case 'paragraph_open': {
			const content = inline(c.tokens[c.i++].children ?? []);
			c.i++;
			return n.paragraph.create(null, content);
		}
		case 'heading_open': {
			const content = inline(c.tokens[c.i++].children ?? []);
			c.i++;
			return n.heading.create({ level: Number(token.tag.slice(1)) }, content);
		}
		case 'blockquote_open': {
			const content = blocks(c, 'blockquote_close');
			return n.blockquote.create(null, content.length ? content : [n.paragraph.create()]);
		}
		case 'fence':
		case 'code_block': {
			const lang =
				token.type === 'fence' ? token.info.trim().split(/\s+/)[0].toLowerCase().slice(0, 30) : '';
			// More than one word after the fence would be lost.
			if (token.type === 'fence' && token.info.trim() !== lang) throw new Unsupported('info');
			const text = token.content.replace(/\n$/, '');
			return n.code_block.create({ lang }, text ? schema.text(text) : null);
		}
		case 'hr':
			return n.horizontal_rule.create();
		case 'bullet_list_open':
		case 'ordered_list_open': {
			const ordered = token.type === 'ordered_list_open';
			const close = ordered ? 'ordered_list_close' : 'bullet_list_close';
			const items: Node[] = [];
			let tight = true;
			let seen = false;
			while (c.tokens[c.i].type !== close) {
				if (c.tokens[c.i++].type !== 'list_item_open') throw new Unsupported('list');
				const first = c.tokens[c.i];
				let checked: boolean | null = null;
				if (first.type === 'paragraph_open') {
					if (!seen) tight = first.hidden;
					seen = true;
					checked = takeBox(c.tokens[c.i + 1]);
				}
				const content = blocks(c, 'list_item_close');
				if (content[0]?.type !== n.paragraph) content.unshift(n.paragraph.create());
				items.push(n.list_item.create({ checked }, content));
			}
			c.i++;
			if (!items.length) throw new Unsupported('empty list');
			return ordered
				? n.ordered_list.create({ start: Number(token.attrGet('start') ?? 1), tight }, items)
				: n.bullet_list.create({ tight }, items);
		}
		case 'table_open': {
			const rows: Node[] = [];
			let cellsOfRow: Node[] = [];
			for (; c.tokens[c.i].type !== 'table_close'; c.i++) {
				const t = c.tokens[c.i];
				if (t.type === 'tr_open') cellsOfRow = [];
				else if (t.type === 'tr_close') rows.push(n.table_row.create(null, cellsOfRow));
				else if (t.type === 'th_open' || t.type === 'td_open') {
					const type = t.type === 'th_open' ? n.table_header : n.table_cell;
					const content = inline(c.tokens[++c.i].children ?? []);
					cellsOfRow.push(type.create({ align: alignOf(t) }, content));
					c.i++;
				}
			}
			c.i++;
			return n.table.create(null, rows);
		}
		default:
			throw new Unsupported(token.type);
	}
}

/** A block of the text with the lines it was read from: `[start, end)`, counted from 0. */
export interface ParsedBlock {
	/** `null`: the editor has no model for this block; it stays raw. */
	node: Node | null;
	start: number;
	end: number;
}

/**
 * The top-level blocks of a text, and the link definitions (`[name]: address`) it makes.
 * Pass `references` to read a part of a text the way it reads inside the whole.
 */
export function parseBlocks(
	source: string,
	references?: object
): { blocks: ParsedBlock[]; references: object | undefined } {
	const env: { references?: Record<string, never> } = references
		? { references: { ...references } as Record<string, never> }
		: {};
	const tokens = parser().parse(source, env);
	const out: ParsedBlock[] = [];
	const c: Cursor = { tokens, i: 0 };
	while (c.i < tokens.length) {
		const open = tokens[c.i];
		const [start, end] = open.map ?? [0, 0];
		// Where this block ends in the token list, whether or not it can be read.
		let last = c.i;
		if (open.nesting === 1) {
			for (let depth = 0; last < tokens.length; last++) {
				depth += tokens[last].nesting;
				if (depth === 0) break;
			}
		}
		let node: Node | null;
		try {
			node = block(c);
			node.check();
		} catch {
			node = null;
		}
		c.i = last + 1;
		out.push({ node, start, end });
	}
	const found = env.references && Object.keys(env.references).length ? env.references : undefined;
	return { blocks: out, references: found };
}

/** A line of markdown as inline content: what an upload returns, what somebody pastes. */
export function parseInline(source: string): Node[] {
	const blocksOf = parseBlocks(source).blocks;
	if (blocksOf.length !== 1 || blocksOf[0].node?.type !== n.paragraph) return [schema.text(source)];
	const content: Node[] = [];
	blocksOf[0].node.forEach((child) => content.push(child));
	return content;
}

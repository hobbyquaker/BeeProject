/**
 * The editor's document back to markdown, one block at a time.
 *
 * Writing markdown that reads back as the same thing is full of corner cases (a `*` that opens
 * emphasis, a line that starts like a list, a bare address). Instead of trusting a set of rules,
 * every block is **read back**: it is written in a plain style first and parsed again; only if the
 * result is not the same block, the next, more defensive style is tried. `ok` says whether one of
 * them made it.
 */
import type { Mark, Node } from 'prosemirror-model';
import { parseBlocks, parser } from './convert';
import { MARK_TAGS, schema, type Align, type BreakKind } from './schema';

const n = schema.nodes;
const m = schema.marks;

/** One way of writing: how much is escaped, the sign for italics, whether addresses stand bare. */
interface Style {
	escape: 0 | 1;
	em: '*' | '_';
	bare: boolean;
}
const STYLES: Style[] = [
	{ escape: 0, em: '*', bare: true },
	{ escape: 0, em: '_', bare: true },
	{ escape: 0, em: '*', bare: false },
	{ escape: 0, em: '_', bare: false },
	{ escape: 1, em: '*', bare: false },
	{ escape: 1, em: '_', bare: false }
];

// ---- Inline content, tidied ------------------------------------------------------------------

type Seg =
	| { kind: 'text'; text: string; marks: readonly Mark[] }
	| { kind: 'atom'; node: Node; marks: readonly Mark[] }
	| { kind: 'break'; how: BreakKind };

const HUGGING = new Set(['strong', 'em', 'strike']);
const has = (marks: readonly Mark[], type: string) => marks.some((x) => x.type.name === type);
const sameMarks = (a: readonly Mark[], b: readonly Mark[]) =>
	a.length === b.length && a.every((x, i) => x.eq(b[i]));

/** Bare addresses are links on the page; treat them as links here too. */
function linkify(seg: Seg & { kind: 'text' }): Seg[] {
	const md = parser();
	if (has(seg.marks, 'link') || has(seg.marks, 'code') || !md.linkify.test(seg.text)) return [seg];
	const out: Seg[] = [];
	let pos = 0;
	for (const match of md.linkify.match(seg.text) ?? []) {
		const href = md.normalizeLink(match.url);
		if (!md.validateLink(href)) continue;
		if (match.index > pos)
			out.push({ kind: 'text', text: seg.text.slice(pos, match.index), marks: seg.marks });
		out.push({
			kind: 'text',
			text: seg.text.slice(match.index, match.lastIndex),
			marks: m.link.create({ href }).addToSet(seg.marks)
		});
		pos = match.lastIndex;
	}
	if (pos < seg.text.length)
		out.push({ kind: 'text', text: seg.text.slice(pos), marks: seg.marks });
	return out;
}

/**
 * The content of a text block the way markdown can say it: no spaces at the ends of a line, no
 * empty first or last line, bold and italics that hug their words, bare addresses as links.
 */
function tidy(parent: Node): Seg[] {
	// Lines, split at the breaks.
	const lines: { segs: Seg[]; end: BreakKind | null }[] = [{ segs: [], end: null }];
	parent.forEach((child) => {
		const line = lines.at(-1)!;
		if (child.type === n.hard_break) {
			line.end = child.attrs.kind as BreakKind;
			lines.push({ segs: [], end: null });
		} else if (child.isText) {
			line.segs.push(...linkify({ kind: 'text', text: child.text!, marks: child.marks }));
		} else line.segs.push({ kind: 'atom', node: child, marks: child.marks });
	});

	const out: Seg[] = [];
	let pending: BreakKind | null = null;
	for (const line of lines) {
		// Split the white space off the ends of every piece of text.
		const parts: (Seg & { space?: boolean })[] = [];
		for (const seg of line.segs) {
			if (seg.kind !== 'text' || has(seg.marks, 'code')) {
				parts.push(seg);
				continue;
			}
			const [, lead, core, trail] = /^(\s*)([\s\S]*?)(\s*)$/.exec(seg.text)!;
			if (lead) parts.push({ kind: 'text', text: lead, marks: seg.marks, space: true });
			if (core) parts.push({ kind: 'text', text: core, marks: seg.marks });
			if (trail) parts.push({ kind: 'text', text: trail, marks: seg.marks, space: true });
		}
		while (parts[0]?.space) parts.shift();
		while (parts.at(-1)?.space) parts.pop();
		// White space is bold only between two bold words.
		for (let i = 0; i < parts.length; i++) {
			const part = parts[i];
			if (!part.space || part.kind !== 'text') continue;
			let before = i - 1;
			while (parts[before]?.space) before--;
			let after = i + 1;
			while (parts[after]?.space) after++;
			const around = [parts[before], parts[after]] as (Seg & { kind: 'text' })[];
			part.marks = part.marks.filter(
				(mark) => !HUGGING.has(mark.type.name) || around.every((x) => has(x.marks, mark.type.name))
			);
		}
		const segs: Seg[] = [];
		for (const part of parts) {
			const last = segs.at(-1);
			if (
				part.kind === 'text' &&
				last?.kind === 'text' &&
				sameMarks(last.marks, part.marks) &&
				!has(part.marks, 'code')
			)
				last.text += part.text;
			else
				segs.push(
					part.kind === 'text' ? { kind: 'text', text: part.text, marks: part.marks } : part
				);
		}
		if (!segs.length && (!out.length || line.end === null)) {
			// An empty first or last line: gone. The break before an empty last line too.
			if (line.end === null) pending = null;
			continue;
		}
		if (pending) out.push({ kind: 'break', how: pending });
		out.push(...segs);
		// A line without text can only be ended by a hard break.
		pending = line.end && !segs.length && line.end === 'soft' ? 'hard' : line.end;
	}
	while (out.at(-1)?.kind === 'break') out.pop();
	return out;
}

/** True for a text block that markdown cannot keep: nothing in it but spaces and breaks. */
export function isBlank(node: Node): boolean {
	return node.type === n.paragraph && tidy(node).length === 0;
}

// ---- What a block is, apart from how it is written ---------------------------------------------

const markSig = (marks: readonly Mark[]) =>
	marks
		.map((x) =>
			x.type === m.link
				? `link(${x.attrs.href as string}|${(x.attrs.title as string) ?? ''})`
				: x.type.name
		)
		.sort()
		.join(',');

function inlineSig(node: Node): unknown[] {
	return tidy(node).map((seg) => {
		if (seg.kind === 'break') return 'br';
		if (seg.kind === 'text') return [seg.text, markSig(seg.marks)];
		const a = seg.node.attrs;
		return seg.node.type === n.image
			? ['img', a.src, a.alt, a.title ?? '', markSig(seg.marks)]
			: ['raw', a.source, markSig(seg.marks)];
	});
}

/** A list can only be written without blank lines when no item has two paragraphs or a table. */
function isTight(list: Node): boolean {
	if (!list.attrs.tight) return false;
	let tight = true;
	list.forEach((item) => {
		const kids = solid(item, true);
		kids.forEach((kid, i) => {
			if (i > 0 && ![n.bullet_list, n.ordered_list, n.blockquote, n.code_block].includes(kid.type))
				tight = false;
		});
	});
	return tight;
}

/** The children that are written: empty paragraphs are not, except as the first one of an item. */
function solid(node: Node, keepFirst = false): Node[] {
	const out: Node[] = [];
	node.forEach((child, _o, i) => {
		if ((keepFirst && i === 0) || !isBlank(child)) out.push(child);
	});
	return out;
}

const aligns = (table: Node): Align[] => {
	const out: Align[] = [];
	table.firstChild?.forEach((cell) => out.push(cell.attrs.align as Align));
	return out;
};

function sig(node: Node): unknown {
	const name = node.type.name;
	switch (node.type) {
		case n.paragraph:
			return [name, inlineSig(node)];
		case n.heading:
			return [name, node.attrs.level, inlineSig(node)];
		case n.code_block:
			return [name, node.attrs.lang, node.textContent];
		case n.horizontal_rule:
			return [name];
		case n.raw_block:
			return [name, node.attrs.source];
		case n.bullet_list:
		case n.ordered_list:
			return [
				name,
				node.type === n.ordered_list ? node.attrs.start : 0,
				isTight(node),
				solid(node).map((item) => [item.attrs.checked, solid(item, true).map(sig)])
			];
		case n.table: {
			const rows: unknown[] = [];
			const width = node.firstChild?.childCount ?? 0;
			node.forEach((row) => {
				const cells: unknown[] = [];
				row.forEach((cell) => cells.push(inlineSig(cell)));
				while (cells.length < width) cells.push([]);
				rows.push(cells.slice(0, width));
			});
			return [name, aligns(node), rows];
		}
		default:
			return [name, solid(node).map(sig)];
	}
}

/** Whether two blocks say the same, whatever spaces and empty paragraphs they carry. */
export function same(a: Node, b: Node): boolean {
	return JSON.stringify(sig(a)) === JSON.stringify(sig(b));
}

// ---- Writing ---------------------------------------------------------------------------------

interface Context {
	style: Style;
	/** Inside a table cell: no line ends, no pipes. */
	cell?: boolean;
	/** Inside a heading: one line. */
	heading?: boolean;
}

const PUNCT = /[!-/:-@[-`{-~]/;
const WORD = /[\p{L}\p{N}]/u;

/** Text as markdown that reads as this text again. `before` and `after`: the characters around. */
function escapeText(text: string, ctx: Context): string {
	if (ctx.style.escape === 1) {
		return text.replace(/[!-/:-@[-`{-~]/g, '\\$&');
	}
	let out = '';
	for (let i = 0; i < text.length; i++) {
		const c = text[i];
		const prev = text[i - 1] ?? '';
		const next = text[i + 1] ?? '';
		let esc = false;
		if (c === '\\') esc = !next || PUNCT.test(next);
		else if (c === '`' || c === '[') esc = true;
		else if (c === '*') esc = !(/\s/.test(prev) && /\s/.test(next));
		else if (c === '_')
			esc = !((WORD.test(prev) && WORD.test(next)) || (/\s/.test(prev) && /\s/.test(next)));
		else if (c === '~') esc = prev === '~' || next === '~';
		else if (c === '&')
			esc = /^&(?:#\d{1,7}|#x[0-9a-f]{1,6}|[a-z][a-z0-9]{1,31});/i.test(text.slice(i));
		else if (c === '|') esc = !!ctx.cell;
		out += esc ? '\\' + c : c;
	}
	return out;
}

/** The start of a line must not read as a heading, a quote or a list. */
function escapeLineStart(text: string): string {
	return text
		.replace(/^(#{1,6})(?=\s|$)/, '\\$1')
		.replace(/^>/, '\\>')
		.replace(/^([-+*])(?=\s|$)/, '\\$1')
		.replace(/^(\d{1,9})([.)])(?=\s|$)/, '$1\\$2');
}

function codeSpan(text: string, ctx: Context): string {
	let longest = 0;
	for (const run of text.match(/`+/g) ?? []) longest = Math.max(longest, run.length);
	const fence = '`'.repeat(longest + 1);
	const pad =
		text.startsWith('`') || text.endsWith('`') || (/^ .* $/.test(text) && text.trim()) ? ' ' : '';
	const body = ctx.cell ? text.replace(/\|/g, '\\|') : text;
	return fence + pad + body + pad + fence;
}

function destination(url: string): string {
	let depth = 0;
	let plain = url !== '' && !/[\s<>\\]/.test(url);
	for (const c of url) {
		if (c === '(') depth++;
		if (c === ')' && --depth < 0) plain = false;
	}
	if (plain && depth === 0) return url;
	return url === '' ? '' : `<${url.replace(/[<>\\]/g, '\\$&')}>`;
}

const titled = (title: unknown) =>
	typeof title === 'string' && title ? ` "${title.replace(/["\\]/g, '\\$&')}"` : '';

/** How a link whose text is its own address can be written without brackets. */
function shortLink(text: string, href: string, style: Style): string | null {
	const md = parser();
	if (style.escape === 1) return null;
	if (style.bare) {
		const found = md.linkify.test(text) ? md.linkify.match(text) : null;
		return found?.length === 1 &&
			found[0].index === 0 &&
			found[0].lastIndex === text.length &&
			md.normalizeLink(found[0].url) === href
			? text
			: null;
	}
	if (/^[a-z][a-z0-9+.-]{1,31}:[^\s<>]*$/i.test(href) && md.normalizeLinkText(href) === text)
		return `<${href}>`;
	return null;
}

function inlineText(parent: Node, ctx: Context): string {
	const segs = tidy(parent);
	const open: { mark: Mark; close: string }[] = [];
	let out = '';
	/** Nothing but plain text so far on this line. */
	let lineStart = true;

	const closeTo = (keep: number) => {
		while (open.length > keep) out += open.pop()!.close;
	};
	for (let i = 0; i < segs.length; i++) {
		const seg = segs[i];
		if (seg.kind === 'break') {
			// Bold that ends at the end of a line is closed there, not at the start of the next one.
			const next = segs
				.slice(i + 1)
				.find((x): x is Exclude<Seg, { kind: 'break' }> => x.kind !== 'break');
			let keep = 0;
			// A link ends with its line too: two links to one address must not grow into one.
			if (next)
				while (
					keep < open.length &&
					open[keep].mark.type !== m.link &&
					next.marks.some((x) => x.eq(open[keep].mark))
				)
					keep++;
			closeTo(keep);
			if (ctx.heading) out += ' ';
			else if (ctx.cell || seg.how === 'html') out += '<br>';
			else {
				out += seg.how === 'hard' ? '\\\n' : '\n';
				lineStart = true;
			}
			continue;
		}
		const marks = seg.marks.filter((x) => x.type !== m.code);
		let keep = 0;
		while (keep < open.length && marks.some((x) => x.eq(open[keep].mark))) keep++;
		closeTo(keep);
		let written = false;
		for (const mark of marks) {
			if (open.some((o) => o.mark.eq(mark))) continue;
			lineStart = false;
			if (mark.type === m.link) {
				const { href, title } = mark.attrs as { href: string; title: string | null };
				const next = segs[i + 1];
				const alone =
					seg.kind === 'text' &&
					!title &&
					marks.every((x) => x === mark || open.some((o) => o.mark.eq(x))) &&
					!has(seg.marks, 'code') &&
					!(next && next.kind !== 'break' && next.marks.some((x) => x.eq(mark)));
				const short = alone ? shortLink(seg.text, href, ctx.style) : null;
				if (short !== null) {
					out += short;
					written = true;
					lineStart = false;
					open.push({ mark, close: '' });
				} else {
					out += '[';
					open.push({ mark, close: `](${destination(href)}${titled(title)})` });
				}
			} else if (mark.type === m.strong || mark.type === m.em || mark.type === m.strike) {
				const sign = mark.type === m.strong ? '**' : mark.type === m.em ? ctx.style.em : '~~';
				open.push({ mark, close: sign });
				out += sign;
			} else {
				const tag = MARK_TAGS[mark.type.name];
				open.push({ mark, close: `</${tag}>` });
				out += `<${tag}>`;
			}
		}
		if (written) continue;
		if (seg.kind === 'atom') {
			const a = seg.node.attrs;
			out +=
				seg.node.type === n.image
					? `![${a.alt as string}](${destination(a.src as string)}${titled(a.title)})`
					: (a.source as string);
			lineStart = false;
		} else if (has(seg.marks, 'code')) {
			out += codeSpan(seg.text, ctx);
			lineStart = false;
		} else {
			let text = escapeText(seg.text, ctx);
			if (lineStart && !ctx.cell && !ctx.heading && ctx.style.escape === 0)
				text = escapeLineStart(text);
			out += text;
			lineStart = false;
		}
	}
	closeTo(0);
	if (ctx.heading) return out.replace(/(^|\s)(#+)$/, '$1\\$2');
	if (ctx.cell) return out;
	// A line of only dashes or equal signs would make a heading of the line above, or a rule.
	return out
		.split('\n')
		.map((line) =>
			/^ {0,3}(?:=+|-+)[ \t]*$/.test(line) || /^ {0,3}([-_*])(?:[ \t]*\1){2,}[ \t]*$/.test(line)
				? '\\' + line.trimStart()
				: line
		)
		.join('\n');
}

const indent = (text: string, first: string, rest: string) =>
	text
		.split('\n')
		.map((line, i) => (i === 0 ? first + line : line ? rest + line : rest.trimEnd()))
		.join('\n');

/** The sign of a list: `-` or `*` for bullets, `.` or `)` after a number. */
function markerOf(text: string): string | null {
	return /^ {0,3}(?:([-*+])|\d{1,9}([.)]))(?:\s|$)/.exec(text)?.slice(1).find(Boolean) ?? null;
}

/**
 * Blocks one after another. Two lists in a row would grow into one, so the second one takes the
 * other sign.
 */
function join(blocks: readonly Node[], separator: string, style: Style): string {
	const out: string[] = [];
	let before: { type: unknown; marker: string | null } | null = null;
	for (const block of blocks) {
		const isList = block.type === n.bullet_list || block.type === n.ordered_list;
		const avoid = isList && before?.type === block.type ? before.marker : null;
		const text = blockText(block, style, avoid);
		before = isList ? { type: block.type, marker: markerOf(text) } : null;
		out.push(text);
	}
	return out.join(separator);
}

function blockText(node: Node, style: Style, avoid: string | null = null): string {
	const ctx: Context = { style };
	switch (node.type) {
		case n.paragraph:
			return inlineText(node, ctx);
		case n.heading: {
			const text = inlineText(node, { style, heading: true });
			return '#'.repeat(node.attrs.level as number) + (text ? ' ' + text : '');
		}
		case n.blockquote: {
			const text = join(solid(node), '\n\n', style);
			return indent(text, '> ', '> ');
		}
		case n.code_block: {
			const text = node.textContent;
			let longest = 2;
			for (const run of text.match(/^ {0,3}`{3,}/gm) ?? [])
				longest = Math.max(longest, run.trim().length);
			const fence = '`'.repeat(longest + 1);
			return `${fence}${node.attrs.lang as string}\n${text}${text ? '\n' : ''}${fence}`;
		}
		case n.horizontal_rule:
			return '---';
		case n.raw_block:
			return node.attrs.source as string;
		case n.bullet_list:
		case n.ordered_list: {
			const ordered = node.type === n.ordered_list;
			const tight = isTight(node);
			const sign = ordered ? (avoid === '.' ? ')' : '.') : avoid === '-' ? '*' : '-';
			const items = solid(node).map((item, i) => {
				const marker = ordered ? `${(node.attrs.start as number) + i}${sign}` : sign;
				const kids = solid(item, true);
				const box = item.attrs.checked === null ? '' : item.attrs.checked ? '[x] ' : '[ ] ';
				const first = (box + inlineText(kids[0], ctx)).trimEnd();
				const more = join(kids.slice(1), tight ? '\n' : '\n\n', style);
				const body = more ? first + (tight ? '\n' : '\n\n') + more : first;
				const pad = ' '.repeat(marker.length + 1);
				return body ? indent(body, marker + ' ', pad) : marker;
			});
			return items.join(tight ? '\n' : '\n\n');
		}
		case n.table: {
			const cols = aligns(node);
			const rows: string[] = [];
			node.forEach((row) => {
				const cellTexts: string[] = [];
				row.forEach((cell) => cellTexts.push(inlineText(cell, { style, cell: true })));
				while (cellTexts.length < cols.length) cellTexts.push('');
				rows.push(`| ${cellTexts.slice(0, cols.length).join(' | ')} |`.replace(/ {2,}\|/g, ' |'));
			});
			const rule = cols.map((a) =>
				a === 'center' ? ':-:' : a === 'right' ? '--:' : a === 'left' ? ':--' : '---'
			);
			rows.splice(1, 0, `| ${rule.join(' | ')} |`);
			return rows.join('\n');
		}
		default:
			return join(solid(node), '\n\n', style);
	}
}

export interface Written {
	text: string;
	/** Read back and found to be the same block. */
	ok: boolean;
}

const cache = new WeakMap<Node, Written>();

/**
 * A top-level block as fresh markdown, without a line end. `avoid`: the list sign that the block
 * before uses.
 */
export function writeBlock(node: Node, avoid: string | null = null): Written {
	const cached = avoid ? undefined : cache.get(node);
	if (cached) return cached;
	let result: Written | null = null;
	if (node.type === n.raw_block) result = { text: node.attrs.source as string, ok: true };
	else if (isBlank(node)) result = { text: '', ok: true };
	else {
		let first: string | null = null;
		const tried = new Set<string>();
		for (const style of STYLES) {
			const text = blockText(node, style, avoid);
			first ??= text;
			if (tried.has(text)) continue;
			tried.add(text);
			const back = parseBlocks(text).blocks;
			if (back.length === 1 && back[0].node && same(back[0].node, node)) {
				result = { text, ok: true };
				break;
			}
		}
		// Nothing reads back the same: the plain style says it best.
		result ??= { text: first!, ok: false };
	}
	if (!avoid) cache.set(node, result);
	return result;
}

export { markerOf };

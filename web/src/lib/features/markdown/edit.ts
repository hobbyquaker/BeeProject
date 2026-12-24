/**
 * The editor's text operations as pure functions: they take the text and the selection and return
 * the one replacement to make, or `null` when there is nothing to do (the key keeps its meaning).
 */
export interface TextState {
	value: string;
	start: number;
	end: number;
}
export interface Edit {
	/** Replace this range … */
	from: number;
	to: number;
	/** … with this text, … */
	insert: string;
	/** … then select this range of the new text. */
	start: number;
	end: number;
}

export type LineKind = 'bullet' | 'ordered' | 'task' | 'quote' | 'heading';

export function applyEdit(value: string, e: Edit): TextState {
	return {
		value: value.slice(0, e.from) + e.insert + value.slice(e.to),
		start: e.start,
		end: e.end
	};
}

const lineStart = (value: string, pos: number) => value.lastIndexOf('\n', pos - 1) + 1;
const lineEnd = (value: string, pos: number) => {
	const i = value.indexOf('\n', pos);
	return i < 0 ? value.length : i;
};

/** Bold, italic, strikethrough, code: wrap the selection (or the word at the caret), or unwrap it. */
export function toggleWrap({ value, start, end }: TextState, mark: string): Edit {
	if (start === end) {
		const left = /[\p{L}\p{N}]*$/u.exec(value.slice(0, start))![0].length;
		const right = /^[\p{L}\p{N}]*/u.exec(value.slice(end))![0].length;
		// Only inside a word: right after one, the person is about to write the next thing.
		if (left && right) {
			const inner = toggleWrap({ value, start: start - left, end: end + right }, mark);
			const caret = inner.start + left;
			return { ...inner, start: caret, end: caret };
		}
	} else {
		// "**word **" is not bold: keep the spaces outside.
		const text = value.slice(start, end);
		const trimmed = text.trim();
		if (trimmed) {
			start += text.indexOf(trimmed);
			end = start + trimmed.length;
		}
	}
	const text = value.slice(start, end);
	const n = mark.length;
	if (value.slice(start - n, start) === mark && value.slice(end, end + n) === mark && start >= n) {
		return { from: start - n, to: end + n, insert: text, start: start - n, end: end - n };
	}
	if (text.length >= 2 * n && text.startsWith(mark) && text.endsWith(mark)) {
		const inner = text.slice(n, text.length - n);
		return { from: start, to: end, insert: inner, start, end: start + inner.length };
	}
	return { from: start, to: end, insert: mark + text + mark, start: start + n, end: end + n };
}

/** Inline code, or a code block when the selection spans lines. */
export function toggleCode(s: TextState): Edit {
	const text = s.value.slice(s.start, s.end);
	if (!text.includes('\n')) return toggleWrap(s, '`');
	const before = s.start > 0 && s.value[s.start - 1] !== '\n' ? '\n' : '';
	const after = s.end < s.value.length && s.value[s.end] !== '\n' ? '\n' : '';
	const body = text.endsWith('\n') ? text : text + '\n';
	const at = s.start + before.length + 4;
	return {
		from: s.start,
		to: s.end,
		insert: `${before}\`\`\`\n${body}\`\`\`${after}`,
		start: at,
		end: at + body.length - 1
	};
}

const URL_ONLY = /^(https?:\/\/|www\.)\S+$/i;

export function isUrl(text: string): boolean {
	return URL_ONLY.test(text.trim());
}

/** A link around the selection. `url` is what was pasted over it, if anything. */
export function insertLink({ value, start, end }: TextState, url?: string): Edit {
	const text = value.slice(start, end);
	if (!url && isUrl(text)) {
		return { from: start, to: end, insert: `[](${text})`, start: start + 1, end: start + 1 };
	}
	const target = url?.trim() ?? 'https://';
	const insert = `[${text}](${target})`;
	const at = start + text.length + 3;
	if (url) {
		const caret = start + insert.length;
		return { from: start, to: end, insert, start: caret, end: caret };
	}
	// Without a text, write that first; otherwise the address is what is missing.
	return text
		? { from: start, to: end, insert, start: at, end: at + target.length }
		: { from: start, to: end, insert, start: start + 1, end: start + 1 };
}

const ITEM = /^(\s*)([-*+]|\d{1,9}[.)])( +)(\[[ xX]\] +)?/;
const PREFIX: Record<LineKind, RegExp> = {
	bullet: /^(\s*)[-*+] +(?!\[[ xX]\] )/,
	ordered: /^(\s*)\d{1,9}[.)] +/,
	task: /^(\s*)[-*+] +\[[ xX]\] +/,
	quote: /^(\s*)> ?/,
	heading: /^(\s*)#{1,6} +/
};

/** Turn the selected lines into a list, quote or heading, or back into plain text. */
export function toggleLines({ value, start, end }: TextState, kind: LineKind): Edit {
	const from = lineStart(value, start);
	// A selection that ends at the start of a line does not include that line.
	const last = end > start && value[end - 1] === '\n' ? end - 1 : end;
	const to = lineEnd(value, last);
	const lines = value.slice(from, to).split('\n');
	const filled = (l: string) => lines.length === 1 || l.trim() !== '';
	const strip = (l: string) => {
		const plain = l.replace(ITEM, '$1');
		return kind === 'heading' ? plain.replace(PREFIX.heading, '$1') : plain;
	};
	let n = 0;
	const add = (l: string) => {
		const [, indent, rest] = /^(\s*)(.*)$/s.exec(strip(l))!;
		if (kind === 'quote') return `> ${l}`;
		if (kind === 'heading') return `## ${rest}`;
		if (kind === 'ordered') return `${indent}${++n}. ${rest}`;
		return `${indent}${kind === 'task' ? '- [ ] ' : '- '}${rest}`;
	};
	const on = lines.filter(filled).every((l) => PREFIX[kind].test(l));
	const changed = lines.map((l) => {
		if (!filled(l)) return l;
		if (kind === 'heading' && on) {
			// ## → ### → plain
			return /^\s*## /.test(l) ? l.replace('## ', '### ') : l.replace(PREFIX.heading, '$1');
		}
		return on ? l.replace(PREFIX[kind], '$1') : add(l);
	});
	const insert = changed.join('\n');
	if (start === end) {
		const caret = Math.max(from, start + insert.length - (to - from));
		return { from, to, insert, start: caret, end: caret };
	}
	return { from, to, insert, start: from, end: from + insert.length };
}

/** Whether the position is inside a fenced code block. */
export function inCodeBlock(value: string, pos: number): boolean {
	let fence: string | null = null;
	for (const line of value.slice(0, lineStart(value, pos)).split('\n')) {
		const m = /^\s*(`{3,}|~{3,})/.exec(line);
		if (!m) continue;
		if (!fence) fence = m[1];
		else if (m[1][0] === fence[0] && m[1].length >= fence.length) fence = null;
	}
	return fence !== null;
}

/** Enter in a list or quote: continue it, or leave it when the item is empty. */
export function continueList(s: TextState): Edit | null {
	const { value, start, end } = s;
	const from = lineStart(value, start);
	const line = value.slice(from, lineEnd(value, start));
	const quote = /^(\s*(?:> ?)+)/.exec(line)?.[1] ?? '';
	const item = ITEM.exec(line.slice(quote.length));
	const prefix = quote + (item?.[0] ?? '');
	if (!prefix || start - from < prefix.length || inCodeBlock(value, start)) return null;
	if (start === end && !line.slice(prefix.length).trim()) {
		if (item?.[1] && !quote) return indentList(s, -1);
		// After a quote comes an empty line: right below it, the next text would still belong to it.
		const below = quote && !item && value.slice(lineStart(value, from - 1), from).trim();
		const keep = item ? quote : below ? '\n' : '';
		const caret = from + keep.length;
		return { from, to: from + line.length, insert: keep, start: caret, end: caret };
	}
	let next = quote;
	if (item) {
		const [, indent, marker, space, box] = item;
		const number = /^(\d+)([.)])$/.exec(marker);
		next += indent + (number ? Number(number[1]) + 1 + number[2] : marker) + space;
		if (box) next += '[ ] ';
	}
	const insert = '\n' + next;
	const caret = start + insert.length;
	return { from: start, to: end, insert, start: caret, end: caret };
}

/**
 * Tab and Shift+Tab in a list. An item can go one level below the item above it and no further;
 * then this returns `null` and Tab moves the focus as everywhere, so the keyboard is never trapped.
 */
export function indentList({ value, start, end }: TextState, dir: 1 | -1): Edit | null {
	const from = lineStart(value, start);
	const last = end > start && value[end - 1] === '\n' ? end - 1 : end;
	const to = lineEnd(value, last);
	const lines = value.slice(from, to).split('\n');
	const own = ITEM.exec(lines[0]);
	if (!own || inCodeBlock(value, start)) return null;
	const indent = own[1].length;

	const above = value.slice(0, from).split('\n').slice(0, -1).reverse();
	let target: number;
	/** The item above on the level this one moves to: a numbered list counts on from it. */
	let sibling: RegExpExecArray | null = null;
	if (dir > 0) {
		const parent = above.map((l) => ITEM.exec(l)).find((m) => m && m[1].length <= indent);
		if (!parent) return null;
		target = parent[1].length + parent[2].length + 1;
		if (target <= indent) return null;
	} else {
		if (!indent) return null;
		const parent = above.map((l) => ITEM.exec(l)).find((m) => m && m[1].length < indent);
		target = parent?.[1].length ?? 0;
		sibling = parent ?? null;
	}
	const delta = target - indent;
	const changed = lines.map((l) => {
		if (!l.trim()) return l;
		return delta > 0 ? ' '.repeat(delta) + l : l.slice(Math.min(-delta, /^\s*/.exec(l)![0].length));
	});
	if (/^\d/.test(own[2])) {
		const n = /^\d+/.exec(sibling?.[2] ?? '')?.[0];
		changed[0] = changed[0].replace(/\d+/, String(n ? Number(n) + 1 : 1));
	}
	const insert = changed.join('\n');
	if (start === end) {
		const caret = Math.max(from, start + insert.length - (to - from));
		return { from, to, insert, start: caret, end: caret };
	}
	return { from, to, insert, start: from, end: from + insert.length };
}

const IMAGE_LINE = /^\s*!?\[[^\]]*\]\([^)]*\)\s*$/;

/** Put blocks (images, files) on lines of their own at the position, one below the other. */
export function insertBlocks({ value, start, end }: TextState, blocks: readonly string[]): Edit {
	const from = lineStart(value, start);
	const before = value.slice(from, start);
	const after = value.slice(end, lineEnd(value, end));
	const item = ITEM.exec(value.slice(from, lineEnd(value, start)));
	const inItem = item && before.length >= item[0].length;
	const pad = inItem ? ' '.repeat(item[1].length + item[2].length + 1) : '';

	let lead = '';
	if (before.trim()) lead = inItem ? '\n' : IMAGE_LINE.test(before) ? '\n' : '\n\n';
	else if (from > 0) {
		const previous = value.slice(lineStart(value, from - 1), from - 1);
		if (previous.trim() && !IMAGE_LINE.test(previous)) lead = '\n';
	}
	const body = blocks.map((b, i) => (i || lead ? pad : '') + b).join('\n');
	const tail = after.trim() ? '\n\n' : after || value[end] === '\n' ? '' : '\n';
	const insert = lead + body + tail;
	const caret = start + insert.length;
	return { from: start, to: end, insert, start: caret, end: caret };
}

/** Where a position ends up after a replacement somewhere else in the text. */
export function mapPosition(pos: number, from: number, to: number, length: number): number {
	if (pos <= from) return pos;
	if (pos >= to) return pos + length - (to - from);
	return from + length;
}

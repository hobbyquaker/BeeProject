/**
 * The ProseMirror side of the WYSIWYG mode: commands, keys, typing shortcuts and decorations.
 * Nothing in here knows about Svelte; `Wysiwyg.svelte` puts a toolbar and the popups around it.
 */
import {
	baseKeymap,
	chainCommands,
	createParagraphNear,
	deleteSelection,
	exitCode,
	joinBackward,
	lift,
	liftEmptyBlock,
	newlineInCode,
	selectNodeBackward,
	setBlockType,
	splitBlock,
	toggleMark,
	wrapIn
} from 'prosemirror-commands';
import { dropCursor } from 'prosemirror-dropcursor';
import { gapCursor } from 'prosemirror-gapcursor';
import { history, redo, undo } from 'prosemirror-history';
import {
	InputRule,
	inputRules,
	textblockTypeInputRule,
	undoInputRule,
	wrappingInputRule
} from 'prosemirror-inputrules';
import { keymap } from 'prosemirror-keymap';
import { Fragment, Slice, type MarkType, type Node, type NodeType } from 'prosemirror-model';
import { liftListItem, sinkListItem, splitListItem, wrapInList } from 'prosemirror-schema-list';
import {
	EditorState,
	NodeSelection,
	Plugin,
	PluginKey,
	TextSelection,
	type Command,
	type Transaction
} from 'prosemirror-state';
import {
	addColumnAfter,
	addRowAfter,
	deleteColumn,
	deleteRow,
	deleteTable,
	goToNextCell,
	isInTable,
	selectedRect,
	TableMap,
	tableEditing
} from 'prosemirror-tables';
import { Decoration, DecorationSet, type NodeView } from 'prosemirror-view';
import { matchMention, startsMention, type MentionName } from '../mentions';
import { TASK_REF } from '../render';
import {
	columnStyle,
	longTokens,
	pinClass,
	planTable,
	WIDTH_ROWS,
	watchTable,
	type TablePlan
} from '../tables';
import { parseBlocks, parser } from './convert';
import { schema } from './schema';

const n = schema.nodes;
const m = schema.marks;

export type ListKind = 'bullet' | 'ordered' | 'task';
export type BlockKind = 'paragraph' | 'h1' | 'h2' | 'h3' | 'h4' | 'h5' | 'h6' | 'code' | 'other';

// ---- Where the caret is ------------------------------------------------------------------------

function ancestor(state: EditorState, test: (node: Node) => boolean) {
	const { $from, $to } = state.selection;
	for (let depth = $from.depth; depth > 0; depth--) {
		const node = $from.node(depth);
		if (test(node) && $to.pos <= $from.end(depth)) return { node, depth, pos: $from.before(depth) };
	}
	return null;
}
const isList = (node: Node) => node.type === n.bullet_list || node.type === n.ordered_list;
const listAround = (state: EditorState) => ancestor(state, isList);
const itemAround = (state: EditorState) => ancestor(state, (node) => node.type === n.list_item);

export function markActive(state: EditorState, type: MarkType): boolean {
	const { from, $from, to, empty } = state.selection;
	if (empty) return !!type.isInSet(state.storedMarks ?? $from.marks());
	return state.doc.rangeHasMark(from, to, type);
}

/** The link at the caret or under the selection: its range and address. */
export function linkAround(state: EditorState): { from: number; to: number; href: string } | null {
	const { $from, from, to, empty } = state.selection;
	const mark =
		m.link.isInSet($from.marks()) ??
		(empty ? null : m.link.isInSet(state.doc.resolve(from + 1).marks())) ??
		m.link.isInSet($from.nodeAfter?.marks ?? []);
	if (!mark) return null;
	// The whole run of text that carries this link, around the start of the selection.
	const start = $from.start();
	let run: { from: number; to: number } | null = null;
	let hit: { from: number; to: number } | null = null;
	$from.parent.forEach((child, offset) => {
		const at = start + offset;
		if (mark.isInSet(child.marks)) {
			run = run
				? { from: run.from, to: at + child.nodeSize }
				: { from: at, to: at + child.nodeSize };
			if (from >= run.from && from <= run.to) hit = run;
		} else run = null;
	});
	void to;
	return hit ? { ...(hit as { from: number; to: number }), href: mark.attrs.href as string } : null;
}

export function blockKind(state: EditorState): BlockKind {
	const parent = state.selection.$from.parent;
	if (parent.type === n.paragraph) return 'paragraph';
	if (parent.type === n.heading) return `h${parent.attrs.level as 1 | 2 | 3 | 4 | 5 | 6}`;
	if (parent.type === n.code_block) return 'code';
	return 'other';
}

export function listKind(state: EditorState): ListKind | null {
	const list = listAround(state);
	if (!list) return null;
	if (list.node.type === n.ordered_list) return 'ordered';
	const item = itemAround(state);
	return item && item.node.attrs.checked !== null ? 'task' : 'bullet';
}

export const inQuote = (state: EditorState) =>
	!!ancestor(state, (node) => node.type === n.blockquote);
export const inTable = isInTable;

// ---- Commands --------------------------------------------------------------------------------

export const toggleStrong = toggleMark(m.strong);
export const toggleEm = toggleMark(m.em);
export const toggleStrike = toggleMark(m.strike);
export const toggleCode = toggleMark(m.code);

export function setBlock(kind: BlockKind): Command {
	if (kind === 'paragraph') return setBlockType(n.paragraph);
	if (kind === 'code') return setBlockType(n.code_block);
	return setBlockType(n.heading, { level: Number(kind.slice(1)) });
}

/** A list around the selection; the same button again takes it away, another one changes its kind. */
export function toggleList(kind: ListKind): Command {
	return (state, dispatch) => {
		const list = listAround(state);
		const type = kind === 'ordered' ? n.ordered_list : n.bullet_list;
		const box = (item: Node) => (kind === 'task' ? (item.attrs.checked ?? false) : null);
		if (list) {
			if (listKind(state) === kind) return liftListItem(n.list_item)(state, dispatch);
			if (dispatch) {
				const tr = state.tr.setNodeMarkup(list.pos, type, {
					...(type === n.ordered_list ? { start: 1 } : {}),
					tight: list.node.attrs.tight as boolean
				});
				list.node.forEach((item, offset) => {
					tr.setNodeMarkup(list.pos + 1 + offset, null, { checked: box(item) });
				});
				dispatch(tr.scrollIntoView());
			}
			return true;
		}
		return wrapInList(type)(
			state,
			dispatch &&
				((tr) => {
					if (kind === 'task') {
						const { $from, $to } = tr.selection;
						for (let depth = $from.depth; depth > 0; depth--) {
							const node = $from.node(depth);
							if (!isList(node)) continue;
							const start = $from.start(depth);
							node.forEach((item, offset) => {
								const at = start + offset;
								if (at + item.nodeSize > $from.pos && at < $to.pos && item.attrs.checked === null)
									tr.setNodeMarkup(at, null, { checked: false });
							});
							break;
						}
					}
					dispatch(tr);
				})
		);
	};
}

export const toggleQuote: Command = (state, dispatch) =>
	inQuote(state) ? lift(state, dispatch) : wrapIn(n.blockquote)(state, dispatch);

/** Put a block where the caret is: instead of an empty paragraph, otherwise after the block. */
function insertBlock(make: (state: EditorState) => Node, caretInside = false): Command {
	return (state, dispatch) => {
		const { $from } = state.selection;
		if (isInTable(state) || $from.parent.type === n.code_block) return false;
		if (!dispatch) return true;
		const node = make(state);
		const tr = state.tr;
		const depth = $from.depth;
		const empty = $from.parent.isTextblock && $from.parent.content.size === 0;
		// Inside a list item the first paragraph has to stay.
		const first =
			depth > 1 && $from.node(depth - 1).type === n.list_item && $from.index(depth - 1) === 0;
		let at: number;
		if (state.selection instanceof NodeSelection && state.selection.node.isBlock) {
			at = state.selection.to;
			tr.insert(at, node);
		} else if (empty && !first && depth > 0) {
			at = $from.before(depth);
			tr.replaceWith(at, $from.after(depth), node);
		} else {
			at = depth > 0 ? $from.after(depth) : $from.pos;
			tr.insert(at, node);
		}
		const after = at + node.nodeSize;
		if (caretInside) tr.setSelection(TextSelection.near(tr.doc.resolve(at + 1), 1));
		else {
			// Something to go on writing in.
			if (after >= tr.doc.content.size || !tr.doc.resolve(after).nodeAfter?.isTextblock)
				tr.insert(after, n.paragraph.create());
			tr.setSelection(TextSelection.near(tr.doc.resolve(after + 1), 1));
		}
		dispatch(tr.scrollIntoView());
		return true;
	};
}

export const insertRule = insertBlock(() => n.horizontal_rule.create());
export const insertCode = chainCommands(
	setBlockType(n.code_block),
	insertBlock(() => n.code_block.create(), true)
);

export function insertTable(columns = 3, rows = 3): Command {
	return insertBlock(() => {
		const row = (type: NodeType) =>
			n.table_row.create(
				null,
				Array.from({ length: columns }, () => type.createAndFill()!)
			);
		return n.table.create(null, [
			row(n.table_header),
			...Array.from({ length: rows - 1 }, () => row(n.table_cell))
		]);
	}, true);
}

/** After a new row or column the caret goes into it, ready to type. */
function thenInto(command: Command, row: 0 | 1, column: 0 | 1): Command {
	return (state, dispatch) => {
		if (!isInTable(state)) return false;
		if (!dispatch) return command(state);
		const rect = selectedRect(state);
		return command(state, (tr) => {
			const tableNode = tr.doc.nodeAt(rect.tableStart - 1);
			if (tableNode) {
				const map = TableMap.get(tableNode);
				const at = map.positionAt(
					Math.min(rect.top + row * (rect.bottom - rect.top), map.height - 1),
					Math.min(column ? rect.right : rect.left, map.width - 1),
					tableNode
				);
				tr.setSelection(TextSelection.near(tr.doc.resolve(rect.tableStart + at + 1), 1));
			}
			dispatch(tr.scrollIntoView());
		});
	};
}

export const table = {
	addRow: thenInto(addRowAfter, 1, 0),
	addColumn: thenInto(addColumnAfter, 0, 1),
	deleteRow: ((state, dispatch) => {
		// Without its first row a table has no headings: the whole table goes when it is the last one.
		const found = ancestor(state, (node) => node.type === n.table);
		if (found && found.node.childCount <= 1) return deleteTable(state, dispatch);
		return deleteRow(state, dispatch);
	}) as Command,
	deleteColumn: ((state, dispatch) => {
		const found = ancestor(state, (node) => node.type === n.table);
		if (found && (found.node.firstChild?.childCount ?? 0) <= 1) return deleteTable(state, dispatch);
		return deleteColumn(state, dispatch);
	}) as Command,
	remove: deleteTable,
	/** Left, centre or right for the whole column the caret is in. */
	align(align: 'left' | 'center' | 'right' | null): Command {
		return (state, dispatch) => {
			const found = ancestor(state, (node) => node.type === n.table);
			const cell = ancestor(
				state,
				(node) => node.type === n.table_cell || node.type === n.table_header
			);
			if (!found || !cell) return false;
			const column = state.selection.$from.index(cell.depth - 1);
			if (dispatch) {
				const tr = state.tr;
				found.node.forEach((row, rowOffset) => {
					let offset = 0;
					row.forEach((c, _o, index) => {
						if (index === column)
							tr.setNodeMarkup(found.pos + 1 + rowOffset + 1 + offset, null, { ...c.attrs, align });
						offset += c.nodeSize;
					});
				});
				dispatch(tr);
			}
			return true;
		};
	},
	alignOf(state: EditorState): string | null {
		const cell = ancestor(
			state,
			(node) => node.type === n.table_cell || node.type === n.table_header
		);
		return (cell?.node.attrs.align as string | null) ?? null;
	}
};

/** An address somebody typed, as a link can carry it: with a scheme, and never a dangerous one. */
export function cleanHref(input: string): string | null {
	let url = input.trim();
	if (!url) return null;
	if (/^[\w.+-]+@[\w-]+(\.[\w-]+)+$/.test(url)) url = 'mailto:' + url;
	else if (!/^([a-z][a-z0-9+.-]*:|\/|#|\?)/i.test(url)) url = 'https://' + url;
	const md = parser();
	const href = md.normalizeLink(url);
	return md.validateLink(href) ? href : null;
}

/** Make `from`–`to` a link (with new text, if given), or take the link away with `href: null`. */
export function setLink(from: number, to: number, href: string | null, text?: string): Command {
	return (state, dispatch) => {
		if (!dispatch) return true;
		const tr = state.tr;
		if (href === null) {
			dispatch(tr.removeMark(from, to, m.link));
			return true;
		}
		const mark = m.link.create({ href });
		const current = state.doc.textBetween(from, to, ' ');
		if (text !== undefined && text !== current) {
			const marks = mark.addToSet(state.doc.resolve(from).marksAcross(state.doc.resolve(to)) ?? []);
			tr.replaceWith(from, to, schema.text(text || href, marks));
			to = from + (text || href).length;
		} else if (from === to) {
			tr.insert(from, schema.text(href, [mark]));
			to = from + href.length;
		} else tr.removeMark(from, to, m.link).addMark(from, to, mark);
		tr.setSelection(TextSelection.create(tr.doc, to)).removeStoredMark(m.link);
		dispatch(tr.scrollIntoView());
		return true;
	};
}

/** Enter in a list: a new item (with an empty box in a checklist); out of the list from an empty one. */
const splitItem: Command = (state, dispatch) => {
	const item = itemAround(state);
	if (!item) return false;
	const { $from, empty } = state.selection;
	if (empty && $from.parent.content.size === 0 && item.node.childCount === 1)
		return liftListItem(n.list_item)(state, dispatch);
	const checked = item.node.attrs.checked === null ? null : false;
	return splitListItem(n.list_item, { checked })(state, dispatch);
};

/** Backspace at the start of a heading or a checklist item takes the formatting away first. */
const unformat: Command = (state, dispatch) => {
	const { $from, empty } = state.selection;
	if (!empty || $from.parentOffset > 0) return false;
	if ($from.parent.type === n.heading) return setBlockType(n.paragraph)(state, dispatch);
	const item = itemAround(state);
	if (item && item.node.attrs.checked !== null && $from.index(item.depth) === 0) {
		dispatch?.(state.tr.setNodeMarkup(item.pos, null, { checked: null }));
		return true;
	}
	return false;
};

/** Ctrl+Shift+Enter ticks the checklist item the caret is in. */
export const toggleChecked: Command = (state, dispatch) => {
	const item = itemAround(state);
	if (!item || item.node.attrs.checked === null) return false;
	dispatch?.(state.tr.setNodeMarkup(item.pos, null, { checked: !item.node.attrs.checked }));
	return true;
};

/** Enter inside a table cell is a new line in the cell. */
const breakInCell: Command = (state, dispatch) =>
	isInTable(state) ? hardBreak(state, dispatch) : false;

const hardBreak: Command = (state, dispatch) => {
	if (state.selection.$from.parent.type === n.code_block) return newlineInCode(state, dispatch);
	dispatch?.(state.tr.replaceSelectionWith(n.hard_break.create({ kind: 'hard' })).scrollIntoView());
	return true;
};

/** Tab in the last cell of a table adds a row, like every spreadsheet. */
const nextCell: Command = (state, dispatch, view) => {
	if (!isInTable(state)) return false;
	if (goToNextCell(1)(state, dispatch)) return true;
	if (!dispatch || !view) return true;
	addRowAfter(state, dispatch);
	return goToNextCell(1)(view.state, view.dispatch);
};

/** Arrow down at the very end of a code block or a quote: on into a new paragraph below. */
const leaveBelow: Command = (state, dispatch) => {
	const { $from, empty } = state.selection;
	if (!empty || $from.parent.type !== n.code_block) return false;
	if ($from.parentOffset < $from.parent.content.size) return false;
	if ($from.after() < state.doc.content.size) return false;
	return exitCode(state, dispatch);
};

// ---- Typing shortcuts ("## ", "- ", "**bold**") ------------------------------------------------

function markRule(pattern: RegExp, type: MarkType): InputRule {
	return new InputRule(pattern, (state, match, start, end) => {
		const [, lead, body] = match;
		const from = start + lead.length;
		// Not inside code, and not across a picture (which would be lost).
		if (state.doc.rangeHasMark(from, end, m.code) || body.includes('\ufffc')) return null;
		const marks = type.create().addToSet(state.doc.resolve(from + 1).marks());
		return state.tr.replaceWith(from, end, schema.text(body, marks)).removeStoredMark(type);
	});
}

const taskRule = new InputRule(/^\[([ xX]?)\]\s$/, (state, match, start, end) => {
	const item = itemAround(state);
	const checked = /x/i.test(match[1]);
	const { $from } = state.selection;
	if (item) {
		if ($from.index(item.depth) !== 0 || item.node.attrs.checked !== null) return null;
		return state.tr.delete(start, end).setNodeMarkup(item.pos, null, { checked });
	}
	if ($from.depth !== 1 || $from.parent.type !== n.paragraph) return null;
	const tr = state.tr.delete(start, end);
	const range = tr.doc.resolve(start).blockRange();
	if (!range) return null;
	return tr.wrap(range, [{ type: n.bullet_list }, { type: n.list_item, attrs: { checked } }]);
});

const ruleRule = new InputRule(/^(?:---|___|\*\*\*)$/, (state, _match, start, end) => {
	const $start = state.doc.resolve(start);
	if ($start.parent.type !== n.paragraph || $start.depth !== 1) return null;
	const tr = state.tr.replaceWith($start.before(), $start.after(), [
		n.horizontal_rule.create(),
		n.paragraph.create()
	]);
	void end;
	return tr.setSelection(TextSelection.create(tr.doc, $start.before() + 2));
});

const rules = inputRules({
	rules: [
		textblockTypeInputRule(/^(#{1,6})\s$/, n.heading, (match) => ({ level: match[1].length })),
		wrappingInputRule(/^\s*>\s$/, n.blockquote),
		taskRule,
		wrappingInputRule(/^\s*[-+*]\s$/, n.bullet_list),
		wrappingInputRule(
			/^(\d{1,9})[.)]\s$/,
			n.ordered_list,
			(match) => ({ start: Number(match[1]) }),
			(match, node) => node.childCount + (node.attrs.start as number) === Number(match[1])
		),
		textblockTypeInputRule(/^```$/, n.code_block),
		ruleRule,
		markRule(/(^|[^*\w])\*\*([^*\s](?:[^*]*[^*\s])?)\*\*$/u, m.strong),
		markRule(/(^|[^_\w])__([^_\s](?:[^_]*[^_\s])?)__$/u, m.strong),
		markRule(/(^|[^*\w])\*([^*\s](?:[^*]*[^*\s])?)\*$/u, m.em),
		markRule(/(^|[^_\w])_([^_\s](?:[^_]*[^_\s])?)_$/u, m.em),
		markRule(/(^|[^~])~~([^~\s](?:[^~]*[^~\s])?)~~$/u, m.strike),
		markRule(/(^|[^`])`([^`]+)`$/u, m.code)
	]
});

/** A bare address becomes a link when the word is finished, as it will be one on the page. */
const autolink = new Plugin({
	appendTransaction(transactions, _old, state) {
		if (!transactions.some((tr) => tr.docChanged) || !state.selection.empty) return null;
		const { $from } = state.selection;
		if (!$from.parent.isTextblock || $from.parent.type === n.code_block) return null;
		const before = $from.parent.textBetween(0, $from.parentOffset, undefined, '\ufffc');
		const word = /(\S+)\s$/.exec(before);
		if (!word || !/^(https?:\/\/|www\.)\S/i.test(word[1])) return null;
		const md = parser();
		const found = md.linkify.match(word[1]);
		if (found?.length !== 1 || found[0].index !== 0) return null;
		const from = $from.start() + word.index;
		const to = from + found[0].lastIndex;
		if (state.doc.rangeHasMark(from, to, m.link) || state.doc.rangeHasMark(from, to, m.code))
			return null;
		const href = md.normalizeLink(found[0].url);
		if (!md.validateLink(href)) return null;
		return state.tr.addMark(from, to, m.link.create({ href }));
	}
});

// ---- What the page shows on top of the text ----------------------------------------------------

export interface Lookups {
	names: readonly MentionName[];
	projectKeys: readonly string[];
	placeholder: string;
}

export const lookupsKey = new PluginKey<DecorationSet>('bee-lookups');

/** Mentions and task refs are plain text in the file; here they only get their colours. */
function decorate(doc: Node, lookups: Lookups): DecorationSet {
	const found: Decoration[] = [];
	const { names, projectKeys } = lookups;
	if (doc.childCount === 1 && doc.firstChild!.type === n.paragraph && !doc.firstChild!.childCount) {
		found.push(
			Decoration.node(0, doc.firstChild!.nodeSize, {
				class: 'bee-empty',
				'data-placeholder': lookups.placeholder
			})
		);
	}
	if (names.length || projectKeys.length) {
		doc.descendants((node, pos) => {
			if (!node.isTextblock) return true;
			if (node.type === n.code_block) return false;
			// One character per position; what must not match is blanked out.
			let text = '';
			node.forEach((child) => {
				const hidden = !child.isText || m.code.isInSet(child.marks) || m.link.isInSet(child.marks);
				text += hidden ? '\ufffc'.repeat(child.nodeSize) : child.text!;
			});
			const start = pos + 1;
			if (names.length) {
				for (let at = text.indexOf('@'); at >= 0; at = text.indexOf('@', at + 1)) {
					if (!startsMention(text.slice(0, at))) continue;
					const hit = matchMention(text.slice(at + 1), names);
					if (hit)
						found.push(
							Decoration.inline(start + at, start + at + 1 + hit.length, { class: 'md-mention' })
						);
				}
			}
			if (projectKeys.length) {
				for (const hit of text.matchAll(TASK_REF)) {
					if (projectKeys.includes(hit[1]))
						found.push(
							Decoration.inline(start + hit.index, start + hit.index + hit[0].length, {
								class: 'md-ref'
							})
						);
				}
			}
			return false;
		});
	}
	return DecorationSet.create(doc, found);
}

function lookupsPlugin(get: () => Lookups) {
	return new Plugin<DecorationSet>({
		key: lookupsKey,
		state: {
			init: (_config, state) => decorate(state.doc, get()),
			apply: (tr, old, _o, state) =>
				tr.docChanged || tr.getMeta(lookupsKey) ? decorate(state.doc, get()) : old
		},
		props: { decorations: (state) => lookupsKey.getState(state) }
	});
}

// ---- The widths of table columns, as on the page ------------------------------------------------

const plans = new WeakMap<Node, TablePlan>();
function planOf(node: Node): TablePlan {
	let plan = plans.get(node);
	if (!plan) {
		const rows: string[][] = [];
		node.forEach((row) => {
			const texts: string[] = [];
			row.forEach((cell) => {
				texts.push(
					cell.textBetween(0, cell.content.size, '\n', (leaf) =>
						leaf.type === n.hard_break ? '\n' : ''
					)
				);
			});
			rows.push(texts);
		});
		plans.set(node, (plan = planTable(rows)));
	}
	return plan;
}

function decorateTables(doc: Node): DecorationSet {
	const found: Decoration[] = [];
	doc.descendants((node, pos) => {
		if (node.type !== n.table) return !node.isTextblock;
		const plan = planOf(node);
		node.forEach((row, rowAt, r) => {
			row.forEach((cell, cellAt, column) => {
				const at = pos + 1 + rowAt + 1 + cellAt;
				if (r < WIDTH_ROWS)
					found.push(Decoration.node(at, at + cell.nodeSize, { style: columnStyle(plan, column) }));
				const text = cell.textBetween(0, cell.content.size, undefined, '\ufffc');
				for (const { from, to } of longTokens(text))
					found.push(Decoration.inline(at + 1 + from, at + 1 + to, { class: 'md-long' }));
			});
		});
		return false;
	});
	return DecorationSet.create(doc, found);
}

const tableWidths: Plugin<DecorationSet> = new Plugin<DecorationSet>({
	state: {
		init: (_config, state) => decorateTables(state.doc),
		apply: (tr, old, _o, state) => (tr.docChanged ? decorateTables(state.doc) : old)
	},
	props: { decorations: (state) => tableWidths.getState(state) }
});

/** The frame of a table: it scrolls by itself and shows where there is more. */
export function tableView(node: Node): NodeView {
	const dom = document.createElement('div');
	const box = document.createElement('div');
	const inner = document.createElement('table');
	const contentDOM = document.createElement('tbody');
	box.className = 'md-scroll';
	inner.append(contentDOM);
	box.append(inner);
	dom.append(box);
	dom.className = 'md-table';
	const dress = (of: Node) => {
		dom.classList.remove('md-pin-always', 'md-pin-wide');
		const pin = pinClass(planOf(of));
		if (pin) dom.classList.add(pin);
	};
	dress(node);
	const stop = watchTable(dom);
	return {
		dom,
		contentDOM,
		update(next) {
			if (next.type !== n.table) return false;
			dress(next);
			return true;
		},
		// The shades at the edges are ours, not something typed.
		ignoreMutation: (change) => change.type !== 'selection' && !contentDOM.contains(change.target),
		destroy: stop
	};
}

/** Always a paragraph at the end to click into and go on writing. Empty ones are never saved. */
const trailingParagraph = new Plugin({
	appendTransaction(_transactions, _old, state) {
		return needsTrailing(state.doc)
			? state.tr.insert(state.doc.content.size, n.paragraph.create()).setMeta('addToHistory', false)
			: null;
	}
});
const needsTrailing = (doc: Node) => doc.lastChild?.type !== n.paragraph;

export function withTrailing(doc: Node): Node {
	return needsTrailing(doc) ? doc.copy(doc.content.addToEnd(n.paragraph.create())) : doc;
}

// ---- Putting it together -----------------------------------------------------------------------

export interface Hooks {
	/** Ctrl/Cmd+Enter; false when nobody listens. */
	submit: () => boolean;
	/** Escape; undefined when the host does not handle it. */
	cancel?: () => void;
	/** Ctrl/Cmd+K. */
	link: () => void;
	lookups: () => Lookups;
}

export function plugins(hooks: Hooks): Plugin[] {
	const mac = typeof navigator !== 'undefined' && /Mac|iPhone|iPad/.test(navigator.platform);
	const heading = (level: number) => setBlockType(n.heading, { level });
	return [
		rules,
		keymap({
			'Mod-b': toggleStrong,
			'Mod-i': toggleEm,
			'Mod-Shift-x': toggleStrike,
			'Mod-e': toggleCode,
			'Mod-k': () => (hooks.link(), true),
			'Mod-z': undo,
			'Shift-Mod-z': redo,
			...(mac ? {} : { 'Mod-y': redo }),
			'Mod-Alt-0': setBlockType(n.paragraph),
			'Mod-Alt-1': heading(1),
			'Mod-Alt-2': heading(2),
			'Mod-Alt-3': heading(3),
			'Mod-Enter': () => hooks.submit(),
			'Mod-Shift-Enter': toggleChecked,
			'Shift-Enter': hardBreak,
			Enter: chainCommands(
				newlineInCode,
				breakInCell,
				splitItem,
				createParagraphNear,
				liftEmptyBlock,
				splitBlock
			),
			Backspace: chainCommands(
				undoInputRule,
				deleteSelection,
				unformat,
				joinBackward,
				selectNodeBackward
			),
			Tab: chainCommands(nextCell, sinkListItem(n.list_item)),
			'Shift-Tab': chainCommands(goToNextCell(-1), liftListItem(n.list_item)),
			ArrowDown: leaveBelow
		}),
		keymap(baseKeymap),
		history(),
		dropCursor({ color: 'var(--accent)', width: 2 }),
		gapCursor(),
		tableEditing(),
		autolink,
		trailingParagraph,
		lookupsPlugin(hooks.lookups),
		tableWidths
	];
}

/** Markdown from the clipboard (or a line an upload returned) as content to put in. */
export function sliceOf(markdown: string): Slice {
	const nodes = parseBlocks(markdown)
		.blocks.map((b) => b.node)
		.filter((x): x is Node => !!x);
	if (!nodes.length) return Slice.empty;
	const fragment = Fragment.from(nodes);
	// One paragraph goes into the line the caret is in.
	return nodes.length === 1 && nodes[0].type === n.paragraph
		? new Slice(fragment, 1, 1)
		: Slice.maxOpen(fragment);
}

export type { Transaction };
export { undo, redo };

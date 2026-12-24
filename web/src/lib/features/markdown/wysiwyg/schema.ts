/**
 * The document model of the WYSIWYG mode: exactly what GitHub-flavoured markdown can say, and two
 * "raw" nodes for what it says in ways the editor leaves alone (footnotes, link definitions).
 *
 * Nothing in here can carry script: text is text, and the only addresses (link, image) are checked
 * with the renderer's rule when they come in and again when they go into the page.
 */
import { Schema, type DOMOutputSpec, type MarkSpec, type NodeSpec } from 'prosemirror-model';
import { tableNodes } from 'prosemirror-tables';
import { isSafeUrl } from '../render';

export type Align = 'left' | 'center' | 'right' | null;
/** How a line break was written: a plain line end, a hard break, or `<br>`. */
export type BreakKind = 'soft' | 'hard' | 'html';

const safe = (url: unknown): string => (typeof url === 'string' && isSafeUrl(url) ? url : '');

/** File names as the upload writes them into an image: brackets, backslashes, backticks escaped. */
export const escapeAlt = (text: string) => text.replace(/[\\[\]`]/g, '\\$&').replace(/\s+/g, ' ');
export const unescapeAlt = (alt: string) => alt.replace(/\\([!-/:-@[-`{-~])/g, '$1');

const cells = tableNodes({
	tableGroup: 'block',
	cellContent: 'inline*',
	cellAttributes: {
		align: {
			default: null,
			getFromDOM: (dom) => {
				const align = dom.style.textAlign || dom.getAttribute('align');
				return align === 'center' || align === 'right' || align === 'left' ? align : null;
			},
			setDOMAttr: (value, attrs) => {
				if (value === 'center' || value === 'right') attrs.class = `md-${value as string}`;
			}
		}
	}
});

const nodes: Record<string, NodeSpec> = {
	doc: { content: 'block+' },
	paragraph: {
		group: 'block',
		content: 'inline*',
		parseDOM: [{ tag: 'p' }],
		toDOM: () => ['p', 0]
	},
	heading: {
		group: 'block',
		content: 'inline*',
		defining: true,
		attrs: { level: { default: 1 } },
		parseDOM: [1, 2, 3, 4, 5, 6].map((level) => ({ tag: `h${level}`, attrs: { level } })),
		toDOM: (node) => [`h${node.attrs.level as number}`, 0]
	},
	blockquote: {
		group: 'block',
		content: 'block+',
		defining: true,
		parseDOM: [{ tag: 'blockquote' }],
		toDOM: () => ['blockquote', 0]
	},
	code_block: {
		group: 'block',
		content: 'text*',
		marks: '',
		code: true,
		defining: true,
		attrs: { lang: { default: '' } },
		parseDOM: [
			{
				tag: 'pre',
				preserveWhitespace: 'full',
				getAttrs: (dom) => {
					const code = dom.querySelector('code');
					const lang =
						code?.getAttribute('data-lang') ??
						/(?:^|\s)lang(?:uage)?-([\w+#.-]+)/.exec(code?.className ?? '')?.[1] ??
						'';
					return { lang: lang.slice(0, 30) };
				}
			}
		],
		toDOM: (node) => [
			'pre',
			node.attrs.lang ? { 'data-lang': node.attrs.lang as string } : {},
			['code', 0]
		]
	},
	horizontal_rule: {
		group: 'block',
		parseDOM: [{ tag: 'hr' }],
		toDOM: () => ['hr']
	},
	bullet_list: {
		group: 'block',
		content: 'list_item+',
		attrs: { tight: { default: true } },
		parseDOM: [{ tag: 'ul' }],
		toDOM: () => ['ul', 0]
	},
	ordered_list: {
		group: 'block',
		content: 'list_item+',
		attrs: { start: { default: 1 }, tight: { default: true } },
		parseDOM: [
			{
				tag: 'ol',
				getAttrs: (dom) => ({ start: Math.max(0, Number(dom.getAttribute('start') ?? 1) || 1) })
			}
		],
		toDOM: (node) => ['ol', node.attrs.start === 1 ? {} : { start: node.attrs.start as number }, 0]
	},
	list_item: {
		content: 'paragraph block*',
		defining: true,
		/** `null`: an ordinary item. `true` / `false`: a checklist item. */
		attrs: { checked: { default: null } },
		parseDOM: [
			{
				tag: 'li',
				getAttrs: (dom) => {
					const box = dom.querySelector<HTMLInputElement>(
						':scope > input[type=checkbox], :scope > p > input[type=checkbox], :scope > label > input[type=checkbox]'
					);
					const data = dom.getAttribute('data-checked');
					if (data !== null) return { checked: data === 'true' };
					return { checked: box ? box.checked || box.hasAttribute('checked') : null };
				}
			}
		],
		toDOM: (node) =>
			node.attrs.checked === null
				? ['li', 0]
				: ['li', { class: 'md-task', 'data-checked': String(node.attrs.checked) }, 0]
	},
	table: {
		...cells.table,
		toDOM: () => [
			'div',
			{ class: 'md-table' },
			['div', { class: 'md-scroll' }, ['table', ['tbody', 0]]]
		]
	},
	// No caret between two cells or two rows: typing there would make a cell of its own.
	table_row: { ...cells.table_row, allowGapCursor: false },
	table_cell: { ...cells.table_cell, allowGapCursor: false },
	table_header: { ...cells.table_header, allowGapCursor: false },
	/** A block the editor shows but does not open: it goes back into the text as it was. */
	raw_block: {
		group: 'block',
		atom: true,
		selectable: true,
		draggable: true,
		attrs: { source: { default: '' } },
		toDOM: (node) => ['pre', { class: 'md-raw-block' }, node.attrs.source as string]
	},
	text: { group: 'inline' },
	image: {
		group: 'inline',
		inline: true,
		atom: true,
		draggable: true,
		/** `alt` is the markdown between the brackets, as written. No `src`: an upload on its way. */
		attrs: { src: { default: '' }, alt: { default: '' }, title: { default: null } },
		parseDOM: [
			{
				tag: 'img',
				getAttrs: (dom) => {
					const src = safe(dom.getAttribute('src'));
					if (!src) return false;
					return {
						src,
						alt: escapeAlt(dom.getAttribute('alt') ?? ''),
						title: dom.getAttribute('title')
					};
				}
			}
		],
		toDOM: (node): DOMOutputSpec => {
			const { src, alt, title } = node.attrs as { src: string; alt: string; title: string | null };
			if (!safe(src)) return ['span', { class: 'md-pending' }, unescapeAlt(alt)];
			return [
				'img',
				{
					src,
					alt: unescapeAlt(alt),
					...(title ? { title } : {}),
					referrerpolicy: 'no-referrer',
					draggable: 'true'
				}
			];
		}
	},
	hard_break: {
		group: 'inline',
		inline: true,
		selectable: false,
		attrs: { kind: { default: 'hard' } },
		parseDOM: [{ tag: 'br' }],
		toDOM: () => ['br']
	},
	/** A piece of markdown inside a line that goes back as it was: a footnote mark, a stray tag. */
	raw_inline: {
		group: 'inline',
		inline: true,
		atom: true,
		attrs: { source: { default: '' } },
		toDOM: (node) => ['span', { class: 'md-raw-inline' }, node.attrs.source as string]
	}
};

const tag = (name: string, ...more: string[]): MarkSpec => ({
	parseDOM: [name, ...more].map((t) => ({ tag: t })),
	toDOM: () => [name, 0]
});

/** Outermost first: this is also the order in which marks are written around a text. */
const marks: Record<string, MarkSpec> = {
	link: {
		attrs: { href: { default: '' }, title: { default: null } },
		inclusive: false,
		parseDOM: [
			{
				tag: 'a[href]',
				getAttrs: (dom) => {
					const href = safe(dom.getAttribute('href'));
					return href ? { href, title: dom.getAttribute('title') } : false;
				}
			}
		],
		toDOM: (mark) => {
			const { href, title } = mark.attrs as { href: string; title: string | null };
			return [
				'a',
				{ href: safe(href) || '#', ...(title ? { title } : {}), rel: 'noopener noreferrer' },
				0
			];
		}
	},
	strong: {
		parseDOM: [
			{ tag: 'strong' },
			{ tag: 'b', getAttrs: (dom) => dom.style.fontWeight !== 'normal' && null },
			{ style: 'font-weight', getAttrs: (v) => /^(bold(er)?|[6-9]\d\d)$/.test(v) && null }
		],
		toDOM: () => ['strong', 0]
	},
	em: {
		parseDOM: [
			{ tag: 'em' },
			{ tag: 'i', getAttrs: (dom) => dom.style.fontStyle !== 'normal' && null },
			{ style: 'font-style=italic' }
		],
		toDOM: () => ['em', 0]
	},
	strike: {
		...tag('s', 'del', 'strike'),
		parseDOM: [
			{ tag: 's' },
			{ tag: 'del' },
			{ tag: 'strike' },
			{ style: 'text-decoration', getAttrs: (v) => v.includes('line-through') && null }
		]
	},
	highlight: tag('mark'),
	kbd: tag('kbd'),
	sub: { ...tag('sub'), excludes: 'sup' },
	sup: { ...tag('sup'), excludes: 'sub' },
	code: { ...tag('code', 'tt'), excludes: 'kbd sub sup highlight' }
};

export const schema = new Schema({ nodes, marks });

/** The tags of `safe_html` that are marks when they come in pairs. */
export const TAG_MARKS: Record<string, string> = {
	kbd: 'kbd',
	sub: 'sub',
	sup: 'sup',
	mark: 'highlight'
};
export const MARK_TAGS: Record<string, string> = Object.fromEntries(
	Object.entries(TAG_MARKS).map(([tagName, mark]) => [mark, tagName])
);

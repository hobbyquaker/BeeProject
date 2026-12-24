import { existsSync, readFileSync } from 'node:fs';
import { DOMSerializer, type Node } from 'prosemirror-model';
import { EditorState } from 'prosemirror-state';
import { describe, expect, it } from 'vitest';
import { NOTE, SAMPLE } from '../../../../routes/dev/markdown/sample';
import { renderMarkdown } from '../render';
import { parseBlocks, parseInline } from './convert';
import { HOSTILE, TRICKY } from './corpus';
import { parseDocument, serializeDocument } from './document';
import { schema } from './schema';
import { same, writeBlock } from './serialize';

/** Our own documents, the hostile ones, and READMEs other people wrote (whatever is installed). */
const own: Record<string, string> = { sample: SAMPLE, note: NOTE };
for (const [name, text] of Object.entries(TRICKY)) own[name] = text;
HOSTILE.forEach((text, i) => (own[`hostile ${i}`] = text));
const readmes: Record<string, string> = {};
for (const pkg of [
	'markdown-it',
	'dompurify',
	'highlight.js',
	'bits-ui',
	'svelte',
	'vite',
	'eslint'
]
	.concat(['prettier', 'typescript', 'vitest', 'jsdom', 'tailwindcss', '@floating-ui/dom'])
	.concat(['esbuild', 'rollup', 'postcss', 'semver', 'chai', 'acorn', 'magic-string'])) {
	const file = `node_modules/${pkg}/README.md`;
	if (existsSync(file)) readmes[`README of ${pkg}`] = readFileSync(file, 'utf8');
}
const all = { ...own, ...readmes };

/**
 * What a reader sees of a text, through the real renderer: the blocks, and every piece of text
 * with its formatting. Not in it: how marks are nested, and line numbers.
 */
function seen(source: string): string {
	const root = document.createElement('div');
	root.append(renderMarkdown(source, { interactive: true }));
	const inline = new Set(['A', 'STRONG', 'EM', 'S', 'CODE', 'KBD', 'SUB', 'SUP', 'MARK', 'SPAN']);
	const out: string[] = [];
	let run: { marks: string; text: string } | null = null;
	const flush = () => {
		if (run && run.text.trim()) out.push(`${run.marks}:${run.text.replace(/\s+/g, ' ').trim()}`);
		run = null;
	};
	const walk = (node: ChildNode, marks: string[]) => {
		if (node.nodeType === 3) {
			const key = [...marks].sort().join('+');
			if (run && run.marks === key) run.text += node.textContent ?? '';
			else {
				flush();
				run = { marks: key, text: node.textContent ?? '' };
			}
			return;
		}
		const el = node as Element;
		const code = el.tagName === 'CODE' && el.parentElement?.tagName === 'PRE';
		if (inline.has(el.tagName) && !code) {
			const mark = el.tagName + (el.getAttribute('href') ?? '') + el.className;
			for (const child of el.childNodes) walk(child, [...marks, mark]);
			return;
		}
		flush();
		const attrs = [...el.attributes]
			.filter((a) => a.name !== 'data-line')
			.map((a) => `${a.name}=${a.value}`);
		out.push(`<${el.tagName} ${attrs.join(' ')}>`);
		for (const child of el.childNodes) walk(child, el.tagName === 'BR' ? [] : marks);
		flush();
		out.push(`</${el.tagName}>`);
	};
	for (const child of root.childNodes) walk(child, []);
	return out.join('\n');
}

describe('a text that is only opened', () => {
	it.each(Object.keys(all))('%s comes back byte for byte', (name) => {
		const source = parseDocument(all[name]);
		expect(serializeDocument(source.doc, source)).toBe(all[name]);
	});

	it('keeps as raw blocks only what has no place in the model', () => {
		const raw = (text: string) =>
			parseDocument(text)
				.origins.filter((o) => o.node.type === schema.nodes.raw_block)
				.map((o) => o.source);
		expect(raw(SAMPLE)).toEqual(['[^1]: Lieferung kostet 49 € extra, ab 500 € ist sie frei.']);
		expect(raw(TRICKY['reference links'])).toHaveLength(1);
		expect(raw(TRICKY.footnotes)).toHaveLength(1);
		expect(raw(TRICKY.html)).toEqual([]);
		expect(raw(TRICKY.table)).toEqual([]);
		expect(raw(TRICKY['nested lists'])).toEqual([]);
		// In texts other people wrote: link definitions, nothing else.
		for (const text of Object.values(readmes))
			for (const source of raw(text)) expect(source).toMatch(/^\[[^\]]+\]:/);
	});
});

describe('a text that is written afresh', () => {
	it.each(Object.keys(all))('%s reads the same in every block', (name) => {
		const source = parseDocument(all[name]);
		const fresh = serializeDocument(source.doc, source, () => true);
		expect(same(parseDocument(fresh).doc, source.doc)).toBe(true);
		// And once more through it changes nothing: the fresh style is stable.
		const again = parseDocument(fresh);
		expect(serializeDocument(again.doc, again, () => true)).toBe(fresh);
	});

	it.each(Object.keys(all))('%s looks the same on the page', (name) => {
		const source = parseDocument(all[name]);
		const fresh = serializeDocument(source.doc, source, () => true);
		// A link over two lines becomes one link per line; that is all that may differ.
		const flat = (s: string) => s.replace(/<BR >\n<\/BR>\n/g, '');
		expect(flat(seen(fresh))).toBe(flat(seen(all[name])));
	});

	it('changing one block leaves all the others as they were', { timeout: 60_000 }, () => {
		for (const [name, text] of Object.entries(all)) {
			const source = parseDocument(text);
			const blocks: Node[] = [];
			source.doc.forEach((block) => blocks.push(block));
			// Every block of our own texts; every seventh of the long ones.
			const step = name in own ? 1 : 7;
			for (let i = 0; i < blocks.length; i += step) {
				const one = serializeDocument(source.doc, source, (node) => node === blocks[i]);
				const back = parseDocument(one);
				expect(same(back.doc, source.doc), `${name}, block ${i}`).toBe(true);
				// The other blocks kept their bytes.
				source.origins.forEach((origin, j) => {
					if (Math.abs(j - i) > 1) expect(one, `${name}, block ${i}`).toContain(origin.source);
				});
			}
		}
	});
});

describe('editing', () => {
	const edit = (text: string, change: (state: EditorState) => EditorState) => {
		const source = parseDocument(text);
		const state = change(EditorState.create({ doc: source.doc }));
		return serializeDocument(state.doc, source);
	};
	const find = (state: EditorState, needle: string) => {
		let at = -1;
		state.doc.descendants((node, pos) => {
			if (at < 0 && node.isText && node.text!.includes(needle))
				at = pos + node.text!.indexOf(needle);
		});
		return at;
	};

	it('a word typed into one paragraph changes that line only', () => {
		const out = edit(SAMPLE, (state) =>
			state.apply(state.tr.insertText('sehr ', find(state, 'bitte an')))
		);
		const before = SAMPLE.split('\n');
		const after = out.split('\n');
		expect(after).toHaveLength(before.length);
		expect(after.filter((line, i) => line !== before[i])).toHaveLength(1);
		expect(out).toContain('Fragen sehr bitte an @Maja Honig, die Elektrik macht @Willi Wachs.');
	});

	it('typing and taking it back is no change at all', () => {
		const out = edit(TRICKY['bullet markers'], (state) => {
			const at = find(state, 'zwei');
			const typed = state.apply(state.tr.insertText('x', at));
			return typed.apply(typed.tr.delete(at, at + 1));
		});
		expect(out).toBe(TRICKY['bullet markers']);
	});

	it('ticking a box rewrites its list and nothing else', () => {
		const out = edit(SAMPLE, (state) => {
			let at = -1;
			state.doc.descendants((node, pos) => {
				if (at < 0 && node.attrs.checked === false) at = pos;
			});
			return state.apply(state.tr.setNodeMarkup(at, null, { checked: true }));
		});
		expect(out).toContain('- [x] Fliesen abholen (BAD-3), 14 Pakete, **zwei Personen**');
		expect(out.replace('- [x] Fliesen', '- [ ] Fliesen')).toBe(SAMPLE);
	});

	it('keeps line ends, the blank lines around and the end of the file', () => {
		const crlf = edit(TRICKY['crlf line ends'], (state) =>
			state.apply(state.tr.insertText('!', find(state, 'Erste') + 5))
		);
		expect(crlf).toBe('# Titel\r\n\r\nErste! Zeile\r\nzweite Zeile\r\n\r\n- a\r\n- b\r\n');
		const open = edit('# Titel\n\nText', (state) =>
			state.apply(state.tr.insertText('!', find(state, 'Text') + 4))
		);
		expect(open).toBe('# Titel\n\nText!');
	});

	it('an emptied text is an empty text', () => {
		const out = edit('Hallo\n', (state) => state.apply(state.tr.delete(1, 6)));
		expect(out).toBe('');
	});

	it('a block moved next to another list does not grow into it', () => {
		const out = edit('- a\n- b\n\nText\n\n- c\n', (state) => {
			const at = find(state, 'Text') - 1;
			return state.apply(state.tr.delete(at, at + 6));
		});
		const lists = parseBlocks(out).blocks;
		expect(lists).toHaveLength(2);
	});
});

describe('writing markdown', () => {
	const n = schema.nodes;
	const p = (...content: (Node | string)[]) =>
		n.paragraph.create(
			null,
			content.map((c) => (typeof c === 'string' ? schema.text(c) : c))
		);
	const marked = (text: string, ...marks: string[]) =>
		schema.text(
			text,
			marks.map((mark) => schema.mark(mark))
		);
	const write = (node: Node) => {
		const written = writeBlock(node);
		expect(written.ok, written.text).toBe(true);
		return written.text;
	};

	it('says what people type the plain way', () => {
		expect(write(p('Preis: 5 * 3 = 15 €, snake_case und C:\\Temp'))).toBe(
			'Preis: 5 * 3 = 15 €, snake_case und C:\\Temp'
		);
		expect(write(p('Fragen an @Maja Honig, siehe BAD-12'))).toBe(
			'Fragen an @Maja Honig, siehe BAD-12'
		);
		expect(write(p('Siehe https://example.org/a_b_c?x=1 dort'))).toBe(
			'Siehe https://example.org/a_b_c?x=1 dort'
		);
	});

	it('escapes what would turn into something else', () => {
		expect(write(p('*kein* Stern, [keine] Klammer, `kein` Code'))).toBe(
			'\\*kein\\* Stern, \\[keine] Klammer, \\`kein\\` Code'
		);
		expect(write(p('# keine Überschrift'))).toBe('\\# keine Überschrift');
		expect(write(p('- kein Punkt'))).toBe('\\- kein Punkt');
		expect(write(p('1986. Ein gutes Jahr'))).toBe('1986\\. Ein gutes Jahr');
		expect(write(p('<kbd>wörtlich</kbd>'))).toContain('\\<kbd');
	});

	it('keeps bold and italics around their words', () => {
		expect(write(p(marked('fett ', 'strong'), 'normal'))).toBe('**fett** normal');
		expect(write(p(marked('fett', 'strong'), marked('kursiv', 'em')))).toBe('**fett***kursiv*');
		expect(write(p('un', marked('frag', 'em'), 'würdig'))).toBe('un*frag*würdig');
	});

	it('writes lists, checklists and tables', () => {
		const item = (text: string, checked: boolean | null = null, ...more: Node[]) =>
			n.list_item.create({ checked }, [p(text), ...more]);
		expect(
			write(
				n.bullet_list.create(null, [
					item('a', null, n.bullet_list.create(null, [item('b')])),
					item('c')
				])
			)
		).toBe('- a\n  - b\n- c');
		expect(write(n.bullet_list.create(null, [item('offen', false), item('fertig', true)]))).toBe(
			'- [ ] offen\n- [x] fertig'
		);
		expect(write(n.ordered_list.create({ start: 3 }, [item('drei'), item('vier')]))).toBe(
			'3. drei\n4. vier'
		);
		const cell = (text: string, align: string | null = null, type = n.table_cell) =>
			type.create({ align }, text ? schema.text(text) : null);
		const table = n.table.create(null, [
			n.table_row.create(null, [
				cell('Posten', null, n.table_header),
				cell('Preis', 'right', n.table_header)
			]),
			n.table_row.create(null, [cell('a | b'), cell('')])
		]);
		expect(write(table)).toBe('| Posten | Preis |\n| --- | --: |\n| a \\| b | |');
	});

	it('writes an uploaded file exactly as the upload returned it', () => {
		for (const line of [
			'![IMG_2041.jpeg](/api/v1/attachments/8/raw)',
			'![Bild \\[neu\\] \\`a\\`.png](/api/v1/attachments/9/raw)',
			'![_unter_ *stern*.png](/api/v1/attachments/10/raw)',
			'![IMG_1.jpeg wird hochgeladen …]()',
			'[Angebot Fliesenleger.pdf](/api/v1/attachments/7/raw)'
		]) {
			expect(write(n.paragraph.create(null, parseInline(line)))).toBe(line);
		}
	});
});

describe('hostile text in the editor', () => {
	it.each(HOSTILE)('%s cannot run script', (text) => {
		const source = parseDocument(text);
		const dom = DOMSerializer.fromSchema(schema).serializeFragment(source.doc.content);
		const root = document.createElement('div');
		root.append(dom);
		expect(root.querySelector('script, style, iframe, object, embed, svg, math, form')).toBeNull();
		for (const el of root.querySelectorAll('*')) {
			for (const attr of el.attributes) {
				expect(attr.name).not.toMatch(/^on|^style$|^srcdoc$/);
				if (attr.name === 'href' || attr.name === 'src')
					expect(attr.value).toMatch(/^(https?:|mailto:|tel:|\/|#|[^:]*$)/i);
			}
		}
	});
});

import { describe, expect, it } from 'vitest';
import cases from '../../../../../internal/checklist/testdata/cases.json';
import { mentionNames } from './mentions';
import { HOSTILE } from './wysiwyg/corpus';
import { isSafeUrl, renderMarkdown, sanitize, toggleTask, type RenderOptions } from './render';

function html(source: string, opts?: RenderOptions): HTMLDivElement {
	const div = document.createElement('div');
	div.append(renderMarkdown(source, opts));
	return div;
}

/** Nothing in here can run script or reach a dangerous URL. */
function expectHarmless(root: ParentNode) {
	const banned =
		'script, style, iframe, object, embed, svg, math, form, link, meta, base, template';
	expect(root.querySelector(banned)).toBeNull();
	for (const el of root.querySelectorAll('*')) {
		for (const attr of el.attributes) {
			// The only styles are our own column widths (`tables.ts`), put there after the filter.
			if (attr.name === 'style' && /^T[HD]$/.test(el.tagName)) {
				expect(attr.value).toMatch(/^(--(w|cap|cols): \d+;? ?){3}$/);
				continue;
			}
			expect(attr.name).not.toMatch(/^on|^style$|^srcdoc$|^formaction$|^xlink/);
			if (['href', 'src'].includes(attr.name)) {
				expect(attr.value).toMatch(/^(https?:|mailto:|tel:|\/|#|[^:]*$)/i);
			}
		}
	}
}

describe('hostile markdown', () => {
	it.each(HOSTILE)('renders %s harmlessly', (source) => {
		expectHarmless(html(source, { interactive: true }));
	});

	it('shows HTML as text instead of dropping it', () => {
		const el = html('Hallo <script>alert(1)</script> <Fliesen>');
		expect(el.textContent).toContain('<script>alert(1)</script> <Fliesen>');
	});

	it.each(HOSTILE)('the sanitiser alone holds against %s', (source) => {
		expectHarmless(sanitize(source));
	});

	it('the sanitiser removes hostile attributes from allowed tags', () => {
		const el = document.createElement('div');
		el.append(
			sanitize(
				'<a href="java\nscript:alert(1)" target="_blank" onclick="x()">a</a>' +
					'<img src="data:image/svg+xml,<svg onload=alert(1)>"><p style="position:fixed">p</p>' +
					'<input type="password">'
			)
		);
		expectHarmless(el);
		expect(el.querySelector('a')).not.toHaveAttribute('href');
		expect(el.querySelector('a')).toHaveAttribute('rel', 'noopener noreferrer');
		expect(el.querySelector('img')).not.toHaveAttribute('src');
		expect(el.querySelector('input')).toHaveAttribute('type', 'checkbox');
	});

	it('task refs cannot carry a hostile address', () => {
		const el = html('BAD-1', { projectKeys: ['BAD'], taskHref: () => 'javascript:alert(1)' });
		expect(el.querySelector('a')).not.toHaveAttribute('href');
	});
});

it('isSafeUrl', () => {
	for (const ok of [
		'https://a.de',
		'HTTP://a.de',
		'mailto:a@b.de',
		'tel:+49123',
		'/api/v1/attachments/1/raw',
		'#x',
		'?a=b:c',
		'a/b:c'
	])
		expect(isSafeUrl(ok), ok).toBe(true);
	for (const bad of [
		'javascript:x',
		' javascript:x',
		'java\u200bscript:x',
		'\u0001javascript:x',
		'data:x',
		'ftp://x',
		'blob:x'
	])
		expect(isSafeUrl(bad), bad).toBe(false);
});

describe('GitHub flavour', () => {
	it('tables with alignment, strikethrough, footnotes', () => {
		const el = html('| a | b |\n|---|--:|\n| ~~x~~ | 2 |\n\nText[^1]\n\n[^1]: Note', {
			docId: 'c1'
		});
		expect(el.querySelector('.md-table td.md-right')).toHaveTextContent('2');
		expect(el.querySelector('td s')).toHaveTextContent('x');
		expect(el.querySelector('.footnote-ref a')).toHaveAttribute('href', '#fn-c1-1');
		expect(el.querySelector('[id="fn-c1-1"]')).toHaveTextContent('Note');
	});

	it('autolinks http(s) and www, but not file names', () => {
		const el = html('https://a.de/x_y_z, www.amazon.de/dp/1. und readme.md');
		expect([...el.querySelectorAll('a')].map((a) => a.getAttribute('href'))).toEqual([
			'https://a.de/x_y_z',
			'https://www.amazon.de/dp/1'
		]);
	});

	it('opens other sites and files in a new tab, pages of the app in this one', () => {
		const el = html(
			'[a](https://a.de) [b](/p/BAD/board) [c](/api/v1/attachments/1/raw) [d](//a.de)'
		);
		const targets = [...el.querySelectorAll('a')].map((a) => [a.target, a.rel]);
		const blank = ['_blank', 'noopener noreferrer'];
		expect(targets).toEqual([blank, ['', ''], blank, blank]);
	});

	it('keeps line breaks and the few allowed tags', () => {
		const el = html('a\nb<br>c <kbd>Strg</kbd>');
		expect(el.querySelectorAll('br')).toHaveLength(2);
		expect(el.querySelector('kbd')).toHaveTextContent('Strg');
	});

	it('images are lazy buttons for the lightbox, except inside links', () => {
		const el = html('![a](/x.png)\n\n[![b](/y.png)](https://b.de)');
		expect(el.querySelector('button > img')).toHaveAttribute('loading', 'lazy');
		expect(el.querySelectorAll('button')).toHaveLength(1);
	});

	it('several images in a row are a gallery, an unfinished upload a note', () => {
		const el = html('![a](/x.png)\n![b](/y.png)\n\n![Lädt …]()');
		expect(el.querySelectorAll('.md-gallery img')).toHaveLength(2);
		expect(el.querySelector('.md-pending')).toHaveTextContent('Lädt …');
	});
});

describe('refs and mentions', () => {
	const names = mentionNames([
		{ id: 1, name: 'Maja Honig' },
		{ id: 2, name: 'Willi Wachs' },
		{ id: 3, name: 'Willi Meier' }
	]);
	const opts = { names, meId: 1, projectKeys: ['BAD'], taskHref: (r: string) => `?task=${r}` };
	const mentions = (s: string) =>
		[...html(s, opts).querySelectorAll('.md-mention')].map((m) => m.textContent);
	const refs = (s: string) =>
		[...html(s, opts).querySelectorAll('.md-ref')].map((m) => m.getAttribute('href'));

	it('links refs of known projects only', () => {
		expect(refs('BAD-12, (BAD-3) und **BAD-4**. RAL-9010 UTF-8 BAD-12er xBAD-1 /BAD-1')).toEqual([
			'?task=BAD-12',
			'?task=BAD-3',
			'?task=BAD-4'
		]);
	});

	it('leaves code and links alone', () => {
		expect(refs('`BAD-1` [BAD-2](https://a.de) https://a.de/BAD-3')).toEqual([]);
		expect(mentions('`@Maja Honig` [@Maja](https://a.de)')).toEqual([]);
	});

	it('mentions full names and unique first names, by the server’s rule', () => {
		expect(mentions('@Maja Honig, @maja: @Willi Wachs!')).toEqual([
			'@Maja Honig',
			'@maja',
			'@Willi Wachs'
		]);
		expect(mentions('@Willi @Majas x@maja.example @maja.honig \\@Maja @Unbekannt')).toEqual([]);
	});

	it('marks mentions of me', () => {
		expect(html('@Maja @Willi Wachs', opts).querySelectorAll('.md-mention-me')).toHaveLength(1);
	});
});

describe('checklists', () => {
	const boxes = (s: string) => [...html(s, { interactive: true }).querySelectorAll('input')];

	// The server counts them for the cards; quoted ones are shown but do not count.
	it.each(cases)('has the boxes the server counts: $name', ({ text, total, done }) => {
		const counted = boxes(text).filter((b) => !b.closest('blockquote'));
		expect(counted).toHaveLength(total);
		expect(counted.filter((b) => b.checked)).toHaveLength(done);
	});

	it('are disabled without a handler', () => {
		expect(html('- [ ] a').querySelector('input')).toBeDisabled();
		expect(boxes('- [ ] a')[0]).toBeEnabled();
	});

	it('every box flips its own line, wherever it is', () => {
		const source = [
			'```',
			'- [ ] code',
			'```',
			'- [ ] one',
			'  - [x] two',
			'    more text',
			'1. [ ] three',
			'',
			'> - [ ] four [ ]',
			'',
			'- [link](https://a.de) no box',
			'* [X] five'
		].join('\r\n');
		const lines = boxes(source).map((b) => Number(b.dataset.line));
		expect(lines).toEqual([3, 4, 6, 8, 11]);
		expect(boxes(source).map((b) => b.checked)).toEqual([false, true, false, false, true]);
		for (const [i, line] of lines.entries()) {
			const next = toggleTask(source, line);
			expect(next.split('\r\n')).toHaveLength(12);
			expect(boxes(next).map((b) => b.checked)).toEqual(
				boxes(source).map((b, j) => (i === j ? !b.checked : b.checked))
			);
			expect(toggleTask(next, line).toLowerCase()).toBe(source.toLowerCase());
		}
	});
});

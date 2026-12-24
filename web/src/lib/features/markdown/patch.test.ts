import { describe, expect, it, vi } from 'vitest';
import { RenderedView } from './patch';
import { renderMarkdown, type RenderOptions } from './render';

/** Equal whatever the order of the attributes is. */
function expectSame(got: Element, wanted: Element) {
	if (!got.isEqualNode(wanted)) expect(got.innerHTML).toBe(wanted.innerHTML);
	expect(got.isEqualNode(wanted)).toBe(true);
}

function show(source: string, opts: RenderOptions = {}) {
	const root = document.createElement('div');
	document.body.replaceChildren(root);
	const enhance = vi.fn();
	const view = new RenderedView(root, enhance);
	const update = (text: string, o: RenderOptions = {}) => view.update(renderMarkdown(text, o));
	update(source, opts);
	const now = (text: string, o: RenderOptions = {}) => {
		const el = document.createElement('div');
		el.append(renderMarkdown(text, o));
		return el;
	};
	return { root, view, update, enhance, now };
}

const long = `# Plan for XYZ-3

Ask @Olga about AB-1, then XYZ-3, then *AB-2* and XYZ-4.

| No. | Task | Remark |
|---|---|---|
| 1 | XYZ-3 | first |
| 2 | AB-2 | second |

- [ ] XYZ-3
- [x] other

\`\`\`
XYZ-3
\`\`\`

![a](/a.png)
`;

describe('RenderedView', () => {
	it('touches nothing when nothing changed', async () => {
		const { root, update, enhance } = show(long, { projectKeys: ['AB'] });
		const seen = new MutationObserver(() => {});
		seen.observe(root, { childList: true, subtree: true, attributes: true, characterData: true });
		expect(update(long, { projectKeys: ['AB', 'NEW'] })).toBe(false);
		expect(seen.takeRecords()).toEqual([]);
		expect(enhance).toHaveBeenCalledOnce();
	});

	it('adds and removes links and mentions around the nodes that stay', () => {
		const { root, update, now } = show(long, { projectKeys: ['AB'] });
		const kept = [...root.querySelectorAll('h1, p, a, em, table, td, input, .md-code, .md-image')];
		const more = {
			projectKeys: ['AB', 'XYZ'],
			names: [{ name: 'olga', person: { id: 1, name: 'Olga' } }]
		};
		expect(update(long, more)).toBe(true);
		expectSame(root, now(long, more));
		expect(kept.every((el) => root.contains(el))).toBe(true);
		update(long, { projectKeys: ['AB'] });
		expectSame(root, now(long, { projectKeys: ['AB'] }));
		expect(kept.every((el) => root.contains(el))).toBe(true);
	});

	it('leaves alone what others added to the nodes', () => {
		const { root, update } = show(long);
		const heading = root.querySelector('h1')!;
		heading.id = 'plan';
		heading.append(Object.assign(document.createElement('a'), { className: 'anchor' }));
		root.querySelector('.md-table')!.classList.add('mine');
		root.querySelector('code')!.innerHTML = '<b>XYZ</b>-3';
		update(long.replace('| 1 |', '| a somewhat longer number |'), { projectKeys: ['XYZ'] });
		expect(heading.id).toBe('plan');
		expect(heading.lastElementChild).toHaveClass('anchor');
		expect(heading.firstElementChild).toHaveTextContent('Plan for XYZ-3'.slice(9));
		expect(root.querySelector('.md-table')).toHaveClass('mine');
		expect(root.querySelector('code b')).not.toBeNull();
	});

	it('changes one cell, one row or one item of a text', () => {
		const { root, update, now } = show(long);
		const [table, box] = [root.querySelector('table')!, root.querySelectorAll('input')[1]];
		const steps = [
			long.replace('second', 'changed'),
			long.replace('| 2 |', '| 1b | new | row |\n| 2 |'),
			long.replace('- [x] other', '- [ ] in between\n- [x] other'),
			long.replace('# Plan', 'A new start\n\n# Plan')
		];
		for (const text of steps) {
			update(text);
			expectSame(root, now(text));
			expect(root.contains(table)).toBe(true);
			expect(root.contains(box)).toBe(true);
		}
	});

	it('always ends with what a fresh rendering gives', () => {
		const blocks = [
			'# One\n\n', 'Two *three* AB-1\n\n', '- a\n- [ ] b\n  - c\n\n', '1. x\n2. y\n\n',
			'| a | b |\n|---|--:|\n| 1 | 2 |\n\n', '```js\nlet a\n```\n\n', '![p](/p.png) ![q](/q.png)\n\n',
			'![p](/p.png)\n\n', '> quote\n\n', 'Two *three*\n\n', 'Note[^1]\n\n[^1]: Foot\n\n', '---\n\n',
			'[![p](/p.png)](/x)\n\n', 'Serial 12345678901234567890ABC\n\n'
		]; // prettier-ignore
		let seed = 7;
		const pick = (n: number) => (seed = (seed * 48271) % 2147483647) % n;
		const { root, update, now } = show('start');
		for (let i = 0; i < 300; i++) {
			const text = Array.from({ length: 1 + pick(7) }, () => blocks[pick(blocks.length)]).join('');
			const opts = { projectKeys: pick(2) ? ['AB'] : [], interactive: !!pick(2) };
			update(text, opts);
			for (const box of root.querySelectorAll('input')) {
				expect(box.checked).toBe(box.defaultChecked);
				if (pick(2)) box.checked = !box.checked; // a click before the next version
			}
			expectSame(root, now(text, opts));
		}
	});

	it('keeps the note for a broken picture, and takes it away with the picture', () => {
		const { root, view, update } = show('![a](/a.png)\n\nXYZ-3');
		const note = document.createElement('span');
		note.className = 'note';
		view.swap(root.querySelector('button')!, note);
		update('![a](/a.png)\n\nXYZ-3', { projectKeys: ['XYZ'] });
		expect(root.contains(note)).toBe(true);
		update('![b](/b.png)\n\nXYZ-3');
		expect(root.contains(note)).toBe(false);
		expect(root.querySelectorAll('button')).toHaveLength(1);
	});

	it('keeps the selection when a word in it becomes a link', () => {
		const { root, update } = show('See XYZ-3 for more');
		const text = root.querySelector('p')!.firstChild!;
		const selection = document.getSelection()!;
		selection.setBaseAndExtent(text, 15, text, 1);
		update('See XYZ-3 for more', { projectKeys: ['XYZ'] });
		expect(root.querySelector('a')).not.toBeNull();
		expect(selection.toString()).toBe('ee XYZ-3 for m');
		expect(selection.anchorNode!.textContent).toBe(' for more');
	});
});

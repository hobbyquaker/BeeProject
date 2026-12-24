import { afterEach, describe, expect, it, vi } from 'vitest';
import type { WikiNode } from '$lib/api';
import { compareThree, diffRows, resolve, type Row } from './diff';
import { dropDraft, keepDraft, moveDraft, readDraft } from './drafts';
import { Folds } from './folds.svelte';
import { outline, slug } from './outline';
import { mediaMarkdown, newPageHref, snippetParts, titleParts } from './text';
import {
	ancestors,
	countBelow,
	findPages,
	followMove,
	indexTree,
	isWithin,
	moveNode,
	parentPath,
	placeFor
} from './tree';

const node = (path: string, title: string, children: WikiNode[] = []): WikiNode => ({
	path,
	title,
	children,
	updated_at: ''
});
const tree = [
	node('haus', 'Haus', [
		node('haus/heizung', 'Heizung', [node('haus/heizung/entlueften', 'Entlüften')]),
		node('haus/garten', 'Garten')
	]),
	node('kueche', 'Küche'),
	node('rezepte', 'Rezepte')
];
const index = indexTree(tree);
const outlineOf = (nodes: readonly WikiNode[]): string =>
	nodes.map((n) => n.title + (n.children.length ? `(${outlineOf(n.children)})` : '')).join(' ');

describe('tree', () => {
	it('knows paths', () => {
		expect(ancestors('a/b/c')).toEqual(['a', 'a/b']);
		expect(ancestors('a')).toEqual([]);
		expect(parentPath('a/b')).toBe('a');
		expect(parentPath('a')).toBe('');
		expect(isWithin('haus-2', 'haus')).toBe(false);
		expect(followMove('haus/heizung/x', 'haus/heizung', 'keller/heizung')).toBe('keller/heizung/x');
		expect(followMove('haus-2', 'haus', 'keller')).toBe('haus-2');
		expect(countBelow(tree[0])).toBe(3);
	});

	it('says where a page lands', () => {
		expect(placeFor(index, 'rezepte', 'kueche', 'before')).toEqual({
			parent_path: '',
			before_path: 'kueche'
		});
		expect(placeFor(index, 'kueche', 'rezepte', 'after')).toEqual({
			parent_path: '',
			before_path: null
		});
		expect(placeFor(index, 'rezepte', 'haus', 'inside')).toEqual({
			parent_path: 'haus',
			before_path: null
		});
		// Below an open page is its first subpage.
		expect(placeFor(index, 'rezepte', 'haus', 'after', true)).toEqual({
			parent_path: 'haus',
			before_path: 'haus/heizung'
		});
	});

	it('refuses places that make no sense', () => {
		expect(placeFor(index, 'haus', 'haus/garten', 'inside')).toBeNull();
		expect(placeFor(index, 'haus', 'haus', 'after')).toBeNull();
		expect(placeFor(index, 'kueche', 'haus', 'after')).toBeNull(); // is there already
		expect(placeFor(index, 'kueche', 'rezepte', 'before')).toBeNull();
		expect(placeFor(index, 'haus/garten', 'haus', 'inside')).toBeNull();
	});

	it('shows a move at once', () => {
		const inside = moveNode(tree, 'rezepte', { parent_path: 'haus', before_path: 'haus/garten' });
		expect(outlineOf(inside)).toBe('Haus(Heizung(Entlüften) Rezepte Garten) Küche');
		const out = moveNode(tree, 'haus/heizung', { parent_path: '', before_path: null });
		expect(outlineOf(out)).toBe('Haus(Garten) Küche Rezepte Heizung(Entlüften)');
		expect(outlineOf(tree)).toBe('Haus(Heizung(Entlüften) Garten) Küche Rezepte');
	});

	it('finds pages without accents and with umlauts written out', () => {
		const titles = (q: string) => findPages(index, q).map((e) => e.node.title);
		expect(titles('kuche')).toEqual(['Küche']);
		expect(titles('Kueche')).toEqual(['Küche']);
		expect(titles('entluf')).toEqual(['Entlüften']);
		expect(titles('e')[0]).toBe('Entlüften');
		expect(titles('xyz')).toEqual([]);
		expect(findPages(index, '', 2)).toHaveLength(2);
	});
});

const short = (rows: Row[]) =>
	rows.map((r) =>
		r.kind === 'gap'
			? `~${r.lines.length}`
			: r.kind === 'change'
				? r.parts
						.map((p) => ({ same: p.text, add: `{+${p.text}+}`, del: `{-${p.text}-}` })[p.kind])
						.join('')
				: { same: '  ', add: '+ ', del: '- ' }[r.kind] + r.text
	);

describe('diff', () => {
	it('shows changed words inside a line', () => {
		expect(short(diffRows('Der Druck soll 1,5 bar sein.', 'Der Druck soll 1,8 bar sein.'))).toEqual(
			['Der Druck soll 1,{-5-}{+8+} bar sein.']
		);
	});
	it('shows new, gone and unlike lines as whole lines', () => {
		expect(short(diffRows('a\nweg', 'a\nneu hier'))).toEqual(['  a', '- weg', '+ neu hier']);
		expect(short(diffRows('', 'eins\nzwei'))).toEqual(['+ eins', '+ zwei']);
	});
	it('folds what did not change', () => {
		const lines = Array.from({ length: 20 }, (_, i) => `Zeile ${i}`);
		const next = lines.toSpliced(10, 1, 'ganz anders');
		expect(short(diffRows(lines.join('\n'), next.join('\n')))).toEqual([
			'~8',
			'  Zeile 8',
			'  Zeile 9',
			'- Zeile 10',
			'+ ganz anders',
			'  Zeile 11',
			'  Zeile 12',
			'~7'
		]);
	});
	it('loses nothing', () => {
		const before = 'eins\n\nzwei drei\nvier';
		const after = 'null\neins\nzwei drei vier\n\nfünf';
		const side = (kind: 'add' | 'del') =>
			diffRows(before, after)
				.flatMap((r) => {
					if (r.kind === 'gap') return r.lines;
					if (r.kind === 'change')
						return r.parts
							.filter((p) => p.kind === 'same' || p.kind === kind)
							.map((p) => p.text)
							.join('');
					return r.kind === 'same' || r.kind === kind ? r.text : [];
				})
				.join('\n');
		expect(side('del')).toBe(before);
		expect(side('add')).toBe(after);
	});
});

describe('three versions', () => {
	const base = 'eins\n\nzwei\n\ndrei';
	it('takes over what only one side changed', () => {
		const s = compareThree(base, 'EINS\n\nzwei\n\ndrei', 'eins\n\nzwei\n\nDREI\nvier');
		expect(s.every((x) => x.kind === 'agreed')).toBe(true);
		expect(resolve(s, [])).toBe('EINS\n\nzwei\n\nDREI\nvier');
	});
	it('asks where both changed the same', () => {
		const s = compareThree(base, 'eins\n\nmeins\n\ndrei', 'eins\n\nihrs\n\nDREI');
		expect(s.filter((x) => x.kind === 'conflict')).toEqual([
			{ kind: 'conflict', base: ['zwei'], mine: ['meins'], theirs: ['ihrs'] }
		]);
		expect(resolve(s, ['mine'])).toBe('eins\n\nmeins\n\nDREI');
		expect(resolve(s, ['theirs'])).toBe('eins\n\nihrs\n\nDREI');
		expect(resolve(s, [])).toBe('eins\n\nmeins\n\nihrs\n\nDREI');
	});
	it('treats touching changes as one, and the same change as none', () => {
		const touching = compareThree('a\nb', 'A\nb', 'a\nB');
		expect(touching).toEqual([
			{ kind: 'conflict', base: ['a', 'b'], mine: ['A', 'b'], theirs: ['a', 'B'] }
		]);
		expect(resolve(compareThree('a\nb', 'x\nb', 'x\nb'), [])).toBe('x\nb');
	});
	it('keeps the points of a list together when both stay', () => {
		const s = compareThree('- a\n- b', '- x\n- b', '- y\n- b');
		expect(resolve(s, ['both'])).toBe('- x\n- y\n- b');
	});
	it('handles removing against changing, and an empty start', () => {
		const s = compareThree('a\n\nb', 'a', 'a\n\nB');
		expect(resolve(s, ['mine'])).toBe('a');
		expect(resolve(s, ['theirs'])).toBe('a\n\nB');
		expect(resolve(compareThree('', 'x', 'y'), ['both'])).toBe('x\n\ny');
	});
});

describe('texts', () => {
	it('splits a snippet at its marks and never makes HTML of it', () => {
		expect(snippetParts('…der \u0002Druck\u0003 <b>an</b> \u0002der\u0003')).toEqual([
			{ text: '…der ', hit: false },
			{ text: 'Druck', hit: true },
			{ text: ' <b>an</b> ', hit: false },
			{ text: 'der', hit: true }
		]);
		expect(snippetParts('ab \u0002offen')).toEqual([
			{ text: 'ab ', hit: false },
			{ text: 'offen', hit: true }
		]);
	});
	it('marks the query in a title', () => {
		expect(titleParts('Heizung (alt)', 'heiz (')).toEqual([
			{ text: 'Heiz', hit: true },
			{ text: 'ung (alt)', hit: false }
		]);
	});
	it('writes the markdown of a file', () => {
		const file = { url: '/api/v1/wiki/media/x.png', filename: 'Typ [1].png', is_image: true };
		expect(mediaMarkdown(file)).toBe('![Typ \\[1\\]](/api/v1/wiki/media/x.png)');
		expect(mediaMarkdown({ ...file, filename: 'a.pdf', is_image: false })).toBe(
			'[a.pdf](/api/v1/wiki/media/x.png)'
		);
	});
	it('opens the form the palette opens', () => {
		expect(newPageHref()).toBe('/wiki?new');
		expect(newPageHref('haus', 'Öl & Gas')).toBe('/wiki?new&parent=haus&title=%C3%96l+%26+Gas');
	});
});

describe('outline', () => {
	it('names headings, twice the same', () => {
		const root = document.createElement('div');
		root.innerHTML =
			'<div class="md"><h2>Größe & Maß</h2><h3>Teil</h3><h3>Teil</h3><h2> </h2><ul><li><h2>nicht</h2></li></ul></div>';
		const found = outline(root);
		expect(found).toEqual([
			{ id: 'groesse-mass', text: 'Größe & Maß', depth: 0 },
			{ id: 'teil', text: 'Teil', depth: 1 },
			{ id: 'teil-2', text: 'Teil', depth: 1 }
		]);
		expect(outline(root)).toEqual(found);
		expect(slug('???')).toBe('abschnitt');
	});
});

describe('folds', () => {
	afterEach(() => localStorage.clear());
	/** The tree of somebody, as after a reload. */
	const folds = (user = 1) => {
		const f = new Folds();
		f.use(user);
		return f;
	};

	it('has everything open, also pages it has never seen', () => {
		expect(folds().isOpen('haus')).toBe(true);
		expect(folds().isOpen('neu/neuer')).toBe(true);
	});
	it('remembers what was folded, for each user', () => {
		folds().setOpen('haus', false);
		expect(folds().isOpen('haus')).toBe(false);
		expect(folds().isOpen('haus/heizung')).toBe(true);
		expect(folds(2).isOpen('haus')).toBe(true);
		folds().setOpen('haus', true);
		expect(folds().isOpen('haus')).toBe(true);
	});
	it('starts open for those who had the old, folded tree', () => {
		localStorage.setItem('bee.wiki.open', '["haus/heizung"]');
		expect(folds().isOpen('haus')).toBe(true);
		expect(localStorage.getItem('bee.wiki.open')).toBeNull();
	});
	it('survives broken data', () => {
		localStorage.setItem('bee.wiki.folded.1', '{oops');
		expect(folds().isOpen('haus')).toBe(true);
		localStorage.setItem('bee.wiki.folded.1', '[1, "haus"]');
		expect(folds().isOpen('haus')).toBe(false);
	});
	it('opens the way to the page being read, without forgetting that it was folded', () => {
		const f = folds();
		f.setOpen('haus', false);
		f.setOpen('haus/heizung', false);
		f.reveal('haus/heizung/entlueften');
		expect([f.isOpen('haus'), f.isOpen('haus/heizung')]).toEqual([true, true]);
		expect(folds().isOpen('haus')).toBe(false);
		// Folding it once more works, and opening it by hand is remembered.
		f.setOpen('haus', false);
		expect(f.isOpen('haus')).toBe(false);
		f.setOpen('haus', true);
		expect(folds().isOpen('haus')).toBe(true);
	});
	it('folds and opens everything', () => {
		const f = folds();
		f.foldAll(index, 'haus/garten');
		expect([f.isOpen('haus'), f.isOpen('haus/heizung')]).toEqual([true, false]);
		expect(folds().isOpen('haus')).toBe(false);
		expect(folds().isOpen('neu')).toBe(true);
		f.openAll();
		expect(f.isOpen('haus/heizung')).toBe(true);
		expect(folds().isOpen('haus')).toBe(true);
	});
	it('follows a page to its new path', () => {
		const f = folds();
		f.setOpen('haus/heizung', false);
		f.followed('haus', 'keller');
		expect(f.isOpen('haus/heizung')).toBe(true);
		expect(folds().isOpen('keller/heizung')).toBe(false);
	});
	it('forgets a page without subpages, so that a new one below it is in sight', () => {
		const f = folds();
		f.setOpen('kueche', false);
		f.setOpen('haus', false);
		f.tidy(index);
		expect([folds().isOpen('kueche'), folds().isOpen('haus')]).toEqual([true, false]);
	});
});

describe('drafts', () => {
	afterEach(() => {
		localStorage.clear();
		vi.useRealTimers();
	});
	const draft = { title: 'T', body: 'B', note: '', base: null };
	it('keeps, moves and forgets', () => {
		keepDraft('haus', draft);
		moveDraft('haus', 'keller');
		expect(readDraft('haus')).toBeNull();
		expect(readDraft('keller')).toMatchObject(draft);
		dropDraft('keller');
		expect(readDraft('keller')).toBeNull();
	});
	it('does not come back after two months, nor from broken data', () => {
		vi.useFakeTimers();
		keepDraft('haus', draft);
		vi.advanceTimersByTime(61 * 86_400_000);
		expect(readDraft('haus')).toBeNull();
		localStorage.setItem('bee.wiki.draft.0.x', '{oops');
		expect(readDraft('x')).toBeNull();
	});
});

import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import type { ShoppingGroup, ShoppingItem, Status, TaskSummary, TodoNext } from '$lib/api';
import { i18n } from '$lib/i18n/index.svelte';
import { outdated, strategyFor } from '../../../service-worker/strategy';
import { barPad, barScroll, place } from './bar';
import { columnsIn } from './board.svelte';
import { captureStatus } from './capture.svelte';
import { hiddenByKeyboard, isTextField } from './device.svelte';
import {
	areaOf,
	besideView,
	layoutRedirect,
	phoneView,
	PROJECT_VIEWS,
	sameInBoth,
	SHARED_VIEWS,
	toDesktop,
	toPhone,
	wikiPage
} from './layout';
import { phone } from './phone.svelte';
import { shortReason } from './reason';
import { resist, Swipe, swipeable, type Direction } from './swipe';
import { plan } from './trip';
import { isKeyboard, isLow, isLying } from '$lib/stores/screen.svelte';
import manifestDe from '../../../../static/manifest.de.webmanifest?raw';
import manifestEn from '../../../../static/manifest.webmanifest?raw';

const at = (path: string) => new URL(path, 'https://bee.example');

describe('layout', () => {
	it('knows the phone address of every page of a project', () => {
		expect(toPhone(at('/'))).toBe('/m');
		expect(toPhone(at('/p/BAD/board?task=BAD-6#x'))).toBe('/m/BAD/board?task=BAD-6#x');
		expect(toPhone(at('/p/BAD/settings?section=labels'))).toBe('/m/BAD/settings?section=labels');
		expect(toPhone(at('/t/bad-12'))).toBe('/m/BAD/todo?task=BAD-12');
		expect(toPhone(at('/all/board?task=BAD-6'))).toBe('/m/all/board?task=BAD-6');
		expect(toPhone(at('/all'))).toBe('/m/all');
	});
	it('leaves pages without a phone version alone', () => {
		for (const path of ['/wiki/haus', '/login', '/m/BAD/todo', '/p/BAD/unknown', '/t/nonsense'])
			expect(toPhone(at(path))).toBeNull();
	});
	it('keeps the addresses of the wiki and of the own settings, whose frame alone changes', () => {
		for (const path of [
			'/wiki',
			'/wiki/haus/heizung?edit',
			'/wiki?new',
			'/settings#notifications',
			'/admin#mail'
		]) {
			expect(sameInBoth(at(path).pathname)).toBe(true);
			for (const phone of [true, false]) expect(layoutRedirect(at(path), phone)).toBeNull();
		}
		for (const path of [
			'/wikipedia',
			'/administer',
			'/m/WIKI/todo',
			'/p/BAD/wiki',
			'/p/BAD/settings'
		])
			expect(sameInBoth(at(path).pathname)).toBe(false);
	});
	it('leads a phone link to the same page on the desktop', () => {
		expect(toDesktop(at('/m'))).toBe('/');
		expect(toDesktop(at('/m?to=shopping'))).toBe('/');
		expect(toDesktop(at('/m/projects'))).toBe('/');
		expect(toDesktop(at('/m/all/todo?who=me'))).toBe('/all/todo?who=me');
		expect(toDesktop(at('/m/all/more'))).toBe('/all/board');
		expect(toDesktop(at('/m/all'))).toBe('/all/todo');
		expect(toDesktop(at('/m/more'))).toBe('/');
		expect(toDesktop(at('/m/BAD'))).toBe('/p/BAD/todo');
		expect(toDesktop(at('/m/BAD/shopping?task=BAD-6'))).toBe('/p/BAD/shopping?task=BAD-6');
		expect(toDesktop(at('/m/BAD/more'))).toBe('/p/BAD/board');
		expect(toDesktop(at('/p/BAD/board'))).toBeNull();
		expect(toDesktop(at('/movies'))).toBeNull();
	});
	it('never sends a page back and forth', () => {
		for (const path of ['/', '/p/BAD/todo?who=me', '/t/BAD-1', '/m', '/m/BAD/more', '/m/projects'])
			for (const phone of [true, false]) {
				const to = layoutRedirect(at(path), phone);
				if (to) expect(layoutRedirect(at(to), phone)).toBeNull();
			}
	});
	it('names the view of a phone address', () => {
		expect(phoneView('/m/BAD/more')).toBe('more');
		expect(phoneView('/m/projects')).toBeNull();
	});
});

describe('areas and views', () => {
	it('knows the area of every page', () => {
		const areas = {
			project: ['/m', '/m/projects', ...PROJECT_VIEWS.map((v) => `/m/BAD/${v}`)],
			wiki: ['/wiki', '/wiki/haus/heizung', '/wiki/_search'],
			more: [
				'/m/more',
				'/m/BAD/more',
				'/m/BAD/notifications',
				'/m/BAD/settings',
				'/settings',
				'/admin'
			]
		};
		for (const [area, paths] of Object.entries(areas))
			for (const path of paths) expect([path, areaOf(path)]).toEqual([path, area]);
	});
	it('has every view of a project in the bar, the settings apart', () => {
		expect([...PROJECT_VIEWS, 'settings'].sort()).toEqual([...SHARED_VIEWS].sort());
	});
	it('goes from view to view and stops at the ends', () => {
		expect(besideView('shopping', -1)).toBe('board');
		expect(besideView('shopping', 1)).toBe('decisions');
		expect(besideView('todo', -1)).toBeNull();
		expect(besideView('contractors', 1)).toBeNull();
	});
	it('tells a page of the wiki from its overview and tools', () => {
		expect(wikiPage('/wiki/haus/k%C3%BCche/')).toBe('haus/küche');
		for (const path of ['/wiki', '/wiki/', '/wiki/_search', '/m/BAD/todo'])
			expect(wikiPage(path)).toBeNull();
	});
	it('remembers the last view of each project', () => {
		expect(phone.lastView('BAD')).toBe('todo');
		phone.rememberView('BAD', 'shopping');
		phone.rememberView('OG', 'timeline');
		expect(phone.lastView('bad')).toBe('shopping');
		expect(phone.lastView('OG')).toBe('timeline');
		localStorage.removeItem('bee.phone.views');
	});
});

describe('the bar of the views', () => {
	/** German, the number of open decisions behind the fourth. */
	const words = [72, 42, 74, 90, 64, 116, 94].map((word, n) => ({
		word,
		width: word + (n === 3 ? 24 : 0)
	}));
	it('shows the current view whole, and a word is cut at the edge while there is more', () => {
		for (let room = 320; room <= 460; room += 2) {
			const items = place(words, 8, barPad(words, 8, room));
			const end = (n: number) => items[n].left + items[n].width + 2 * items[n].pad;
			for (const [n, item] of items.entries()) {
				const x = barScroll(items, n, room);
				expect(x).toBeLessThanOrEqual(item.left);
				expect(x + room).toBeGreaterThanOrEqual(end(n));
				const cut = items.some((i) => {
					const seen = x + room - i.left - i.pad;
					return seen > 12 && seen < i.word - 6;
				});
				if (x < end(6) + 8 - room) expect([room, n, cut]).toEqual([room, n, true]);
			}
		}
	});
	it('stays put where everything fits', () => {
		expect(barPad(words, 8, 1000)).toBe(12);
		expect(barScroll(place(words, 8, 12), 6, 1000)).toBe(0);
		expect(barScroll([], 0, 360)).toBe(0);
	});
});

describe('the two manifests of the installed app', () => {
	const [en, de] = [manifestEn, manifestDe].map((m) => JSON.parse(m));
	const shortcuts = (m: { shortcuts: { name: string; url: string }[] }) => m.shortcuts;
	it('differ in their language only', () => {
		const same = (m: Record<string, unknown>) => ({
			...m,
			lang: '',
			description: '',
			shortcuts: shortcuts(m as never).map((s) => s.url)
		});
		expect(same(de)).toEqual(same(en));
		expect([en.lang, de.lang]).toEqual(['en', 'de']);
	});
	it('name the shortcuts, which lead to a page of the phone', () => {
		expect(shortcuts(en).map((s) => s.name)).toEqual(['To do', 'Shopping', 'Wiki']);
		expect(shortcuts(de).map((s) => s.name)).toEqual(['Aufgaben', 'Einkaufen', 'Wiki']);
	});
});

describe('Swipe', () => {
	const both = { width: 360, can: () => true };
	it('is a scroll when the finger goes down', () => {
		const s = new Swipe(both);
		expect(s.move(8, 14)).toBe(false);
		expect(s.axis).toBe('y');
		expect(s.move(200, 20)).toBe(false);
		expect(s.armed).toBeNull();
	});
	it('waits before it decides, then follows and arms', () => {
		const s = new Swipe(both);
		expect(s.move(5, 2)).toBe(false);
		expect(s.axis).toBeNull();
		expect(s.move(60, 5)).toBe(true);
		expect(s.armed).toBeNull();
		s.move(120, 5);
		expect(s.armed).toBe('right');
		s.move(-120, 5);
		expect(s.armed).toBe('left');
		s.move(-20, 5);
		expect(s.armed).toBeNull();
	});
	it('gives only a little where there is nothing to do', () => {
		const s = new Swipe({ width: 360, can: (d) => d === 'left' });
		s.move(300, 0);
		expect(s.offset).toBeLessThan(40);
		expect(s.armed).toBeNull();
	});
	it('pulls ever less', () => {
		expect(resist(-5)).toBe(0);
		expect(resist(100)).toBeLessThan(100);
		expect(resist(1000)).toBeLessThanOrEqual(110);
	});
});

describe('swipeable', () => {
	let node: HTMLElement;
	let ends: (Direction | null)[];
	let clicks: number;
	let off: void | (() => void);
	const fire = (type: string, x: number, y: number, more: object = {}) => {
		const e = new MouseEvent(type, { bubbles: true, cancelable: true, clientX: x, clientY: y });
		Object.assign(e, { pointerId: 1, isPrimary: true, pointerType: 'touch', ...more });
		node.firstElementChild!.dispatchEvent(e);
	};
	beforeEach(() => {
		node = document.createElement('div');
		node.innerHTML = '<a>row</a>';
		document.body.append(node);
		Object.defineProperty(node, 'clientWidth', { value: 360 });
		node.setPointerCapture = vi.fn();
		ends = [];
		clicks = 0;
		off = swipeable({ can: () => true, onmove: () => {}, onend: (d) => ends.push(d) })(node);
		node.addEventListener('click', () => clicks++);
	});
	afterEach(() => {
		off?.();
		node.remove();
	});

	it('acts on a swipe and swallows its click, but not the next tap', () => {
		fire('pointerdown', 100, 50);
		fire('pointermove', 180, 52);
		fire('pointermove', 260, 52);
		fire('pointerup', 260, 52);
		fire('click', 260, 52);
		expect(ends).toEqual(['right']);
		expect(clicks).toBe(0);
		fire('pointerdown', 100, 50);
		fire('pointerup', 100, 50);
		fire('click', 100, 50);
		expect(clicks).toBe(1);
	});
	it('puts it back when the browser takes the finger over', () => {
		fire('pointerdown', 100, 50);
		fire('pointermove', 260, 52);
		fire('pointercancel', 0, 0);
		expect(ends).toEqual([null]);
	});
	it('leaves the mouse and the edge of the screen alone', () => {
		fire('pointerdown', 100, 50, { pointerType: 'mouse' });
		fire('pointermove', 260, 52);
		fire('pointerup', 260, 52);
		fire('pointerdown', 6, 50);
		fire('pointermove', 260, 52);
		fire('pointerup', 260, 52);
		expect(ends).toEqual([]);
	});
});

const task = (id: number, more: Partial<TaskSummary> = {}) =>
	({ id, ref: `BAD-${id}`, title: `Task ${id}`, status_category: 'ready', ...more }) as TaskSummary;

describe('shortReason', () => {
	beforeEach(() => i18n.set('en'));
	const entry = (more: Partial<TodoNext>) =>
		({
			task: task(1),
			effective_priority: 'medium',
			boosted_by: null,
			unblocks_count: 0,
			parent: null,
			commission_action: null,
			...more
		}) as TodoNext;
	it('names the waiting task by its title, not by its number', () => {
		const line = shortReason(
			entry({ effective_priority: 'urgent', boosted_by: task(9, { title: 'Tile the $& floor' }) })
		);
		expect(line).toBe('Urgent, because “Tile the $& floor” is waiting for it');
	});
	it('has only the ref of a task one may not see', () => {
		const line = shortReason(
			entry({ effective_priority: 'high', boosted_by: { id: 9, ref: 'GEH-1', restricted: true } })
		);
		expect(line).toContain('GEH-1');
	});
	it('is empty when there is nothing to say', () => {
		expect(shortReason(entry({ task: task(1, { status_category: 'active' }) }))).toBe('');
	});
});

describe('plan (the shopping trip)', () => {
	const item = (id: number, vendor: string | null, state = 'open', cents: number | null = 100) =>
		({
			id,
			vendor,
			state,
			total_cents: cents,
			bought_at: state === 'bought' ? `2026-01-0${id}` : null
		}) as ShoppingItem;
	const groups = [
		{ task: task(1), next: true, items: [item(1, 'Obi'), item(2, null, 'open', null)] },
		{ task: task(2), next: false, items: [item(3, 'Obi', 'bought'), item(4, 'Ikea', 'ordered')] },
		{ task: task(3), next: false, items: [item(5, 'Obi', 'bought'), item(6, 'Obi')] }
	] as ShoppingGroup[];
	const none = new Set<number>();
	const ids = (list: { item: ShoppingItem }[]) => list.map((e) => e.item.id);

	it('groups what is left by shop, things without a shop last', () => {
		const trip = plan(groups, { by: 'shop', vendor: null, keep: none });
		expect(trip.groups.map((g) => [g.title, ids(g.entries)])).toEqual([
			['Obi', [1, 6]],
			[null, [2]]
		]);
		expect(trip.left).toEqual({ cents: 200, count: 3, unpriced: 1 });
		expect(ids(trip.ordered)).toEqual([4]);
		expect(ids(trip.bought)).toEqual([5, 3]);
	});
	it('keeps what was ticked on this trip in its place, once', () => {
		const trip = plan(groups, { by: 'task', vendor: 'Obi', keep: new Set([3]) });
		expect(trip.groups.map((g) => ids(g.entries))).toEqual([[1], [3], [6]]);
		expect(trip.left.count).toBe(2);
		expect(ids(trip.bought)).toEqual([5]);
		expect(trip.ordered).toEqual([]);
	});
});

describe('capture and device', () => {
	it('puts a new task where "To do" shows it', () => {
		const s = (id: number, category: string) => ({ id, category }) as Status;
		expect(captureStatus([s(1, 'backlog'), s(2, 'ready')])?.id).toBe(2);
		expect(captureStatus([s(1, 'backlog'), s(3, 'done')])?.id).toBe(1);
		expect(captureStatus([])).toBeUndefined();
	});
	it('tells a keyboard from a browser bar', () => {
		expect(hiddenByKeyboard(844, { height: 508, offsetTop: 0 })).toBe(336);
		expect(hiddenByKeyboard(844, { height: 508, offsetTop: 100 })).toBe(236);
		expect(hiddenByKeyboard(844, { height: 780, offsetTop: 0 })).toBe(0);
	});
	it('knows a text field', () => {
		const el = (html: string) => {
			const d = document.createElement('div');
			d.innerHTML = html;
			return d.firstElementChild;
		};
		expect(isTextField(el('<input>'))).toBe(true);
		expect(isTextField(el('<textarea></textarea>'))).toBe(true);
		expect(isTextField(el('<input type="radio">'))).toBe(false);
		expect(isTextField(el('<button></button>'))).toBe(false);
	});
});

describe('a phone on its side', () => {
	const size = (width: number, height: number) => ({ width, height });
	it('goes by the size of the screen', () => {
		for (const s of [size(568, 320), size(667, 375), size(844, 390), size(956, 440)])
			expect(isLying(s)).toBe(true);
		// Upright phones, one of them with the keyboard open; small tablets; a small window.
		for (const s of [
			size(390, 844),
			size(412, 380),
			size(600, 960),
			size(960, 600),
			size(700, 620)
		])
			expect(isLying(s)).toBe(false);
	});
	it('does not take the keyboard for a turn', () => {
		const tablet = size(1024, 768);
		const typing = size(1024, 420);
		expect(isLow(typing)).toBe(true);
		expect(isKeyboard(tablet, typing, true)).toBe(true);
		expect(isKeyboard(tablet, typing, false)).toBe(false);
		// Turned with the keyboard open, and the keyboard closing.
		expect(isKeyboard(size(390, 500), size(844, 200), true)).toBe(false);
		expect(isKeyboard(typing, tablet, true)).toBe(false);
	});
	it('shows two or three columns by the width, and a bit of the next', () => {
		const at = (room: number, of = 5) => columnsIn(room, of).count;
		// The screen without the rail (69 px): 568, 667, 844, 932 px; 844 px between two notches.
		expect([499, 598, 775, 863, 681].map((room) => at(room))).toEqual([2, 2, 3, 3, 3]);
		expect(columnsIn(620, 5).width).toBe(300);
		// All of them fit: no rest to hint at.
		expect(columnsIn(620, 2)).toEqual({ count: 2, width: 310 });
		expect(at(800, 1)).toBe(1);
	});
});

describe('service worker', () => {
	const origin = 'https://bee.example';
	const known = new Set(['/icon-192.png']);
	const of = (path: string, mode = 'cors', method = 'GET') =>
		strategyFor({ method, mode, url: new URL(path, origin) }, origin, known);
	it('never touches data and the sign-in', () => {
		for (const path of [
			'/api/v1/me',
			'/api/v1/events',
			'/auth/login',
			'/auth/callback?code=1',
			'/calendar/x.ics'
		]) {
			expect(of(path)).toBe('pass');
			expect(of(path, 'navigate')).toBe('pass');
		}
		expect(of('/m/BAD/todo', 'navigate', 'POST')).toBe('pass');
		expect(of('https://www.obi.de/x', 'navigate')).toBe('pass');
	});
	it('takes pages from the server and the app’s parts from the cache', () => {
		expect(of('/m/BAD/todo', 'navigate')).toBe('page');
		expect(of('/icon-192.png')).toBe('asset');
		expect(of('/_app/immutable/chunks/abc.js')).toBe('asset');
		expect(of('/_app/version.json')).toBe('pass');
	});
	it('keeps the version before the current one', () => {
		expect(outdated(['bee-1', 'bee-2', 'other', 'bee-3'], 'bee-', 'bee-3')).toEqual(['bee-1']);
		expect(outdated(['bee-3'], 'bee-', 'bee-3')).toEqual([]);
	});
});

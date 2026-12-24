import { render } from '@testing-library/svelte';
import { flushSync } from 'svelte';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import type { RestrictedTask, TaskSummary } from '$lib/api';
import { createMock, type Mock } from '$lib/dev/mock';
import { i18n } from '$lib/i18n/index.svelte';
import { tasks } from '$lib/stores/tasks.svelte';
import TaskTitle from './TaskTitle.svelte';
import { fullTitle, MIN_PARENT_CHARS, parentPart, shortenParent, titleOf } from './title';

let mock: Mock;
let room: TaskSummary;
let sub: TaskSummary;

beforeEach(() => {
	mock = createMock();
	vi.stubGlobal('fetch', mock.fetch);
	tasks.reset();
	i18n.set('de');
	room = { ...mock.data.tasks[0], id: 9001, ref: 'HAUS-1', title: 'Gästezimmer', parent_id: null };
	sub = { ...room, id: 9002, ref: 'HAUS-2', title: 'Vorhänge montieren', parent_id: room.id };
});

describe('the name of a subtask as text', () => {
	it('puts the parent before the subtask', () => {
		expect(fullTitle(sub, room)).toBe('Gästezimmer: Vorhänge montieren');
	});

	it('is the plain title without a parent', () => {
		expect(fullTitle(room, null)).toBe('Gästezimmer');
		expect(fullTitle(sub, undefined)).toBe('Vorhänge montieren');
	});

	it('shows only the ref of a parent the viewer may not see', () => {
		const hidden: RestrictedTask = { id: 5, ref: 'GEHEIM-3', restricted: true };
		expect(parentPart(hidden)).toBe('GEHEIM-3');
		expect(fullTitle(sub, hidden)).toBe('GEHEIM-3: Vorhänge montieren');
		// Even if a title came along, it is not shown.
		expect(parentPart({ ...hidden, title: 'Überraschung' })).toBe('GEHEIM-3');
	});

	it('falls back to the ref of a parent without a title', () => {
		expect(parentPart({ ref: 'HAUS-1', title: '  ' })).toBe('HAUS-1');
	});

	it('shortens the parent part first and never the subtask', () => {
		const long = { ...room, title: 'Vorratskammer im Dachgeschoss' };
		// Fits: untouched.
		expect(fullTitle(sub, long, { max: 80 })).toBe(
			'Vorratskammer im Dachgeschoss: Vorhänge montieren'
		);
		// 32 characters: the parent gets what the subtask leaves.
		const cut = fullTitle(sub, long, { max: 32 });
		expect(cut).toBe('Vorratskamm…: Vorhänge montieren');
		expect(cut).toHaveLength(32);
		// Too little room even for the subtask: the parent keeps its minimum, the subtask is whole.
		const tight = fullTitle(sub, long, { max: 10 });
		expect(tight).toBe('Vorra…: Vorhänge montieren');
		expect(tight.endsWith(sub.title)).toBe(true);
	});

	it('keeps a short parent whole and leaves no space before the ellipsis', () => {
		expect(shortenParent('Bad', 'Fliesen legen', 5)).toBe('Bad');
		expect(shortenParent('Flur', 'x', 0)).toBe('Flur');
		expect(shortenParent('Im Bad oben', 'Fliesen', 0)).toBe('Im Ba…');
		expect(shortenParent('Keller unten', 'Fliesen', 17)).toBe('Keller…');
		expect(shortenParent('Gästezimmer', 'x', 0)).toHaveLength(MIN_PARENT_CHARS);
	});
});

describe('the parent from the task cache', () => {
	it('is used when it is there', () => {
		tasks.setMany([room, sub]);
		expect(titleOf(sub)).toBe('Gästezimmer: Vorhänge montieren');
		expect(titleOf(room)).toBe('Gästezimmer');
		// What the caller passes wins; null says "no prefix".
		expect(titleOf(sub, { ...room, title: 'Flur' })).toBe('Flur: Vorhänge montieren');
		expect(titleOf(sub, null)).toBe('Vorhänge montieren');
	});

	it('is fetched once when it is missing', async () => {
		const child = mock.data.tasks.find((t) => t.parent_id !== null)!;
		const parent = mock.data.tasks.find((t) => t.id === child.parent_id)!;
		const spy = vi.fn(mock.fetch);
		vi.stubGlobal('fetch', spy);
		expect(tasks.parentOf(child)).toBeUndefined();
		expect(tasks.parentOf(child)).toBeUndefined();
		await vi.waitFor(() => expect(tasks.parentOf(child)?.title).toBe(parent.title));
		expect(spy).toHaveBeenCalledTimes(1);
		expect(titleOf(child)).toBe(`${parent.title}: ${child.title}`);
	});

	it('leaves the title alone when the parent cannot be read', async () => {
		const orphan = { ...sub, parent_id: 424242 };
		const spy = vi.fn(mock.fetch);
		vi.stubGlobal('fetch', spy);
		await tasks.ensureParents([orphan, orphan]);
		expect(spy).toHaveBeenCalledTimes(1);
		expect(titleOf(orphan)).toBe('Vorhänge montieren');
		expect(tasks.parentOf(orphan)).toBeUndefined();
		expect(spy).toHaveBeenCalledTimes(1);
	});
});

describe('TaskTitle', () => {
	beforeEach(() => tasks.setMany([room, sub]));

	it('shows "Parent: Subtask" for a subtask and the title for a task', () => {
		const a = render(TaskTitle, { task: sub });
		expect(a.container.textContent?.replace(/\s+/g, ' ').trim()).toBe(
			'Gästezimmer: Vorhänge montieren'
		);
		// Exactly this text, in every mode: it is what a screen reader and the clipboard get.
		expect(a.container.querySelector('.tt-line')?.textContent).toBe(
			'Gästezimmer: Vorhänge montieren'
		);
		const wrapped = render(TaskTitle, { task: sub, wrap: true, cap: true });
		expect(wrapped.container.querySelector('.tt-wrap')?.textContent).toBe(
			'Gästezimmer: Vorhänge montieren'
		);
		const b = render(TaskTitle, { task: room });
		expect(b.container.textContent?.trim()).toBe('Gästezimmer');
	});

	it('cuts a long parent, never the subtask, where lines are few', () => {
		tasks.patch(room.id, { title: 'Schlafzimmer im Dachgeschoss (Südseite)' });
		const view = render(TaskTitle, { task: sub, wrap: true, cap: true });
		expect(view.container.textContent?.trim()).toBe('Schlafzimmer im Dac…: Vorhänge montieren');
		view.unmount();
		const short = render(TaskTitle, { task: sub, wrap: true, cap: 8 });
		expect(short.container.textContent?.trim()).toBe('Schlafz…: Vorhänge montieren');
		short.unmount();
		// Without a cap the whole parent is there (a heading wraps, a line is cut by its width).
		const whole = render(TaskTitle, { task: sub, wrap: true });
		expect(whole.container.textContent?.trim()).toBe(
			'Schlafzimmer im Dachgeschoss (Südseite): Vorhänge montieren'
		);
	});

	it('shows no prefix inside the parent’s own context', () => {
		const view = render(TaskTitle, { task: sub, bare: true });
		expect(view.container.textContent?.trim()).toBe('Vorhänge montieren');
	});

	it('links the parent part and names the relation', () => {
		for (const wrap of [false, true]) {
			const view = render(TaskTitle, { task: sub, wrap, link: (ref: string) => `/t/${ref}` });
			const link = view.getByRole('link', { name: 'Teilaufgabe von Gästezimmer' });
			expect(link.getAttribute('href')).toBe('/t/HAUS-1');
			expect(link.textContent).toBe('Gästezimmer');
			view.unmount();
		}
	});

	it('follows the parent when it is renamed', () => {
		const view = render(TaskTitle, { task: sub, wrap: true });
		tasks.patch(room.id, { title: 'Flur' });
		flushSync();
		expect(view.container.textContent?.replace(/\s+/g, ' ').trim()).toBe(
			'Flur: Vorhänge montieren'
		);
	});

	it('shows only the ref of a restricted parent', () => {
		const view = render(TaskTitle, {
			task: sub,
			parent: { id: 5, ref: 'GEHEIM-3', restricted: true }
		});
		expect(view.container.textContent?.replace(/\s+/g, ' ').trim()).toBe(
			'GEHEIM-3: Vorhänge montieren'
		);
	});
});

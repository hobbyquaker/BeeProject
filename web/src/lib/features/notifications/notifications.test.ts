import { fireEvent, render, screen, waitFor } from '@testing-library/svelte';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import type { Notification } from '$lib/api';
import { createMock, type Mock } from '$lib/dev/mock';
import { i18n } from '$lib/i18n/index.svelte';
import { currentProject } from '$lib/stores/projects.svelte';
import { toast } from '$lib/stores/toasts.svelte';
import { goto, setUrl } from '../../../test/app-mocks';
import NotificationBell from './NotificationBell.svelte';
import { byDay, changeParts, notifications, sentence } from './notifications.svelte';

vi.mock('$app/state', async () => (await import('../../../test/app-mocks')).state);
vi.mock('$app/navigation', async () => (await import('../../../test/app-mocks')).navigation);

let mock: Mock;
let stop = () => {};
const note = (id: number, over: Partial<Notification> = {}): Notification => ({
	id,
	kind: 'assigned',
	task: { ...mock.data.tasks[0] },
	actor: mock.data.users[1],
	read: false,
	created_at: new Date().toISOString(),
	...over
});

beforeEach(() => {
	mock = createMock();
	vi.stubGlobal('fetch', mock.fetch);
	i18n.set('en');
	toast.clear();
	currentProject.clear();
	setUrl('/');
	goto.mockClear();
});
afterEach(() => stop());

async function connect(...list: Notification[]) {
	mock.data.notifications.push(...list);
	stop = notifications.connect();
	await waitFor(() => expect(notifications.loaded).toBe(true));
}

describe('byDay', () => {
	it('groups by day and joins comments of one person on one task', () => {
		const yesterday = new Date(Date.now() - 86_400_000).toISOString();
		const c = { kind: 'commented' as const };
		const days = byDay([
			note(6, c),
			note(5, c),
			note(4, { ...c, read: true }),
			note(3, { ...c, task: { ...mock.data.tasks[1] } }),
			note(2),
			note(1, { created_at: yesterday })
		]);
		expect(days.map((d) => d.label)).toEqual(['Today', 'Yesterday']);
		expect(days[0].rows.map((r) => r.ids)).toEqual([[6, 5], [4], [3], [2]]);
	});

	it('joins a day of changes to one task, whatever came in between', () => {
		const changed = (id: number, over: Partial<Notification> = {}) =>
			note(id, {
				kind: 'changed',
				activity: { kind: 'status_changed', data: { from: 'Ready', to: 'Done' } },
				...over
			});
		const [day] = byDay([
			changed(5),
			changed(4, { task: { ...mock.data.tasks[1] } }),
			note(3),
			changed(2, { actor: mock.data.users[2] }),
			changed(1, { read: true })
		]);
		expect(day.rows.map((r) => r.ids)).toEqual([[5, 2], [4], [3], [1]]);
		expect(
			changeParts(day.rows[0].all[1])
				.map((p) => p.text)
				.join('')
		).toBe('Flip Grashüpfer moved it from Ready to Done');
	});

	it('has a sentence without an actor', () => {
		expect(sentence({ kind: 'mentioned', actor: null })).toBe('Someone mentioned you');
	});
});

describe('notifications', () => {
	it('counts a new one once and shows a single toast that counts up', async () => {
		await connect();
		notifications.receive(note(1));
		notifications.receive(note(1));
		expect(notifications.unread).toBe(1);
		expect(toast.items).toHaveLength(1);
		notifications.receive(note(2));
		notifications.receive(note(3));
		expect(toast.items.map((x) => x.message)).toEqual(['3 new notifications']);
	});

	it('counts a change to a watched task without a toast', async () => {
		await connect();
		notifications.receive(note(1, { kind: 'changed' }));
		expect(notifications.unread).toBe(1);
		expect(toast.items).toHaveLength(0);
		notifications.receive(note(2));
		expect(toast.items.map((x) => x.message)).toEqual(['Willi Wachs gave you a task']);
	});

	it('does not announce what came while the line was down', async () => {
		await connect(note(1));
		mock.data.notifications.unshift(note(3), note(2));
		await notifications.load();
		expect(notifications.unread).toBe(3);
		expect(toast.items).toHaveLength(0);
	});

	it('keeps one that arrives while the list is loading', async () => {
		mock.data.notifications.push(note(1));
		stop = notifications.connect();
		mock.data.notifications.unshift(note(2));
		notifications.receive(note(2));
		await waitFor(() => expect(notifications.loaded).toBe(true));
		expect(notifications.items.map((n) => n.id)).toEqual([2, 1]);
		expect(notifications.unread).toBe(2);
	});

	it('is read when one is looking at the task already', async () => {
		await connect();
		const n = note(1);
		mock.data.notifications.push({ ...n });
		setUrl(`/p/BAD/board?task=${n.task.ref}`);
		notifications.receive(n);
		await waitFor(() => expect(mock.data.notifications[0].read).toBe(true));
		expect(notifications.unread).toBe(0);
		expect(toast.items).toHaveLength(0);
	});

	it('follows what another tab has read, once', async () => {
		await connect(note(3), note(2), note(1));
		notifications.applyRead([3]);
		notifications.applyRead([3]);
		expect(notifications.unread).toBe(2);
		expect(notifications.items.map((n) => n.read)).toEqual([true, false, false]);
		notifications.receive(note(4));
		expect(toast.items).toHaveLength(1);
		notifications.applyRead([1, 2, 3, 4]);
		expect(notifications.unread).toBe(0);
		expect(toast.items).toHaveLength(0);
	});

	it('does not count twice what it has read itself', async () => {
		await connect(note(2), note(1));
		const done = notifications.markRead(1);
		notifications.applyRead([1]);
		await done;
		expect(notifications.unread).toBe(1);
	});

	it('asks for the number when one was read that is not in the list', async () => {
		await connect(note(2), note(1));
		mock.data.notifications[0].read = true;
		notifications.applyRead([99]);
		await waitFor(() => expect(notifications.unread).toBe(1));
	});

	it('puts the count right again when the server refuses', async () => {
		await connect(note(1));
		vi.stubGlobal('fetch', (async (input, init) =>
			init?.method === 'POST'
				? new Response('{"error":{"code":"internal","message":""}}', { status: 500 })
				: mock.fetch(input, init)) as typeof fetch);
		const done = notifications.markRead(1);
		expect(notifications.unread).toBe(0);
		await done;
		await waitFor(() => expect(notifications.unread).toBe(1));
	});
});

describe('NotificationBell', () => {
	it('shows the number and the list, opens the task and marks it read', async () => {
		mock.data.notifications.push(note(2), note(1, { kind: 'commented', read: true }));
		render(NotificationBell);
		const bell = await screen.findByRole('button', { name: 'Notifications, 1 unread' });
		await fireEvent.click(bell);
		const row = await screen.findByRole('link', { name: /gave you a task/ });
		const ref = mock.data.tasks[0].ref;
		expect(row).toHaveAttribute('href', `/p/${ref.split('-')[0]}/board?task=${ref}`);
		await fireEvent.click(row);
		await waitFor(() => expect(goto).toHaveBeenCalled());
		expect(mock.data.notifications[0].read).toBe(true);
		expect(await screen.findByRole('button', { name: 'Notifications' })).toBeInTheDocument();
	});

	it('marks everything read', async () => {
		mock.data.notifications.push(note(2), note(1));
		render(NotificationBell);
		await fireEvent.click(await screen.findByRole('button', { name: /2 unread/ }));
		await fireEvent.click(await screen.findByRole('button', { name: 'Mark all as read' }));
		await waitFor(() => expect(mock.data.notifications.every((n) => n.read)).toBe(true));
	});
});

import { beforeEach, describe, expect, it, vi } from 'vitest';
import type { TaskSummary } from '$lib/api';
import { createMock, type Mock } from '$lib/dev/mock';
import { currentProject, projects } from './projects.svelte';
import { session } from './session.svelte';
import { tasks } from './tasks.svelte';
import { toast } from './toasts.svelte';

let mock: Mock;

beforeEach(() => {
	mock = createMock();
	vi.stubGlobal('fetch', mock.fetch);
	tasks.reset();
	projects.reset();
	currentProject.clear();
	session.expire();
	toast.clear();
});

const sample = (over: Partial<TaskSummary>): TaskSummary => ({
	...mock.data.tasks[0],
	...over
});

describe('session', () => {
	it('loads the signed-in user', async () => {
		expect(await session.load(true)).toMatchObject({ name: 'Maja Honig' });
		expect(session.status).toBe('authenticated');
		expect(session.isMe(1)).toBe(true);
	});

	it('is anonymous without a session and does not redirect', async () => {
		vi.stubGlobal('fetch', createMock({ signedIn: false }).fetch);
		expect(await session.load(true)).toBeNull();
		expect(session.status).toBe('anonymous');
	});

	it('still knows whose drafts to keep after it ended', async () => {
		await session.load(true);
		session.expire();
		expect(session.user).toBeNull();
		expect(session.ownerId).toBe(1);
	});

	it('stays signed in when signing out everywhere fails', async () => {
		await session.load(true);
		vi.stubGlobal('fetch', () => Promise.reject(new TypeError('offline')));
		await expect(session.logoutAll()).rejects.toMatchObject({ code: 'network' });
		expect(session.status).toBe('authenticated');
	});
});

describe('projects and currentProject', () => {
	it('lists the active projects by name', async () => {
		await projects.load();
		expect(projects.list.map((p) => p.key)).toEqual(['BAD', 'GAR', 'FEST']);
		expect(projects.byKey('bad')?.name).toBe('Badezimmer renovieren');
	});

	it('opens a project by key with statuses, labels and members', async () => {
		await currentProject.load('bad');
		expect(currentProject.project?.key).toBe('BAD');
		expect(currentProject.statuses).toHaveLength(5);
		expect(currentProject.users).toHaveLength(3);
		expect(currentProject.isOwner).toBe(true);
		expect(currentProject.canEdit).toBe(true);
		expect(currentProject.status(currentProject.statuses[2].id)?.name).toBe('Ready');
	});

	it('finds an archived project that is not in the list', async () => {
		mock.data.projects.find((p) => p.key === 'GAR')!.archived = true;
		await projects.load(true);
		expect(projects.byKey('GAR')).toBeUndefined();
		await currentProject.load('GAR');
		expect(currentProject.project?.archived).toBe(true);
	});

	it('reports an unknown key as not found', async () => {
		await currentProject.load('NOPE');
		expect(currentProject.notFound).toBe(true);
		expect(currentProject.project).toBeNull();
	});

	it('keeps only the latest of two overlapping loads', async () => {
		const first = currentProject.load('BAD');
		const second = currentProject.load('FEST');
		await Promise.all([first, second]);
		expect(currentProject.project?.key).toBe('FEST');
	});
});

describe('task cache', () => {
	it('loads a project with subtasks and answers queries', async () => {
		await currentProject.load('BAD');
		const id = currentProject.id!;
		await tasks.loadProject(id);
		expect(tasks.isLoaded(id)).toBe(true);
		const all = tasks.inProject(id);
		expect(all.length).toBe(mock.data.tasks.filter((t) => t.project_id === id).length);
		const parent = tasks.byRef('BAD-3')!;
		expect(tasks.subtasksOf(parent.id).map((t) => t.title)).toEqual([
			'Silikonfugen ziehen',
			'Abfluss anschließen'
		]);
		expect(parent.blocked).toBe(true);
	});

	it('never lets an older copy overwrite a newer one', () => {
		tasks.set(sample({ id: 1, title: 'new', updated_at: '2027-01-02T00:00:00Z' }));
		tasks.set(sample({ id: 1, title: 'old', updated_at: '2027-01-01T00:00:00Z' }));
		expect(tasks.get(1)?.title).toBe('new');
		tasks.set(sample({ id: 1, title: 'same time', updated_at: '2027-01-02T00:00:00Z' }));
		expect(tasks.get(1)?.title).toBe('same time');
	});

	it('patches optimistically and rolls back', () => {
		tasks.set(sample({ id: 1, priority: 'low' }));
		const undo = tasks.patch(1, { priority: 'urgent' });
		expect(tasks.get(1)?.priority).toBe('urgent');
		undo();
		expect(tasks.get(1)?.priority).toBe('low');
	});

	it('does not roll back over a newer server state', () => {
		tasks.set(sample({ id: 1, priority: 'low', updated_at: '2027-01-01T00:00:00Z' }));
		const undo = tasks.patch(1, { priority: 'urgent' });
		tasks.set(sample({ id: 1, priority: 'high', updated_at: '2027-01-03T00:00:00Z' }));
		undo();
		expect(tasks.get(1)?.priority).toBe('high');
	});

	it('updates through the API and rolls back when it fails', async () => {
		await currentProject.load('BAD');
		await tasks.loadProject(currentProject.id!);
		const task = tasks.byRef('BAD-1')!;
		const updated = await tasks.update(task.id, { priority: 'low' }, { priority: 'low' });
		expect(updated.priority).toBe('low');
		expect(tasks.get(task.id)?.priority).toBe('low');
		// a detail response is stored as a summary
		expect(tasks.get(task.id)).not.toHaveProperty('description');

		vi.stubGlobal(
			'fetch',
			vi.fn(
				async () => new Response('{"error":{"code":"forbidden","message":"no"}}', { status: 403 })
			)
		);
		await expect(
			tasks.update(task.id, { priority: 'urgent' }, { priority: 'urgent' })
		).rejects.toMatchObject({ code: 'forbidden' });
		expect(tasks.get(task.id)?.priority).toBe('low');
	});

	it('removes a task together with its subtasks', () => {
		tasks.set(sample({ id: 1 }));
		tasks.set(sample({ id: 2, parent_id: 1 }));
		tasks.set(sample({ id: 3 }));
		tasks.remove(1);
		expect(tasks.get(1)).toBeUndefined();
		expect(tasks.get(2)).toBeUndefined();
		expect(tasks.get(3)).toBeDefined();
	});
});

describe('toasts', () => {
	it('queues, translates errors and dismisses', () => {
		vi.useFakeTimers();
		const id = toast.success('Saved');
		toast.error(new Error('Broken'));
		expect(toast.items.map((t) => [t.kind, t.message])).toEqual([
			['success', 'Saved'],
			['error', 'Broken']
		]);
		toast.dismiss(id);
		expect(toast.items).toHaveLength(1);
		vi.advanceTimersByTime(7000);
		expect(toast.items).toHaveLength(0);
		vi.useRealTimers();
	});
});

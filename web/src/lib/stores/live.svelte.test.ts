import { flushSync } from 'svelte';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { api, type TaskSummary } from '$lib/api';
import { createMock, type Mock } from '$lib/dev/mock';
import { live } from './live.svelte';
import { currentProject, projects } from './projects.svelte';
import { tasks } from './tasks.svelte';

class FakeEventSource extends EventTarget {
	static last: FakeEventSource;
	onopen: (() => void) | null = null;
	onerror: (() => void) | null = null;
	constructor() {
		super();
		FakeEventSource.last = this;
	}
	close() {}
}

let mock: Mock;
let lists = 0;
const send = (type: string, data: object) =>
	FakeEventSource.last.dispatchEvent(new MessageEvent(type, { data: JSON.stringify(data) }));
const quiet = () => vi.advanceTimersByTimeAsync(1000);
/** How often the list of projects is asked for because of what `act` sends. */
async function asks(act: () => void): Promise<number> {
	const before = lists;
	act();
	await quiet();
	return lists - before;
}
const updated = (task: TaskSummary) => send('task.updated', { project_id: task.project_id, task });

beforeEach(async () => {
	vi.useFakeTimers();
	mock = createMock();
	lists = 0;
	vi.stubGlobal('EventSource', FakeEventSource);
	vi.stubGlobal('fetch', (input: RequestInfo | URL, init?: RequestInit) => {
		if (/\/projects(\?|$)/.test(String(input instanceof Request ? input.url : input))) lists++;
		return mock.fetch(input, init);
	});
	tasks.reset();
	projects.reset();
	currentProject.clear();
	void projects.load();
	live.start();
	FakeEventSource.last.onopen?.();
	await quiet();
});
afterEach(() => {
	live.stop();
	vi.useRealTimers();
	vi.unstubAllGlobals();
});

const open = (over: Partial<TaskSummary> = {}): TaskSummary => ({
	...mock.data.tasks[0],
	parent_id: null,
	status_category: 'ready',
	not_needed: null,
	...over
});

describe('the numbers of open tasks', () => {
	it('asks once for many events', async () => {
		const n = await asks(() => {
			for (let id = 900; id < 920; id++) updated(open({ id }));
			send('task.deleted', { project_id: 1, task_id: 900, parent_id: null });
			send('trash.changed', { project_id: 1 });
		});
		expect(n).toBe(1);
	});

	it('asks when a task starts or stops to count, not for other changes', async () => {
		const other = { chosen: null } as unknown as TaskSummary['not_needed'];
		await asks(() => updated(open()));
		expect(await asks(() => updated(open({ title: 'Another name' })))).toBe(0);
		expect(await asks(() => updated(open({ status_category: 'active' })))).toBe(0);
		expect(await asks(() => updated(open({ status_category: 'done' })))).toBe(1);
		expect(await asks(() => updated(open()))).toBe(1);
		expect(await asks(() => updated(open({ not_needed: other })))).toBe(1);
		expect(await asks(() => updated(open()))).toBe(1);
		expect(await asks(() => updated(open({ parent_id: 5 })))).toBe(1);
	});

	it('sees a change of its own, which the task cache already has', async () => {
		await asks(() => updated(open()));
		tasks.patch(open().id, { status_category: 'done' });
		expect(await asks(() => updated(open({ status_category: 'done' })))).toBe(1);
	});

	it('forgets what counted when the columns change', async () => {
		await asks(() => updated(open()));
		await asks(() => send('project.updated', { project_id: 1 }));
		expect(await asks(() => updated(open()))).toBe(1);
	});

	it('changes the number in the list and in the open project, and nothing else', async () => {
		await currentProject.load('BAD');
		const id = currentProject.id!;
		const before = projects.byId(id)!.open_task_count;
		let names = 0;
		const stop = $effect.root(() => {
			$effect(() => {
				if (projects.byId(id)!.name) names++;
			});
		});
		flushSync();
		const task = mock.data.tasks.find(
			(x) => x.project_id === id && x.parent_id === null && x.status_category !== 'done'
		)!;
		await api.tasks.remove(task.id);
		await asks(() => send('task.deleted', { project_id: id, task_id: task.id, parent_id: null }));
		flushSync();
		expect(projects.byId(id)!.open_task_count).toBe(before - 1);
		expect(currentProject.project!.open_task_count).toBe(before - 1);
		expect(names).toBe(1);
		stop();
	});
});

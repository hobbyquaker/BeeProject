import { beforeEach, describe, expect, it, vi } from 'vitest';
import type { Task } from '$lib/api';
import { ApiError } from '$lib/api/http';

vi.mock('$app/state', async () => (await import('../../../test/app-mocks')).state);
vi.mock('$app/navigation', async () => (await import('../../../test/app-mocks')).navigation);
const create = vi.hoisted(() => vi.fn());
vi.mock('$lib/api', async (original) => {
	const real = await original<typeof import('$lib/api')>();
	return { ...real, api: { ...real.api, tasks: { ...real.api.tasks, create } } };
});
vi.mock('$lib/stores/projects.svelte', () => ({ currentProject: { id: 1, statuses: [] } }));

import { capture } from './capture.svelte';

const saved = { id: 9, status_id: 20, subtasks: [], updated_at: '' } as unknown as Task;

describe('a task captured on the board', () => {
	beforeEach(() => create.mockReset().mockResolvedValue(saved));

	it('goes in front of the first card of the column chosen in the sheet', async () => {
		const created = vi.fn();
		capture.start(10, { before: (status) => status * 10, created });
		capture.title = ' Paint ';
		capture.statusId = 20;
		await capture.save(null);
		expect(create).toHaveBeenCalledExactlyOnceWith(
			1,
			expect.objectContaining({ title: 'Paint', status_id: 20, before_task_id: 200 })
		);
		expect(created).toHaveBeenCalledExactlyOnceWith(saved);
	});
	it('is created at the end if that card has just left the column', async () => {
		create.mockRejectedValueOnce(new ApiError(422, 'validation', '', { before_task_id: 'x' }));
		capture.start(10, { before: () => 5 });
		capture.title = 'Paint';
		await capture.save(null);
		expect(create).toHaveBeenCalledTimes(2);
		expect(create.mock.lastCall![1]).not.toHaveProperty('before_task_id');
	});
	it('goes to the end when it does not come from the board', async () => {
		capture.start(10);
		capture.title = 'Paint';
		await capture.save(null);
		expect(create.mock.lastCall![1].before_task_id).toBeNull();
	});
});

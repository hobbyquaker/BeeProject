import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { createMock } from '$lib/dev/mock';
import { api, auth, isRestricted, type TaskLink } from './index';

/** Records every request and answers with an empty object. */
function recorder() {
	const calls: { method: string; url: string; body: unknown }[] = [];
	vi.stubGlobal(
		'fetch',
		vi.fn(async (url: string, init: RequestInit) => {
			calls.push({
				method: init.method ?? 'GET',
				url,
				body: typeof init.body === 'string' ? JSON.parse(init.body) : init.body
			});
			return new Response('{}', { status: 200 });
		})
	);
	return calls;
}

afterEach(() => vi.unstubAllGlobals());

describe('endpoints follow the contract', () => {
	it('builds the paths, queries and bodies of docs/api.md', async () => {
		const calls = recorder();
		await api.tasks.list(3, { includeSubtasks: true, includeDone: false });
		await api.tasks.move(7, { status_id: 2, before_task_id: null });
		await api.tasks.addDependency(7, 9);
		await api.tasks.removeDependency(7, 9);
		await api.tasks.search('fliesen', { projectId: 3, limit: 5 });
		await api.tasks.byRef('BEE-42');
		await api.statuses.remove(4, 5);
		await api.statuses.reorder(3, [5, 4]);
		await api.projects.setMember(3, 8, 'viewer');
		await api.todo.get(3, { assignee: 'me' });
		await api.shopping.overview(3, { state: ['open', 'ordered'] });
		await api.shopping.move(11, null);
		await api.decisions.decide(12, 13, 'cheaper');
		await api.decisions.forProject(3, { state: 'all' });
		await api.decisions.reorderOptions(12, [2, 1]);
		await api.commissions.update(14, { paid: true, final_cents: 185000 });
		await api.commissions.overview(3);
		await api.contractors.list({ q: 'elektro' });
		await api.projects.costs(3);
		await api.notifications.markAllRead();
		await auth.devLogin('maja@example.org', 'Maja');

		expect(calls.map((c) => `${c.method} ${c.url}`)).toEqual([
			'GET /api/v1/projects/3/tasks?include_subtasks=true&include_done=false',
			'POST /api/v1/tasks/7/move',
			'POST /api/v1/tasks/7/dependencies',
			'DELETE /api/v1/tasks/7/dependencies/9',
			'GET /api/v1/search?q=fliesen&project_id=3&limit=5',
			'GET /api/v1/tasks/by-ref/BEE-42',
			'DELETE /api/v1/statuses/4?move_to=5',
			'PUT /api/v1/projects/3/statuses/order',
			'PUT /api/v1/projects/3/members/8',
			'GET /api/v1/projects/3/todo?assignee=me',
			'GET /api/v1/projects/3/shopping?state=open%2Cordered',
			'POST /api/v1/shopping-items/11/move',
			'POST /api/v1/decisions/12/decide',
			'GET /api/v1/projects/3/decisions?state=all',
			'PUT /api/v1/decisions/12/options/order',
			'PATCH /api/v1/commissions/14',
			'GET /api/v1/projects/3/commissions',
			'GET /api/v1/contractors?q=elektro',
			'GET /api/v1/projects/3/costs',
			'POST /api/v1/notifications/read-all',
			'POST /auth/dev-login'
		]);
		expect(calls[1].body).toEqual({ status_id: 2, before_task_id: null });
		expect(calls[2].body).toEqual({ blocked_by_id: 9 });
		expect(calls[11].body).toEqual({ before_id: null });
		expect(calls[12].body).toEqual({ option_id: 13, rationale: 'cheaper' });
		expect(calls[15].body).toEqual({ paid: true, final_cents: 185000 });
	});

	it('uploads attachments as multipart with the optional task id', async () => {
		const calls = recorder();
		const file = new File(['x'], 'plan.png', { type: 'image/png' });
		await api.attachments.upload(3, file, 7);
		const form = calls[0].body as FormData;
		expect(calls[0].url).toBe('/api/v1/projects/3/attachments');
		expect((form.get('file') as File).name).toBe('plan.png');
		expect(form.get('task_id')).toBe('7');
	});

	it('writes the markdown for an uploaded file', () => {
		const base = { id: 1, filename: 'a.png', url: '/api/v1/attachments/1/raw' };
		expect(api.attachments.markdown({ ...base, is_image: true } as never)).toBe(
			'![a](/api/v1/attachments/1/raw)'
		);
		expect(api.attachments.markdown({ ...base, is_image: false } as never)).toBe(
			'[a.png](/api/v1/attachments/1/raw)'
		);
	});

	it('tells restricted task links apart', () => {
		const link: TaskLink = { id: 1, ref: 'XYZ-3', restricted: true };
		expect(isRestricted(link)).toBe(true);
	});
});

describe('against the mock backend', () => {
	beforeEach(() => vi.stubGlobal('fetch', createMock().fetch));

	it('walks through projects and tasks', async () => {
		const me = await api.me();
		expect(me.name).toBe('Maja Honig');
		const projects = await api.projects.list();
		const bad = projects.find((p) => p.key === 'BAD')!;
		const detail = await api.projects.get(bad.id);
		expect(detail.statuses.map((s) => s.category)).toEqual([
			'backlog',
			'backlog',
			'ready',
			'active',
			'done'
		]);

		const created = await api.tasks.create(bad.id, { title: 'Lampe aufhängen', priority: 'high' });
		expect(created.ref).toMatch(/^BAD-\d+$/);
		expect(created.started_at).toBeNull();

		const active = detail.statuses.find((s) => s.category === 'active')!;
		const moved = await api.tasks.update(created.id, { status_id: active.id });
		expect(moved.status_category).toBe('active');
		expect(moved.started_at).not.toBeNull();

		const again = await api.tasks.byRef(created.ref);
		expect(again.id).toBe(created.id);
		await expect(api.tasks.addDependency(created.id, created.id)).rejects.toMatchObject({
			code: 'dependency_cycle'
		});
	});

	it('rejects with unauthorized when signed out', async () => {
		vi.stubGlobal('fetch', createMock({ signedIn: false }).fetch);
		await expect(api.me({ quiet: true })).rejects.toMatchObject({ code: 'unauthorized' });
	});
});

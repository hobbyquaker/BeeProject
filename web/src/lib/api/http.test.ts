import { afterEach, describe, expect, it, vi } from 'vitest';
import { ApiError, buildUrl, http, isApiError, setUnauthorizedHandler } from './http';

function respond(status: number, body?: unknown) {
	return vi.fn(
		async () =>
			new Response(body === undefined ? null : JSON.stringify(body), {
				status,
				headers: { 'Content-Type': 'application/json' }
			})
	);
}

/** The error a request rejects with. */
const fail = (p: Promise<unknown>) =>
	p.then(
		() => {
			throw new Error('expected the request to fail');
		},
		(e: ApiError) => e
	);

afterEach(() => vi.unstubAllGlobals());

describe('buildUrl', () => {
	it('prefixes the API base and skips empty query values', () => {
		expect(buildUrl('/projects', { archived: false, q: undefined, x: null })).toBe(
			'/api/v1/projects?archived=false'
		);
		expect(buildUrl('/projects/1/shopping', { state: ['open', 'ordered'] })).toBe(
			'/api/v1/projects/1/shopping?state=open%2Cordered'
		);
		expect(buildUrl('/auth/config', undefined, true)).toBe('/auth/config');
	});
});

describe('request', () => {
	it('sends JSON and parses the answer', async () => {
		const fetch = respond(201, { id: 7 });
		vi.stubGlobal('fetch', fetch);
		const out = await http.post<{ id: number }>('/projects', { key: 'BEE', name: 'Bees' });
		expect(out).toEqual({ id: 7 });
		const [url, init] = fetch.mock.calls[0] as unknown as [string, RequestInit];
		expect(url).toBe('/api/v1/projects');
		expect(init.method).toBe('POST');
		expect(init.body).toBe('{"key":"BEE","name":"Bees"}');
		expect((init.headers as Record<string, string>)['Content-Type']).toBe('application/json');
	});

	it('returns undefined for 204', async () => {
		vi.stubGlobal('fetch', respond(204));
		await expect(http.delete('/tasks/1')).resolves.toBeUndefined();
	});

	it('passes FormData through without a JSON content type', async () => {
		const fetch = respond(201, {});
		vi.stubGlobal('fetch', fetch);
		const form = new FormData();
		await http.post('/projects/1/attachments', form);
		const init = (fetch.mock.calls[0] as unknown as [string, RequestInit])[1];
		expect(init.body).toBe(form);
		expect((init.headers as Record<string, string>)['Content-Type']).toBeUndefined();
	});

	it("turns the contract's error body into an ApiError", async () => {
		vi.stubGlobal(
			'fetch',
			respond(422, {
				error: { code: 'validation', message: 'invalid', fields: { key: 'too short' } }
			})
		);
		const err = await fail(http.post('/projects', {}));
		expect(err).toBeInstanceOf(ApiError);
		expect(err.code).toBe('validation');
		expect(err.status).toBe(422);
		expect(err.fields).toEqual({ key: 'too short' });
		expect(isApiError(err, 'validation')).toBe(true);
		expect(isApiError(err, 'conflict')).toBe(false);
	});

	it('keeps the special code of a 409 dependency cycle', async () => {
		vi.stubGlobal('fetch', respond(409, { error: { code: 'dependency_cycle', message: 'cycle' } }));
		const err = await fail(http.post('/tasks/1/dependencies', {}));
		expect(err.code).toBe('dependency_cycle');
	});

	it('derives a code from the status when the body is not JSON', async () => {
		vi.stubGlobal(
			'fetch',
			vi.fn(async () => new Response('<html>Bad Gateway</html>', { status: 502 }))
		);
		const err = await fail(http.get('/me'));
		expect(err.code).toBe('internal');
		expect(err.status).toBe(502);
	});

	it('runs the unauthorized handler on 401, unless asked to be quiet', async () => {
		const handler = vi.fn();
		setUnauthorizedHandler(handler);
		vi.stubGlobal('fetch', respond(401, { error: { code: 'unauthorized', message: 'no' } }));
		await expect(http.get('/projects')).rejects.toMatchObject({ code: 'unauthorized' });
		expect(handler).toHaveBeenCalledTimes(1);
		await expect(http.get('/me', { quiet401: true })).rejects.toMatchObject({ status: 401 });
		expect(handler).toHaveBeenCalledTimes(1);
	});

	it('reports a failed connection as a network error', async () => {
		vi.stubGlobal(
			'fetch',
			vi.fn(async () => {
				throw new TypeError('Failed to fetch');
			})
		);
		const err = await fail(http.get('/me'));
		expect(err).toBeInstanceOf(ApiError);
		expect(err.code).toBe('network');
	});
});

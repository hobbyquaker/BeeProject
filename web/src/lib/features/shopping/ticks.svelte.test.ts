import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import type { ShoppingItem } from '$lib/api';
import { createMock, type Mock } from '$lib/dev/mock';
import { kept } from '$lib/stores/kept';
import { currentProject, projects } from '$lib/stores/projects.svelte';
import { session } from '$lib/stores/session.svelte';
import { tasks } from '$lib/stores/tasks.svelte';
import { settle, withTicks, type PendingTick } from './logic';
import { ProjectShopping } from './store.svelte';
import { ticks, worksOffline } from './ticks.svelte';

let mock: Mock;
/** What was asked of the server, "PATCH /shopping-items/1". */
let sent: string[];
let online: boolean;
const offs: (() => void)[] = [];
afterEach(() => offs.splice(0).forEach((off) => off()));

beforeEach(async () => {
	kept.wipe();
	mock = createMock();
	sent = [];
	online = true;
	vi.stubGlobal('fetch', async (url: string, init?: RequestInit) => {
		if (!online) throw new TypeError('Load failed');
		sent.push(`${init?.method ?? 'GET'} ${url.replace('/api/v1', '')}`);
		return mock.fetch(url, init);
	});
	vi.spyOn(navigator, 'onLine', 'get').mockImplementation(() => online);
	tasks.reset();
	projects.reset();
	currentProject.clear();
	session.expire();
	await session.load(true);
	await currentProject.load('BAD');
});

const patches = () => sent.filter((s) => s.startsWith('PATCH'));
const open = (shop: ProjectShopping) => shop.items.filter((i) => i.state === 'open');
const server = (id: number) => mock.data.shopping.find((i) => i.id === id)!;
async function list() {
	const shop = new ProjectShopping(currentProject.id!);
	offs.push(shop.connect());
	await vi.waitFor(() => expect(shop.loaded).toBe(true));
	return shop;
}
const minutes = (n: number) => new Date(Date.now() + n * 60_000).toISOString();

describe('settle', () => {
	const at = Date.parse('2026-12-25T10:00:00Z');
	const tick: PendingTick = {
		id: 1,
		projectId: 1,
		name: 'Grout',
		state: 'bought',
		base: 'open',
		at,
		tried: false
	};
	const item = (over: Partial<ShoppingItem>) =>
		({
			id: 1,
			state: 'open',
			updated_at: '2026-12-25T09:00:00Z',
			bought_at: null,
			...over
		}) as never;
	const [before, after] = ['2026-12-25T09:59:00Z', '2026-12-25T10:01:00Z'];
	it.each([
		['nobody touched it', tick, item({}), 'send'],
		['somebody else ticked it too', tick, item({ state: 'bought', bought_at: after }), 'same'],
		['it was removed', tick, undefined, 'gone'],
		['only its price changed', tick, item({ updated_at: after }), 'send'],
		['ordered before the tick', tick, item({ state: 'ordered', updated_at: before }), 'send'],
		['ordered after the tick', tick, item({ state: 'ordered', updated_at: after }), 'later'],
		[
			'taken back here, bought by another later',
			{ ...tick, state: 'open', tried: true },
			item({ state: 'bought', bought_at: after }),
			'later'
		],
		[
			'bought before it was taken back here, and its note changed after',
			{ ...tick, state: 'open', base: 'bought' },
			item({ state: 'bought', bought_at: before, updated_at: after }),
			'send'
		]
	] as const)('%s', (_, t, i, expected) => expect(settle(t, i)).toBe(expected));
	it('goes by the clock of the server', () => {
		// This device is five minutes slow: what it calls 10:00 was 10:05.
		const ordered = item({ state: 'ordered', updated_at: after });
		expect(settle(tick, ordered, 5 * 60_000)).toBe('send');
	});
});

describe('ticks', () => {
	it('sends at once with a connection and leaves nothing behind', async () => {
		const shop = await list();
		const [item] = open(shop);
		await shop.setState(item, 'bought');
		expect(server(item.id).state).toBe('bought');
		expect(shop.find(item.id)!.state).toBe('bought');
		expect(ticks.pending).toEqual([]);
		expect(patches()).toHaveLength(1);
	});

	it('takes a refused tick back', async () => {
		const shop = await list();
		const [item] = open(shop);
		mock.data.shopping.splice(0);
		const change = shop.setState(item, 'bought');
		expect(shop.find(item.id)!.state).toBe('bought');
		await expect(change).rejects.toMatchObject({ code: 'not_found' });
		expect(shop.find(item.id)!.state).toBe('open');
		expect(ticks.pending).toEqual([]);
	});

	it('keeps ticks without a connection and sends them in their order', async () => {
		const shop = await list();
		const [a, b] = open(shop);
		online = false;
		await shop.setState(b, 'bought');
		await shop.setState(a, 'bought');
		expect(server(a.id).state).toBe('open');
		// The app is closed and opened again, still without a connection.
		const again = await list();
		expect(again.error).toBeNull();
		expect(again.find(a.id)!.state).toBe('bought');
		online = true;
		await ticks.flush();
		expect(patches()).toEqual([`PATCH /shopping-items/${b.id}`, `PATCH /shopping-items/${a.id}`]);
		expect([server(a.id).state, server(b.id).state]).toEqual(['bought', 'bought']);
		expect(ticks.pending).toEqual([]);
		expect(ticks.waiting).toBe(false);
	});

	it('sends nothing for a tick that was taken back', async () => {
		const shop = await list();
		const [item] = open(shop);
		online = false;
		await shop.setState(item, 'bought');
		await shop.setState(shop.find(item.id)!, 'open');
		expect(shop.find(item.id)!.state).toBe('open');
		online = true;
		await ticks.flush();
		expect(patches()).toEqual([]);
	});

	it('sends the taking back when the tick may have arrived', async () => {
		const shop = await list();
		const [item] = open(shop);
		// The server hears it, the answer gets lost.
		vi.stubGlobal('fetch', async (url: string, init?: RequestInit) => {
			await mock.fetch(url, init);
			throw new TypeError('Load failed');
		});
		await shop.setState(item, 'bought');
		await shop.setState(shop.find(item.id)!, 'open');
		vi.stubGlobal('fetch', mock.fetch);
		await ticks.flush();
		expect(server(item.id).state).toBe('open');
		expect(ticks.problems).toEqual([]);
	});

	it('says so when somebody else was later, or the thing is gone, and goes on with the rest', async () => {
		const shop = await list();
		const [a, b, c] = open(shop);
		online = false;
		for (const i of [a, b, c]) await shop.setState(i, 'bought');
		Object.assign(server(a.id), { state: 'ordered', updated_at: minutes(5) });
		mock.data.shopping.splice(mock.data.shopping.indexOf(server(b.id)), 1);
		online = true;
		await ticks.flush();
		expect(ticks.problems.map((p) => [p.id, p.reason])).toEqual([
			[a.id, 'later'],
			[b.id, 'gone']
		]);
		expect(shop.find(a.id)!.state).not.toBe('bought');
		expect(server(a.id).state).toBe('ordered');
		expect(server(c.id).state).toBe('bought');
		ticks.dismiss(currentProject.id!);
		expect(ticks.problems).toEqual([]);
	});

	it('does not lose a tick when the session has ended, and shows it to nobody else', async () => {
		const shop = await list();
		const [item] = open(shop);
		online = false;
		await shop.setState(item, 'bought');
		session.expire();
		expect(kept.user()).toBeNull();
		expect(kept.shopping(currentProject.id!)).toBeNull();
		expect(ticks.pending).toHaveLength(1);
		kept.keepUser({ ...mock.data.users[1], id: 99 } as never);
		expect(ticks.pending).toEqual([]);
	});

	it('removes everything on signing out, and refuses to without a connection', async () => {
		await list();
		online = false;
		await expect(session.logout()).rejects.toMatchObject({ code: 'network' });
		expect(session.status).toBe('authenticated');
		online = true;
		await session.logout();
		expect(Object.keys(localStorage).filter((k) => k.startsWith('bee.kept'))).toEqual([]);
	});
});

describe('starting without a connection', () => {
	it('knows who, the projects and the lists that were open', async () => {
		await list();
		online = false;
		session.expire(); // forgets in memory …
		expect(await session.load(true)).toBeNull(); // … and here also on the device
		expect(session.status).toBe('error');

		online = true;
		await session.load(true);
		projects.reset();
		await projects.load();
		currentProject.clear();
		await currentProject.load('BAD');
		await list();
		online = false;
		projects.reset();
		currentProject.clear();
		await currentProject.load('bad');
		expect(currentProject.project?.key).toBe('BAD');
		expect(kept.lists().map((p) => p.key)).toEqual(['BAD']);
	});

	it('works for the shopping lists only', () => {
		expect(worksOffline('/m/BAD/shopping')).toBe(true);
		expect(worksOffline('/p/BAD/shopping')).toBe(true);
		expect(worksOffline('/m/BAD/todo')).toBe(false);
		expect(worksOffline('/wiki/shopping')).toBe(false);
	});

	it('leaves a list without waiting ticks as it is', () => {
		const groups = [] as never[];
		expect(withTicks(groups, [])).toBe(groups);
	});
});

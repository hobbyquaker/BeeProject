import { beforeEach, describe, expect, it, vi } from 'vitest';
import { api, type CommissionState } from '$lib/api';
import { confirmState } from '$lib/components/ui/confirm.svelte';
import { createMock, type Mock } from '$lib/dev/mock';
import { i18n, toDateString } from '$lib/i18n/index.svelte';
import { currentProject, projects } from '$lib/stores/projects.svelte';
import { session } from '$lib/stores/session.svelte';
import { tasks } from '$lib/stores/tasks.svelte';
import { toast } from '$lib/stores/toasts.svelte';
import { settleStatus } from './taskdone';

let mock: Mock;
let id: number;
const day = (offset: number) => {
	const d = new Date();
	d.setDate(d.getDate() + offset);
	return toDateString(d);
};
/** The state of each booking of the task. */
const states = async () => (await api.commissions.list(id)).map((c) => c.state);
const status = (category: string) =>
	currentProject.statuses.find((s) => s.category === category)!.id;

/** What a tick does, wherever it is. */
async function set(category: string): Promise<void> {
	const before = tasks.get(id)!;
	const after = await tasks.update(id, { status_id: status(category) });
	await settleStatus(before, after);
}
/** Tick, answer the question, and wait until all is said. */
async function tick(answer: boolean): Promise<string> {
	const done = set('done');
	await vi.waitFor(() => expect(confirmState.current).not.toBeNull());
	const { title, body } = confirmState.current!;
	confirmState.answer(answer);
	await done;
	return `${title} ${body}`;
}

beforeEach(async () => {
	mock = createMock();
	vi.stubGlobal('fetch', mock.fetch);
	localStorage.clear();
	i18n.set('de');
	toast.clear();
	tasks.reset();
	projects.reset();
	currentProject.clear();
	await session.load(true);
	await currentProject.load('BAD');
	const task = await api.tasks.create(currentProject.id!, {
		title: 'Flur streichen',
		status_id: status('active')
	});
	id = task.id;
	tasks.set(task);
});
async function book(name: string | null, state: CommissionState, start: string | null = null) {
	const contractor_id = name ? (await api.contractors.create({ name })).id : null;
	await api.commissions.create(id, { contractor_id, state, appointment_start: start });
	tasks.set(await api.tasks.get(id));
}

describe('ticking a task off with somebody booked', () => {
	it('asks about their work, and the undo takes both back', async () => {
		await book('Maler Müller', 'commissioned', day(5));
		expect(await tick(true)).toMatch(
			/^Ist die Arbeit von Maler Müller damit auch erledigt\? Der Termin .* steht dann nicht mehr/
		);
		expect(await states()).toEqual(['done']);
		expect((await api.commissions.list(id))[0].appointment_start).toBe(day(5));
		expect(toast.items).toHaveLength(1);
		expect(toast.items[0].description).toBe('Maler Müller: Arbeit erledigt');

		toast.items[0].action!.run();
		await vi.waitFor(async () => expect(await states()).toEqual(['commissioned']));
		expect(tasks.get(id)!.status_category).toBe('active');
		// The tick never happened, so the next one asks again.
		await tick(true);
		expect(await states()).toEqual(['done']);
	});
	it('takes the bookings back when the tick itself is clicked again', async () => {
		await book('Maler Müller', 'commissioned');
		await tick(true);
		await set('active');
		expect(await states()).toEqual(['commissioned']);
		expect(toast.items.at(-1)!.message).toBe('Maler Müller ist wieder beauftragt');
	});
	it('leaves a booking alone that somebody changed since', async () => {
		await book('Maler Müller', 'commissioned');
		await tick(true);
		const [c] = await api.commissions.list(id);
		mock.data.commissions.find((x) => x.id === c.id)!.updated_at = '2099-01-01T00:00:00Z';
		await set('active');
		expect(await states()).toEqual(['done']);
	});
	it('asks one question for two bookings and leaves an open quote', async () => {
		await book('Maler Müller', 'commissioned');
		await book('Elektro Brandt', 'commissioned');
		await book('Sanitär Huber', 'requested');
		expect(await tick(true)).toBe(
			'Sind auch die 2 Beauftragungen erledigt? Noch offen: Maler Müller und Elektro Brandt.'
		);
		expect(await states()).toEqual(['done', 'done', 'requested']);
		await set('active');
		expect(await states()).toEqual(['commissioned', 'commissioned', 'requested']);
	});
	it('does not ask again after a no', async () => {
		await book('Maler Müller', 'commissioned');
		await tick(false);
		expect(await states()).toEqual(['commissioned']);
		expect(toast.items).toHaveLength(0);
		// Opened again elsewhere, ticked off here.
		const before = { ...tasks.get(id)!, status_category: 'active' as const };
		await settleStatus(before, tasks.get(id)!);
		expect(confirmState.current).toBeNull();
	});
	it('asks nothing about quotes, or somebody who may not change bookings', async () => {
		await book('Maler Müller', 'quoted');
		await set('done');
		await set('active');
		await book('Elektro Brandt', 'commissioned');
		currentProject.patch({ role: 'viewer' });
		await set('done');
		expect(confirmState.current).toBeNull();
		expect(await states()).toEqual(['quoted', 'commissioned']);
	});
});

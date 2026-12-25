import { beforeEach, describe, expect, it, vi } from 'vitest';
import { api, type CommissionState } from '$lib/api';
import { confirmState } from '$lib/components/ui/confirm.svelte';
import { createMock, type Mock } from '$lib/dev/mock';
import { formatDate, i18n, toDateString } from '$lib/i18n/index.svelte';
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
async function tick(answer: boolean, ticked = false): Promise<string> {
	const done = set('done');
	await vi.waitFor(() => expect(confirmState.current).not.toBeNull());
	const { title, body, option } = confirmState.current!;
	confirmState.answer(answer, ticked);
	await done;
	return [title, body, option].filter(Boolean).join(' ');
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
	it('asks one question for two bookings; an open quote is a box to tick, and stays without the tick', async () => {
		await book('Maler Müller', 'commissioned');
		await book('Elektro Brandt', 'commissioned');
		await book('Sanitär Huber', 'requested');
		expect(await tick(true)).toBe(
			'Sind auch die 2 Beauftragungen erledigt? Noch offen: Maler Müller und Elektro Brandt. Auch als abgesagt markieren: Sanitär Huber (Angebot angefragt)'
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
	it('turns the open quotes down when that is ticked, whatever the answer about the work', async () => {
		await book('Maler Müller', 'commissioned');
		await book('Elektro Brandt', 'quoted');
		await tick(false, true);
		expect(await states()).toEqual(['commissioned', 'rejected']);
		expect(toast.items[0].description).toBe('Elektro Brandt abgesagt');
		await set('active');
		expect(await states()).toEqual(['commissioned', 'quoted']);
		await tick(true, true);
		expect(await states()).toEqual(['done', 'rejected']);
		expect(toast.items.at(-1)!.description).toBe(
			'Maler Müller: Arbeit erledigt. Elektro Brandt abgesagt'
		);
		await set('active');
		expect(await states()).toEqual(['commissioned', 'quoted']);
		expect(toast.items.at(-1)!.message).toBe(
			'Maler Müller ist wieder beauftragt. Das Angebot von Elektro Brandt ist wieder offen'
		);
	});
	it('asks about quotes alone: yes, the way back, and no only once', async () => {
		await book('Maler Müller', 'quoted');
		await book('Elektro Brandt', 'requested');
		expect(await tick(true)).toMatch(
			/^Auch die 2 offenen Angebote absagen\? Noch offen: Maler Müller \(Angebot liegt vor\) und Elektro Brandt \(Angebot angefragt\)\./
		);
		expect(await states()).toEqual(['rejected', 'rejected']);
		await set('active');
		expect(await states()).toEqual(['quoted', 'requested']);
		await tick(false);
		expect(await states()).toEqual(['quoted', 'requested']);
		const before = { ...tasks.get(id)!, status_category: 'active' as const };
		await settleStatus(before, tasks.get(id)!);
		expect(confirmState.current).toBeNull();
	});
	it('asks nothing when nobody is booked or asked, or somebody who may not change bookings', async () => {
		await book('Maler Müller', 'planned');
		await set('done');
		await set('active');
		await book('Elektro Brandt', 'commissioned');
		await book('Sanitär Huber', 'quoted');
		currentProject.patch({ role: 'viewer' });
		await set('done');
		expect(confirmState.current).toBeNull();
		expect(await states()).toEqual(['planned', 'commissioned', 'quoted']);
	});
});

describe('ticking off a task that repeats', () => {
	it('says when the next one is planned for, and the undo removes it', async () => {
		tasks.set(await api.tasks.update(id, { repeat: 'week', due_date: day(2) }));
		await set('done');
		expect(tasks.get(id)!.repeat).toBeNull();
		expect(toast.items).toHaveLength(1);
		expect(toast.items[0].description).toBe(
			`Die nächste ist für den ${formatDate(day(9))} geplant`
		);
		const next = tasks.get(id)!.repeat_next!;
		expect(next.due_date).toBe(day(9));

		toast.items[0].action!.run();
		await vi.waitFor(() => expect(tasks.get(id)!.repeat).toBe('week'));
		await expect(api.tasks.get(next.id)).rejects.toThrow();
	});
	it('names the task when its last subtask was ticked', async () => {
		await api.tasks.update(id, { repeat: 'year' });
		const project = currentProject.id!;
		const sub = await api.tasks.create(project, { title: 'Abkleben', parent_id: id });
		tasks.set(await api.tasks.get(id));
		const ref = tasks.get(id)!.ref;
		id = sub.id;
		tasks.set(sub);
		await set('done');
		expect(toast.items[0].description).toMatch(
			new RegExp(`^${ref} ist damit auch erledigt, die nächste ist für den .* geplant$`)
		);
	});
	it('says nothing about any other task', async () => {
		await set('done');
		expect(toast.items).toHaveLength(0);
	});
});

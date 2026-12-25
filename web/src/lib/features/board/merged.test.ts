import { describe, expect, it } from 'vitest';
import type { Status, StatusCategory, TaskSummary } from '$lib/api';
import { columnOf, landing, mergeCards, mergeStatuses } from './merged';

let next = 1;
const status = (name: string, category: StatusCategory): Status => ({
	id: next++,
	project_id: 1,
	name,
	category,
	position: 0,
	color: '#000000'
});
const project = (...columns: [string, StatusCategory][]) => ({
	statuses: columns.map(([name, category]) => status(name, category))
});
const names = (list: readonly Status[]) => list.map((s) => s.name);

const german = () =>
	project(
		['Idee', 'backlog'],
		['Zu klären', 'backlog'],
		['Bereit', 'ready'],
		['In Arbeit', 'active'],
		['Erledigt', 'done']
	);

describe('the columns of all projects', () => {
	it('are one for each name and category, in the order of the categories', () => {
		const a = german();
		const b = project(
			['Idee', 'backlog'],
			['bereit ', 'ready'],
			['Wartet auf Teile', 'active'],
			['In Arbeit', 'active'],
			['Erledigt', 'done']
		);
		const columns = mergeStatuses([a, b]);
		expect(names(columns)).toEqual([
			'Idee',
			'Zu klären',
			'Bereit',
			'Wartet auf Teile',
			'In Arbeit',
			'Erledigt'
		]);
		expect(columnOf(columns, b.statuses[1].id)?.name).toBe('Bereit');
	});

	it('know the columns of a new project in both languages, and use the name of most', () => {
		const english = project(
			['Idea', 'backlog'],
			['To be refined', 'backlog'],
			['Ready', 'ready'],
			['In Progress', 'active'],
			['Done', 'done']
		);
		expect(names(mergeStatuses([english, german(), german()]))).toEqual(names(german().statuses));
	});

	it('keep statuses of the same name apart when they mean something else', () => {
		const a = project(['Später', 'backlog'], ['Fertig', 'done']);
		const b = project(['Später', 'ready'], ['Fertig', 'done']);
		expect(names(mergeStatuses([a, b]))).toEqual(['Später', 'Später', 'Fertig']);
	});

	it('are empty without projects', () => expect(mergeStatuses([])).toEqual([]));
});

describe('a card in the columns of all projects', () => {
	it('gets the status of that name, else the first of the category, else none', () => {
		const a = german();
		const b = project(
			['Offen', 'backlog'],
			['Läuft', 'active'],
			['Pause', 'active'],
			['Ab', 'done']
		);
		const columns = mergeStatuses([a, b]);
		const col = (name: string) => columns.find((c) => c.name === name)!;
		expect(landing(a.statuses, col('In Arbeit'))?.name).toBe('In Arbeit');
		expect(landing(b.statuses, col('Pause'))?.name).toBe('Pause');
		expect(landing(b.statuses, col('In Arbeit'))?.name).toBe('Läuft');
		expect(landing(b.statuses, col('Bereit'))).toBeUndefined();
	});

	it('stands with those of its project; what is done by when it was', () => {
		const [a, b] = [german(), german()];
		const columns = mergeStatuses([a, b]);
		const task = (id: number, completed_at: string | null = null) =>
			({ id, completed_at }) as TaskSummary;
		const cards = mergeCards(
			columns,
			new Map([
				[a.statuses[2].id, [task(3), task(1)]],
				[a.statuses[4].id, [task(4, '2027-01-01T00:00:00Z'), task(5, '2027-01-03T00:00:00Z')]],
				[b.statuses[2].id, [task(2)]],
				[b.statuses[4].id, [task(6, '2027-01-02T00:00:00Z'), task(7)]]
			])
		);
		const ids = (name: string) =>
			cards.get(columns.find((c) => c.name === name)!.id)!.map((t) => t.id);
		expect(ids('Bereit')).toEqual([3, 1, 2]);
		expect(ids('Erledigt')).toEqual([7, 5, 6, 4]);
		expect(ids('Idee')).toEqual([]);
	});
});

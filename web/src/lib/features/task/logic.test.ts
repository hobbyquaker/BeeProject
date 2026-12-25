import { beforeEach, describe, expect, it } from 'vitest';
import type { Activity, ActivityData, ActivityKind, Comment, Status, User } from '$lib/api';
import { i18n, parseDate } from '$lib/i18n/index.svelte';
import { buildTimeline, describe as say, foldChanges } from './activity';
import { nextSaturday } from '$lib/utils/dates';
import { changeDate } from './dates';
import { dropDraft, keepDraft, readDraft, sweepDrafts } from './drafts';
import { pastedLines } from './paste';
import { moveTo, positionAt } from './sortable.svelte';
import { newSubtaskStatus, toggleTarget } from './status';

const maja: User = { id: 1, name: 'Maja', email: '', avatar_url: null };
let id = 0;
const act = (
	kind: ActivityKind,
	data: ActivityData = {},
	at = '2027-01-01T10:00:00Z'
): Activity => ({
	id: ++id,
	task_id: 7,
	actor: maja,
	kind,
	data,
	created_at: at
});
const text = (a: Activity) =>
	say(a)
		.map((p) => p.text)
		.join('')
		.replace(/\u00a0/g, ' ');

beforeEach(() => i18n.set('en'));

describe('the history in words', () => {
	const change = (field: string, from: unknown, to: unknown) =>
		({ changes: [{ field, from, to }] }) as unknown as ActivityData;
	const cases: [ActivityKind, ActivityData, string, string][] = [
		['task_created', { title: 'x' }, 'Maja created the task', 'Maja hat die Aufgabe angelegt'],
		[
			'title_changed',
			{ from: 'A', to: 'B' },
			'renamed the task from A to B',
			'von A in B umbenannt'
		],
		['description_changed', {}, 'edited the description', 'Beschreibung bearbeitet'],
		[
			'status_changed',
			{ from: 'Ready', to: 'Done', automatic: true },
			'The subtasks moved it from Ready to Done',
			'Die Teilaufgaben haben sie von Ready nach Done gebracht'
		],
		['status_changed', { from: 'Ready', to: 'Done' }, 'from Ready to Done', 'von Ready nach Done'],
		[
			'priority_changed',
			{ from: 'low', to: 'urgent' },
			'from Low to Urgent',
			'von Niedrig auf Dringend'
		],
		['assignee_changed', { from: [], to: ['Maja'] }, 'Maja took it on', 'Maja hat sie übernommen'],
		['assignee_changed', { from: [], to: ['Willi'] }, 'assigned it to Willi', 'Willi zugewiesen'],
		['assignee_changed', { from: ['Willi'], to: [] }, 'took it off Willi', 'Zuweisung an Willi'],
		[
			'assignee_changed',
			{ from: ['Maja'], to: ['Maja', 'Willi', 'Flip'] },
			'assigned it to Willi and Flip',
			'Willi und Flip zugewiesen'
		],
		[
			'assignee_changed',
			{ from: ['Maja', 'Willi'], to: ['Willi'] },
			'Maja is no longer assigned',
			'wieder abgegeben'
		],
		[
			'assignee_changed',
			{ from: ['Willi', 'Cassandra'], to: ['Cassandra', 'Flip'] },
			'passed it from Willi to Flip',
			'von Willi an Flip übergeben'
		],
		['planned_start_changed', { from: null, to: '2027-02-03' }, '3 Feb 2027', '3. Feb. 2027'],
		[
			'due_date_changed',
			{ from: '2027-02-03', to: null },
			'removed the due date',
			'Fälligkeit entfernt'
		],
		['repeat_changed', { from: null, to: 'month' }, 'repeat: every month', 'jeden Monat'],
		[
			'repeat_changed',
			{ from: 'week', to: 'year' },
			'every year instead of every week',
			'jedes Jahr statt jede Woche'
		],
		['repeat_changed', { from: 'year', to: null }, 'ended the repetition', 'Wiederholung beendet'],
		['task_created', { title: 'Tile', repeats: 'BAD-2' }, 'finished BAD-2', 'BAD-2 erledigt hat'],
		['label_added', { label: 'Loud' }, 'added the label Loud', 'Label Loud hinzugefügt'],
		['label_removed', { label: 'Loud' }, 'removed the label Loud', 'Label Loud entfernt'],
		['parent_changed', { from: null, to: 'BAD-1' }, 'a subtask of BAD-1', 'Teilaufgabe von BAD-1'],
		['dependency_added', { blocked_by: 'BAD-2' }, 'waits for BAD-2', 'auf BAD-2 wartet'],
		[
			'dependency_removed',
			{ blocks: 'BAD-2' },
			'no longer holds up BAD-2',
			'BAD-2 nicht mehr aufhält'
		],
		['subtask_added', { subtask: 'BAD-3', title: 'Tile' }, 'BAD-3 Tile', 'BAD-3 Tile'],
		['attachment_added', { from: null, to: 'a.png' }, 'attached a.png', 'a.png angehängt'],
		['attachment_removed', { from: 'a.png', to: null }, 'deleted the file a.png', 'a.png gelöscht'],
		['comment_added', {}, 'commented', 'kommentiert'],
		['shopping_item_added', { name: 'Glue' }, 'put Glue on', 'Glue auf die Einkaufsliste'],
		['shopping_item_removed', { name: 'Glue' }, 'took Glue off', 'Glue von der Einkaufsliste'],
		[
			'shopping_item_changed',
			{ name: 'Glue', ...change('state', 'open', 'bought') },
			'bought Glue',
			'Glue gekauft'
		],
		[
			'shopping_item_changed',
			{ name: 'Glue', ...change('unit_price_cents', 100, 250) },
			'price €1.00 → €2.50',
			'Preis 1,00 € → 2,50 €'
		],
		[
			'shopping_item_changed',
			{ name: 'Glue', ...change('note', null, null) },
			'note edited',
			'Notiz bearbeitet'
		],
		['decision_added', { question: 'Tiles?' }, 'asked: Tiles?', 'gefragt: Tiles?'],
		['decision_removed', { question: 'Tiles?' }, 'removed the question', 'entfernt'],
		[
			'decision_decided',
			{ question: 'Tiles?', from: null, to: 'Yes' },
			'decided Tiles?: Yes',
			'Tiles? Yes'
		],
		[
			'decision_reopened',
			{ question: 'Tiles?', from: 'Yes', to: null },
			'reopened',
			'wieder geöffnet'
		],
		['commission_added', { title: 'Wire', contractor: 'Volt' }, 'Wire with Volt', 'Wire mit Volt'],
		[
			'commission_added',
			{ title: 'Wire', contractor: null },
			'the booking Wire',
			'Beauftragung Wire'
		],
		[
			'commission_moved',
			{ title: 'Wire', contractor: 'Volt', to: 'BAD-7' },
			'moved the booking Wire to BAD-7',
			'nach BAD-7 verschoben'
		],
		[
			'commission_moved',
			{ title: 'Wire', contractor: 'Volt', from: 'BAD-3' },
			'moved the booking Wire here from BAD-3',
			'von BAD-3 hierher'
		],
		[
			'commission_added',
			{ title: '', contractor: 'Volt' },
			'added the booking with Volt',
			'mit Volt angelegt'
		],
		[
			'commission_added',
			{ title: '', contractor: null },
			'added a booking',
			'eine Beauftragung angelegt'
		],
		[
			'commission_moved',
			{ title: '', contractor: 'Volt', to: 'BAD-7' },
			'moved the booking with Volt to BAD-7',
			'die Beauftragung mit Volt nach BAD-7 verschoben'
		],
		[
			'commission_removed',
			{ title: '', contractor: null },
			'removed the booking',
			'die Beauftragung entfernt'
		],
		['commission_removed', { title: 'Wire', contractor: null }, 'removed the booking', 'entfernt'],
		[
			'commission_changed',
			{ title: 'Wire', contractor: null, ...change('state', 'planned', 'quoted') },
			'state Quote received',
			'Stand Angebot liegt vor'
		],
		[
			'commission_changed',
			{ title: 'Wire', contractor: null, ...change('paid', false, true) },
			'paid Yes',
			'bezahlt Ja'
		],
		[
			'commission_changed',
			{ title: 'Wire', contractor: null, ...change('payment_cents', null, 50000) },
			'payment €500',
			'Zahlung 500,00'
		],
		[
			'commission_changed',
			{ title: 'Wire', contractor: null, ...change('payment_cents', 50000, null) },
			'payment removed',
			'Zahlung entfernt'
		],
		[
			'commission_changed',
			{ title: 'Wire', contractor: null, ...change('payment_cents', 50000, 50000) },
			'payment edited',
			'Zahlung bearbeitet'
		],
		[
			'commission_changed',
			{ title: 'Wire', contractor: null, ...change('appointment_start', '2027-02-03', null) },
			'appointment removed',
			'Termin entfernt'
		]
	];
	it.each(cases)('%s %j', (kind, data, en, de) => {
		const a = act(kind, data);
		expect(text(a)).toContain(en);
		i18n.set('de');
		expect(text(a)).toContain(de);
		expect(text(a)).not.toMatch(/[{}]/);
	});
	it('marks the values, and survives odd ones', () => {
		expect(say(act('title_changed', { from: 'A {to}', to: 'B\u0001' }))).toEqual([
			{ text: 'Maja', strong: true },
			{ text: ' renamed the task from ', strong: false },
			{ text: 'A {to}', strong: true },
			{ text: ' to ', strong: false },
			{ text: 'B', strong: true }
		]);
		expect(text(act('something_new' as ActivityKind))).toBe('Maja changed something');
		expect(text({ ...act('comment_added'), actor: null as unknown as User })).toBe(
			'Someone commented'
		);
	});
});

describe('timeline', () => {
	const comment = (n: number, at: string): Comment => ({
		id: n,
		task_id: 7,
		author: maja,
		body: 'x',
		created_at: at,
		updated_at: at,
		edited: false
	});
	const log = [
		act('task_created', {}, '2027-01-01T10:00:00Z'),
		act('description_changed', {}, '2027-01-01T10:01:00Z'),
		act('description_changed', {}, '2027-01-01T10:02:00Z'),
		act('comment_added', {}, '2027-01-01T11:00:00Z'),
		act('priority_changed', { from: 'low', to: 'high' }, '2027-01-01T12:00:00Z')
	];
	const comments = [comment(1, '2027-01-01T11:00:00Z')];
	const shape = (f: 'all' | 'comments' | 'history') =>
		buildTimeline(comments, log, f).map((e) => (e.type === 'comment' ? 'c' : e.items.length));

	it('merges by time, joins repeated edits and does not say "commented" twice', () => {
		expect(shape('all')).toEqual([2, 'c', 1]);
		expect(shape('comments')).toEqual(['c']);
		expect(shape('history')).toEqual([4]);
	});
	it('folds only what is worth it', () => {
		expect(foldChanges([1, 2, 3, 4]).hidden).toBe(0);
		expect(foldChanges([1, 2, 3, 4, 5, 6])).toEqual({ head: [1], hidden: 3, tail: [5, 6] });
	});
});

describe('dates', () => {
	const plan = { planned_start_date: '2027-03-01', due_date: '2027-03-05' };
	it('changes only the one date while the order is right', () => {
		expect(changeDate(plan, 'due_date', '2027-03-02')).toEqual({ due_date: '2027-03-02' });
		expect(changeDate(plan, 'planned_start_date', null)).toEqual({ planned_start_date: null });
	});
	it('moves the other one along, keeping the length', () => {
		expect(changeDate(plan, 'planned_start_date', '2027-03-28')).toEqual({
			planned_start_date: '2027-03-28',
			due_date: '2027-04-01'
		});
		expect(changeDate(plan, 'due_date', '2027-02-20')).toEqual({
			due_date: '2027-02-20',
			planned_start_date: '2027-02-16'
		});
		expect(
			changeDate(
				{ planned_start_date: null, due_date: '2027-03-05' },
				'planned_start_date',
				'2027-03-09'
			)
		).toEqual({ planned_start_date: '2027-03-09', due_date: '2027-03-09' });
	});
	it('finds the next Saturday', () => {
		for (const d of ['2027-01-01', '2027-01-02', '2027-01-03']) {
			const s = nextSaturday(d);
			expect(parseDate(s).getDay()).toBe(6);
			expect(s > d).toBe(true);
		}
	});
});

describe('ticking off', () => {
	const statuses = (['backlog', 'ready', 'active', 'done'] as const).map((category, i): Status => ({
		id: i + 1,
		project_id: 1,
		name: category,
		category,
		position: i,
		color: ''
	}));
	const at = '2027-01-01T10:00:00Z';
	it('goes to done and back to where it came from', () => {
		expect(
			toggleTarget({ status_category: 'ready', started_at: null, completed_at: null }, statuses)?.id
		).toBe(4);
		const done = { status_category: 'done', started_at: at, completed_at: at } as const;
		expect(toggleTarget(done, statuses, 1)?.id).toBe(1);
		expect(toggleTarget(done, statuses)?.id).toBe(2);
		expect(toggleTarget({ ...done, completed_at: '2027-01-02T10:00:00Z' }, statuses)?.id).toBe(3);
	});
	it('starts a subtask in the first column, the first one where its task stands', () => {
		const start = (status_category: Status['category'], status_id: number, subtask_count: number) =>
			newSubtaskStatus({ status_category, status_id, subtask_count }, statuses);
		expect(start('active', 3, 0)).toBe(3);
		expect(start('active', 3, 1)).toBe(1);
		expect(start('done', 4, 0)).toBe(3);
		expect(start('done', 4, 2)).toBe(1);
	});
});

describe('small helpers', () => {
	it('turns a pasted list into entries', () => {
		expect(pastedLines('- [ ] Glue\n* Tiles\n\n2. Grout\n  2 x 4 wood\r\n')).toEqual([
			'Glue',
			'Tiles',
			'Grout',
			'2 x 4 wood'
		]);
	});
	it('reorders', () => {
		expect(moveTo([1, 2, 3], 0, 2)).toEqual([2, 3, 1]);
		const p = [{ position: 10 }, { position: 99 }, { position: 20 }];
		expect(positionAt(p, 1)).toBe(15);
		expect(positionAt(p, 0)).toBe(98);
		expect(positionAt(p, 2)).toBe(100);
	});
	it('keeps drafts until they are saved, dropped or old', () => {
		keepDraft(7, 'description', 'new', 'old');
		expect(readDraft(7, 'description')).toMatchObject({ text: 'new', base: 'old' });
		keepDraft(7, 'description', 'old', 'old');
		expect(readDraft(7, 'description')).toBeNull();
		keepDraft(7, 'comment', 'hi');
		sweepDrafts(Date.now() + 31 * 86_400_000);
		expect(readDraft(7, 'comment')).toBeNull();
		keepDraft(7, 'comment', 'hi');
		dropDraft(7, 'comment');
		expect(readDraft(7, 'comment')).toBeNull();
	});
});

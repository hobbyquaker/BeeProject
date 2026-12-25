import { beforeEach, describe, expect, it } from 'vitest';
import type { Proposal, ProposalItem, ProposalTarget } from '$lib/api';
import { i18n } from '$lib/i18n/index.svelte';
import {
	details,
	fieldName,
	fieldValue,
	groups,
	keptText,
	sourceText,
	stateText
} from './proposal';

beforeEach(() => i18n.set('de'));

const stairs: ProposalTarget = { kind: 'task', ref: 'HAUS-3', title: 'Gästezimmer' };
const railing: ProposalTarget = {
	kind: 'task',
	ref: 'HAUS-9',
	title: 'Gästezimmer: Vorhänge montieren'
};
const sub = (title: string): ProposalItem => ({
	op: 'create_task',
	project: 'HAUS',
	target: stairs,
	title
});
const titles = (items: ProposalItem[]) => groups(items).map((g) => g.title);

describe('a proposal in sentences', () => {
	it('puts subtasks of one task into one line', () => {
		const items = ['Schleifen', 'Ölen', 'Vorhänge'].map(sub);
		expect(titles(items)).toEqual(['3 Teilaufgaben unter „Gästezimmer“ anlegen']);
		expect(titles([sub('Ölen')])).toEqual(['Teilaufgabe „Ölen“ unter „Gästezimmer“ anlegen']);
		// what stands between keeps the order it will happen in
		const mixed = [sub('a'), { ...sub('b'), target: railing }, sub('c')];
		expect(groups(mixed)).toHaveLength(3);
	});

	it('says who waits for whom, with the parent in the name', () => {
		const fields = [{ field: 'blocked_by', to: 'HAUS-7 Malerarbeiten' }];
		const item: ProposalItem = { op: 'add_dependency', project: 'HAUS', target: railing, fields };
		expect(titles([item])).toEqual([
			'„Gästezimmer: Vorhänge montieren“ wartet künftig auf „Malerarbeiten“'
		]);
		expect(details(item)).toEqual([]);
		// a task of the same batch has no number yet
		expect(titles([{ ...item, fields: [{ field: 'blocked_by', to: ' Ölen' }] }])[0]).toContain(
			'auf „Ölen“'
		);
	});

	it('says for which option a task is needed, and of which decision', () => {
		const fields = [
			{ field: 'question', to: 'Fliesen oder Vinyl?' },
			{ field: 'option', to: 'Fliesen' }
		];
		const item: ProposalItem = {
			op: 'add_option_dependency',
			project: 'HAUS',
			target: railing,
			fields
		};
		expect(titles([item])[0]).toBe(
			'„Gästezimmer: Vorhänge montieren“ ist nur nötig, wenn „Fliesen“ gewählt wird'
		);
		expect(details(item)).toEqual([fields[0]]);
		expect(titles([{ ...item, op: 'remove_option_dependency' }])[0]).toContain('nicht mehr');
	});

	it('says that a task waits for a decision, whatever is chosen', () => {
		const item: ProposalItem = {
			op: 'add_decision_dependency',
			project: 'HAUS',
			target: railing,
			fields: [{ field: 'question', to: 'Fliesen oder Vinyl?' }]
		};
		expect(titles([item])[0]).toBe(
			'„Gästezimmer: Vorhänge montieren“ wartet auf die Entscheidung „Fliesen oder Vinyl?“'
		);
		expect(details(item)).toEqual([]);
		expect(titles([{ ...item, op: 'remove_decision_dependency' }])[0]).toContain('nicht mehr');
	});

	it('names every kind of change', () => {
		const at = { project: 'HAUS', target: stairs };
		const list: ProposalItem[] = [
			{ op: 'create_task', project: 'HAUS', title: 'Keller' },
			{ op: 'update_task', ...at, fields: [{ field: 'priority', from: 'low', to: 'high' }] },
			{ op: 'add_shopping_item', ...at, title: 'Öl' },
			{ op: 'add_decision', ...at, title: 'Eiche oder Buche?' },
			{ op: 'add_booking', ...at, fields: [{ field: 'provider', to: 'Holz Huber' }] },
			{ op: 'add_booking', ...at, fields: [] },
			{ op: 'add_comment', ...at },
			{ op: 'create_provider', title: 'Maler Müller' },
			{ op: 'update_provider', target: { kind: 'provider', title: 'Elektro Brandt' } },
			{ op: 'create_wiki_page', title: 'Heizung' },
			{ op: 'update_wiki_page', target: { kind: 'wiki_page', path: 'heizung', title: 'Heizung' } }
		];
		expect(titles(list)).toEqual([
			'Aufgabe „Keller“ in HAUS anlegen',
			'„Gästezimmer“ ändern',
			'„Öl“ auf die Einkaufsliste von „Gästezimmer“ setzen',
			'Entscheidung bei „Gästezimmer“ anlegen: Eiche oder Buche?',
			'Beauftragung bei „Gästezimmer“ anlegen: Holz Huber',
			'Beauftragung bei „Gästezimmer“ anlegen, noch ohne Dienstleister',
			'„Gästezimmer“ kommentieren',
			'Dienstleister „Maler Müller“ ins Adressbuch aufnehmen',
			'Dienstleister „Elektro Brandt“ ändern',
			'Wiki-Seite „Heizung“ anlegen',
			'Wiki-Seite „Heizung“ ändern'
		]);
	});

	it('writes values as people do', () => {
		const v = (field: string, value: unknown) =>
			fieldValue(field, value, 'EUR').replace(/\u00a0/g, ' ');
		expect(v('priority', 'high')).toBe('Hoch');
		expect(v('due_date', '2031-01-04')).toBe('4. Jan. 2031');
		expect(v('due_date', null)).toBe('–');
		expect(v('repeat', '3_months')).toBe('alle 3 Monate');
		expect(v('repeat', null)).toBe('nie');
		expect(v('unit_price_cents', 1299)).toBe('12,99 €');
		expect(v('labels', ['Holz', 'Eilig'])).toBe('Holz, Eilig');
		expect(v('labels', [])).toBe('–');
		expect(v('state', 'commissioned')).toBe('beauftragt');
		expect(fieldName('option: Eiche')).toBe('Eiche');
	});

	it('gives every new service provider its own line, and every detail its origin', () => {
		const one = (title: string): ProposalItem => ({ op: 'create_provider', title });
		expect(groups([one('A'), one('B'), one('C')]).map((g) => g.single)).toEqual([true, true, true]);
		expect(fieldName('phone')).toBe('Telefon');
		const url = 'https://maler.example/kontakt';
		expect(sourceText({ kind: 'own_site', url })).toEqual({
			text: 'laut eigener Webseite',
			link: url
		});
		expect(sourceText({ kind: 'web', url: 'javascript:alert(1)' }).link).toBeNull();
		expect(sourceText({ kind: 'person' }).text).toBe('von dir genannt');
		expect(keptText('it is used by a booking')).toBe('Bleibt: Es gibt eine Beauftragung dazu');
	});

	it('shows an option with its price as one', () => {
		const fields = [
			{ field: 'option', to: 'Eiche' },
			{ field: 'option_price_cents', to: 90_000 },
			{ field: 'option', to: 'Buche' }
		];
		const list = details({ op: 'add_decision', fields });
		expect(list).toHaveLength(2);
		expect(fieldValue('option', list[0].to, 'EUR')).toMatch(/^Eiche \(900,00/);
	});
});

describe('where a proposal stands', () => {
	const p = (more: Partial<Proposal>): Proposal => ({
		id: 'p1',
		summary: '',
		state: 'proposed',
		items: [sub('Ölen')],
		...more
	});
	it('says so in words', () => {
		expect(stateText(p({}))).toBe('Vorschlag, noch nichts geändert');
		expect(stateText(p({ ask: 'web' }))).toContain('das Web benutzt');
		expect(stateText(p({ state: 'applied', auto: true }))).toBe('Ohne Nachfrage übernommen');
		expect(stateText(p({ state: 'undone', items: [{ ...sub('x'), state: 'kept' }] }))).toBe(
			'Teilweise rückgängig gemacht'
		);
	});
});

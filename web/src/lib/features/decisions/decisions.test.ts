import { beforeEach, describe, expect, it, vi } from 'vitest';
import type { Decision, Id, ProjectDecision, TaskSummary } from '$lib/api';
import { parseMoney } from '$lib/i18n/format';
import {
	draftOf,
	dropDraft,
	emptyDraft,
	hasFormDraft,
	keepDraft,
	keepForm,
	readForm
} from './drafts';
import { sweepDrafts } from '$lib/features/task/drafts';
import { session } from '$lib/stores/session.svelte';
import {
	keyForOption,
	moveItem,
	optionIndexForKey,
	parseReview,
	priceMarks,
	priceText,
	readPrice,
	sortDecisions,
	splitCover
} from './logic';
import { Review } from './review.svelte';

const decision = (id: Id, part: Partial<Decision> = {}): Decision => ({
	id,
	task_id: id * 10,
	question: `Question ${id}?`,
	context: null,
	state: 'open',
	options: [1, 2].map((n) => ({
		id: id * 100 + n,
		title: `Option ${n}`,
		description: null,
		price_cents: null,
		position: n,
		tasks: []
	})),
	chosen_option_id: null,
	rationale: null,
	tasks: [],
	decided_by: null,
	decided_at: null,
	created_by: { id: 1, name: 'Maja', email: '', avatar_url: null },
	created_at: '2026-12-01T10:00:00Z',
	updated_at: '2026-12-01T10:00:00Z',
	...part
});
const entry = (id: Id, part: Partial<Decision> = {}): ProjectDecision => ({
	decision: decision(id, part),
	task: { id: id * 10, ref: `BAD-${id}` } as TaskSummary,
	effective_priority: 'medium'
});
const decided = (id: Id, option: Id, rationale: string | null = null): Partial<Decision> => ({
	state: 'decided',
	chosen_option_id: option,
	rationale,
	updated_at: '2026-12-02T10:00:00Z'
});

describe('splitCover', () => {
	it('takes the first picture on a line of its own', () => {
		expect(splitCover('**42 €**\n\n![a \\[b\\]](/api/v1/attachments/1/raw)\n\n- warm')).toEqual({
			cover: { src: '/api/v1/attachments/1/raw', alt: 'a [b]' },
			body: '**42 €**\n\n- warm'
		});
	});
	it('leaves pictures in a sentence, in code and with a bad address alone', () => {
		for (const text of [
			'see ![a](/a.png) here',
			'```\n![a](/a.png)\n```',
			'![a](javascript:alert)',
			''
		])
			expect(splitCover(text)).toEqual({ cover: null, body: text });
		expect(splitCover(null)).toEqual({ cover: null, body: '' });
	});
});

describe('helpers', () => {
	it('maps number keys and back', () => {
		expect(['1', '9', '0', 'a', 'F1'].map(optionIndexForKey)).toEqual([0, 8, 9, null, null]);
		expect([0, 9, 10].map(keyForOption)).toEqual(['1', '0', null]);
	});
	it('reads the review parameter', () => {
		expect(parseReview(null)).toEqual({ on: false, startId: null });
		expect(parseReview('')).toEqual({ on: true, startId: null });
		expect(parseReview('12')).toEqual({ on: true, startId: 12 });
		expect(parseReview('x1')).toEqual({ on: true, startId: null });
	});
	it('moves and sorts', () => {
		expect(moveItem([1, 2, 3], 0, 2)).toEqual([2, 3, 1]);
		const list = [decision(1, decided(1, 101)), decision(3), decision(2)];
		expect(sortDecisions(list).map((d) => d.id)).toEqual([2, 3, 1]);
	});
	it('keeps a draft only while there is something in it', () => {
		keepDraft(7, { ...emptyDraft(), question: 'Which?' });
		expect(draftOf(7)?.question).toBe('Which?');
		keepDraft(7, emptyDraft());
		expect(draftOf(7)).toBeUndefined();
	});
	it('keeps a new decision whole, for the user who wrote it, and not for ever', () => {
		const owner = vi.spyOn(session, 'ownerId', 'get').mockReturnValue(1);
		const draft = emptyDraft();
		draft.question = 'Which?';
		draft.options[1] = { key: 5, title: 'B', description: 'big', price: '2,50', details: true };
		keepDraft(7, draft);
		draft.options[1].key = 2; // numbered anew
		expect(draftOf(7)).toEqual(draft);
		expect(draftOf(8)).toBeUndefined();
		owner.mockReturnValue(2);
		expect(draftOf(7)).toBeUndefined();
		owner.mockReturnValue(1);
		sweepDrafts(Date.now() + 31 * 86_400_000);
		expect(draftOf(7)).toBeUndefined();
		keepDraft(7, draft);
		dropDraft(7);
		expect(draftOf(7)).toBeUndefined();
		owner.mockRestore();
	});
	it('keeps what a form started from, and nothing while it is unchanged', () => {
		const saved = { title: 'Oak', price: '' };
		keepForm(7, 'option-3', saved, saved);
		expect(hasFormDraft(7, 'option-3')).toBe(false);
		keepForm(7, 'option-3', { title: 'Oak, oiled', price: '' }, saved);
		expect(readForm(7, 'option-3', { title: 'Ash', price: '9' })).toEqual({
			values: { title: 'Oak, oiled', price: '' },
			base: saved
		});
		localStorage.clear();
	});
});

describe('Review', () => {
	const save = vi.fn(async (id: Id, option: Id, rationale: string | null) =>
		decision(id, decided(id, option, rationale))
	);
	let review: Review;
	const at = () => review.current?.entry.decision.id;
	beforeEach(() => {
		save.mockClear();
		review = new Review({ decide: save });
		review.start([entry(1), entry(2), entry(3)]);
	});

	it('goes through the queue to the summary', async () => {
		expect(review.canDecide).toBe(false);
		await review.decide();
		expect(at()).toBe(1);
		review.pickAt(1);
		review.setRationale('  warm ');
		await review.decide();
		expect(save).toHaveBeenCalledWith(1, 102, 'warm');
		expect(at()).toBe(2);
		review.skip();
		review.pickAt(0);
		await review.decide();
		expect(review.phase).toBe('summary');
		expect(review.decided).toHaveLength(2);
		expect(review.left.map((s) => s.entry.decision.id)).toEqual([2]);
		review.again();
		expect(at()).toBe(2);
	});

	it('starts in the middle and comes back to the ones before', async () => {
		review.start([entry(1), entry(2), entry(3)], 3);
		expect(at()).toBe(3);
		review.pickAt(0);
		await review.decide();
		expect(at()).toBe(1);
	});

	it('goes back, keeps the answer and only saves a change', async () => {
		review.pickAt(0);
		await review.decide();
		review.back();
		expect(review.current?.picked).toBe(101);
		expect(review.unchanged).toBe(true);
		await review.decide();
		expect(save).toHaveBeenCalledTimes(1);
		expect(at()).toBe(2);
		review.back();
		review.pickAt(1);
		await review.decide();
		expect(save).toHaveBeenCalledTimes(2);
	});

	it('stays on the question when saving fails', async () => {
		save.mockRejectedValueOnce(new Error('offline'));
		review.pickAt(0);
		await expect(review.decide()).rejects.toThrow('offline');
		expect(at()).toBe(1);
		expect(review.current?.picked).toBe(101);
		expect(review.busy).toBe(false);
	});

	it('shows what somebody else decided, and an older list changes nothing', async () => {
		review.sync([entry(1, decided(1, 102)), entry(2), entry(3)]);
		expect(review.current).toMatchObject({ state: 'elsewhere', picked: 102 });
		review.skip();
		review.pickAt(0);
		await review.decide();
		review.sync([entry(1, decided(1, 102)), entry(2), entry(3)]);
		expect(review.steps[1].state).toBe('decided');
	});

	it('drops deleted decisions and picks of deleted options', () => {
		review.skip();
		review.pickAt(1);
		const { options } = decision(2);
		review.sync([entry(2, { options: options.slice(0, 1) }), entry(3)]);
		expect(at()).toBe(2);
		expect(review.current?.picked).toBeNull();
		review.sync([entry(3)]);
		expect(at()).toBe(3);
		review.sync([]);
		expect(review.phase).toBe('empty');
	});
});

describe('prices of options', () => {
	const marks = (...prices: (number | null)[]) =>
		[...priceMarks(prices.map((price_cents, id) => ({ id, price_cents }))).values()].map((m) =>
			m.cheapest ? 'cheapest' : m.more !== null ? `+${m.more}` : m.compared ? '-' : ''
		);

	it('mark the cheapest of at least two and say how much more the others are', () => {
		expect(marks(275000, 240000, 310000)).toEqual(['+35000', 'cheapest', '+70000']);
		expect(marks(240000)).toEqual(['-']);
		expect(marks()).toEqual([]);
	});
	it('leave an option without a price out: it is not free', () => {
		expect(marks(null, 240000, 275000)).toEqual(['-', 'cheapest', '+35000']);
		expect(marks(null, 240000)).toEqual(['-', '-']);
		expect(marks(null, null)).toEqual(['', '']);
	});
	it('count a real zero as a price', () => {
		expect(marks(0, 5000)).toEqual(['cheapest', '+5000']);
	});
	it('mark nothing when all cost the same, and both of two that share the lowest price', () => {
		expect(marks(5000, 5000)).toEqual(['-', '-']);
		expect(marks(5000, 5000, 7000)).toEqual(['cheapest', 'cheapest', '+2000']);
	});

	it('are read the way people type them', () => {
		const read = (text: string) => readPrice(text, parseMoney);
		for (const text of [
			'2.400',
			'2400,00',
			'2400',
			'2.400,00 €',
			'€ 2,400.00',
			'2400 EUR',
			'2400 Euro'
		])
			expect(read(text), text).toEqual({ ok: true, cents: 240000 });
		expect(read('12,5')).toEqual({ ok: true, cents: 1250 });
		expect(read('0')).toEqual({ ok: true, cents: 0 });
		expect(read('  ')).toEqual({ ok: true, cents: null });
		for (const text of ['-5', 'ca. 2400', '2x 1200', 'viel', '€'])
			expect(read(text), text).toEqual({ ok: false, error: 'invalid' });
		expect(read('1000000000')).toEqual({ ok: true, cents: 100_000_000_000 });
		expect(read('1000000000,01')).toEqual({ ok: false, error: 'tooHigh' });
	});
	it('go back into the field without grouping', () => {
		expect(priceText(240000, 'de-DE')).toBe('2400,00');
		expect(priceText(240050, 'en-GB')).toBe('2400.50');
		expect(priceText(null, 'de-DE')).toBe('');
		expect(readPrice(priceText(123456, 'de-DE'), parseMoney)).toEqual({ ok: true, cents: 123456 });
	});
	it('keep a draft that has only a price', () => {
		const draft = emptyDraft();
		draft.options[0].price = '2400';
		keepDraft(7, draft);
		expect(draftOf(7)).toBeDefined();
	});
});

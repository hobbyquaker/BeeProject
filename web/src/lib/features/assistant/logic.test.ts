import { beforeEach, describe, expect, it } from 'vitest';
import type { AssistantEvent, ToolEvent, UsageEvent } from '$lib/api';
import { ApiError } from '$lib/api/http';
import { i18n } from '$lib/i18n/index.svelte';
import {
	actionsOf,
	apply,
	codeText,
	cost,
	EMPTY,
	failure,
	fullness,
	noteLine,
	settle,
	tokens,
	toolLine,
	turnTokens,
	turnWeb,
	type Shown
} from './logic';

let seq = 0;
const ev = (e: Omit<AssistantEvent, 'seq' | 'time'>): AssistantEvent => ({
	...e,
	seq: ++seq,
	time: '2026-12-23T10:00:00Z'
});
const label = { en: 'Reads tasks', de: 'Liest Aufgaben' };
const tool = (more: Partial<ToolEvent> = {}): ToolEvent => ({
	id: 't1',
	name: 'list_tasks',
	label,
	done: false,
	...more
});
const kinds = (s: Shown) => s.items.map((i) => i.kind);

beforeEach(() => {
	seq = 0;
	i18n.set('en');
});

describe('a conversation from its events', () => {
	it('joins text, keeps a tool on its line and ends idle', () => {
		const events = [
			ev({ type: 'user', text: 'What is due?' }),
			ev({ type: 'state', state: 'thinking' }),
			ev({ type: 'tool', tool: tool({ desc: 'Bath' }) }),
			ev({ type: 'tool', tool: tool({ done: true }) }),
			ev({ type: 'text', text: 'Two ' }),
			ev({ type: 'text', text: 'things.' }),
			ev({ type: 'state', state: 'done' }),
			ev({ type: 'state', state: 'idle' })
		];
		const s = apply(EMPTY, events);
		expect(kinds(s)).toEqual(['user', 'tool', 'answer']);
		expect(s.items[1]).toMatchObject({ seq: 3, tool: { done: true, desc: 'Bath' } });
		expect(s.items[2]).toMatchObject({ text: 'Two things.' });
		expect(s.state).toBe('');
		expect(s.seq).toBe(8);
	});

	it('gives the same in one piece, one by one, and with events that come twice', () => {
		const events = [
			ev({ type: 'user', text: 'a' }),
			ev({ type: 'text', text: 'b' }),
			ev({ type: 'text', text: 'c' }),
			ev({ type: 'user', text: 'd' }),
			ev({ type: 'text', text: 'e' })
		];
		const whole = apply(EMPTY, events);
		let single = EMPTY;
		for (const e of events) single = apply(single, [e]);
		expect(single).toEqual(whole);
		expect(apply(apply(EMPTY, events.slice(0, 3)), events)).toEqual(whole);
	});

	it('says once that it was stopped, and no step goes on turning', () => {
		const s = settle(
			apply(EMPTY, [
				ev({ type: 'user', text: 'a' }),
				ev({ type: 'tool', tool: tool() }),
				ev({ type: 'state', state: 'stopped' }),
				ev({ type: 'state', state: 'idle' })
			])
		);
		expect(s.items.at(-1)).toMatchObject({ kind: 'error', code: 'stopped' });
		expect(s.items[1]).toMatchObject({ tool: { done: true, failed: true } });
	});

	it('puts a newer state of a proposal where its card stands', () => {
		const proposal = { id: 'p1', state: 'proposed' } as AssistantEvent['proposal'];
		const s = apply(EMPTY, [
			ev({ type: 'proposal', proposal }),
			ev({ type: 'text', text: 'There.' }),
			ev({ type: 'proposal', proposal: { ...proposal!, state: 'applied' } })
		]);
		expect(kinds(s)).toEqual(['proposal', 'answer']);
		expect(s.items[0]).toMatchObject({ seq: 1, proposal: { state: 'applied' } });
	});

	it('shows sources only when there are some', () => {
		const s = apply(EMPTY, [
			ev({ type: 'sources', sources: [] }),
			ev({ type: 'sources', sources: [{ url: 'https://example.org' }] })
		]);
		expect(kinds(s)).toEqual(['sources']);
	});

	it('takes a note back, and turns a suggestion into a note, on the same line', () => {
		const note = { id: 4, scope: 'shared', text: 'The plumber is Mr. Rohr' } as const;
		const s = apply(EMPTY, [
			ev({ type: 'note', note: { action: 'pending', pending: 'n1', note } }),
			ev({ type: 'text', text: 'Shall I?' }),
			ev({ type: 'note', note: { action: 'remembered', pending: 'n1', note } }),
			ev({ type: 'note', note: { action: 'undone', of: 3, note } })
		]);
		expect(kinds(s)).toEqual(['note', 'answer']);
		expect(s.items[0]).toMatchObject({ seq: 1, at: 3, undone: true });
		expect(noteLine({ action: 'remembered', note })).toBe(
			'Noted for everybody: The plumber is Mr. Rohr'
		);
	});
});

describe('words', () => {
	it('names a step in the language of the page', () => {
		expect(toolLine(tool({ desc: 'Bath' }))).toBe('Reads tasks: Bath');
		i18n.set('de');
		expect(toolLine(tool({ desc: 'Bad' }))).toBe('Liest Aufgaben: Bad');
	});
	it('shortens an address to its host', () => {
		const reads = { en: 'Reads', de: 'Liest' };
		expect(toolLine(tool({ label: reads, desc: 'https://www.obi.de/p/1?x=2' }))).toBe(
			'Reads obi.de/…'
		);
	});
	it('has words for the codes of the provider and the assistant, in both spellings', () => {
		for (const code of ['auth', 'no-tools', 'max_tokens', 'not_ready', 'interrupted', 'limit'])
			expect(codeText(code), code).toBeTruthy();
		expect(codeText('something')).toBeNull();
	});
	it('does not blame the provider when this server is away', () => {
		expect(failure(new ApiError(0, 'network', 'x'))).not.toBe(codeText('network'));
		expect(failure(new ApiError(409, 'busy' as 'conflict', 'x'))).toBe(codeText('busy'));
	});
	it('writes tokens and cost short', () => {
		expect([950, 1234, 12_345, 999_600, 2_400_000].map((n) => tokens(n, 'en-GB'))).toEqual([
			'950',
			'1.2k',
			'12k',
			'1M',
			'2.4M'
		]);
		const u = { cost: 0.0312, approx: true, context: 75, budget: 100 } as UsageEvent;
		expect(cost(u, 'de-DE')).toBe('≈ $0,031');
		expect(cost({ ...u, cost: undefined }, 'de-DE')).toBe('');
		expect(fullness(u)).toBe(0.75);
	});
});

describe('what one click can do about an error', () => {
	it('gives every error its action, and never the advice to start over', () => {
		expect(actionsOf('full', false)).toEqual(['continue']);
		expect(actionsOf('max_tokens', false)).toEqual(['continue']);
		expect(actionsOf('stopped', false)).toEqual(['continue']);
		expect(actionsOf('interrupted', false)).toEqual(['resend']);
		expect(actionsOf('rate', false)).toEqual(['resend']);
		expect(actionsOf('request', false)).toEqual(['resend', 'carry']);
		expect(actionsOf('request', true)).toEqual(['resend', 'carry', 'settings']);
		expect(actionsOf('busy', false)).toEqual(['stop']);
	});
	it('offers the settings to an admin only', () => {
		for (const code of ['auth', 'model', 'config', 'no-tools']) {
			expect(actionsOf(code, true)).toEqual(['settings', 'resend']);
			expect(actionsOf(code, false)).toEqual(['resend']);
		}
		for (const code of ['limit', 'not_ready', 'off']) {
			expect(actionsOf(code, true)).toEqual(['settings']);
			expect(actionsOf(code, false)).toEqual([]);
		}
		expect(actionsOf('refusal', true)).toEqual([]);
	});
	it('says nowhere to begin a new conversation', () => {
		for (const locale of ['de', 'en'] as const) {
			i18n.set(locale);
			for (const code of ['full', 'budget', 'request', 'interrupted', 'max_tokens', 'unknown'])
				expect(codeText(code)).not.toMatch(/Beginne|neues Gespräch|new one|new conversation/i);
		}
	});
});

describe('quiet lines and the usage of an answer', () => {
	it('shows a rollover and a continuation as lines, and goes on', () => {
		const shown = apply(EMPTY, [
			ev({ type: 'state', state: 'carried', text: 'Spüler' }),
			ev({ type: 'user', text: 'Und der leiseste?' }),
			ev({ type: 'state', state: 'rolled', code: 'length' }),
			ev({ type: 'text', text: 'M3.' }),
			ev({ type: 'state', state: 'done' })
		]);
		expect(shown.items.map((i) => (i.kind === 'line' ? i.what : i.kind))).toEqual([
			'carried',
			'user',
			'rolled',
			'answer'
		]);
		expect(shown.state).toBe('');
	});
	it('says what an answer did on the web', () => {
		i18n.set('de');
		const u = {
			total: { input: 1, output: 1, cache_read: 0, cache_write: 0 },
			turn: {
				input: 41_000,
				output: 900,
				cache_read: 20_000,
				cache_write: 0,
				web_searches: 2,
				web_fetches: 1
			},
			context: 61_900,
			budget: 300_000,
			today: 0
		} satisfies UsageEvent;
		expect(turnTokens(u)).toBe(61_900);
		expect(turnWeb(u)).toBe('2 Suchen, 1 Seite gelesen');
		expect(turnWeb({ ...u, turn: undefined })).toBe('');
	});
});

/**
 * What the assistant's panel shows, as plain functions: the conversation as its events build it up,
 * and the words for errors, tokens and cost.
 */
import type {
	AssistantEvent,
	NoteEvent,
	Proposal,
	ProviderKind,
	Source,
	ToolEvent,
	UsageEvent
} from '$lib/api';
import { ApiError } from '$lib/api/http';
import { i18n } from '$lib/i18n/index.svelte';
import { errorMessage } from '$lib/utils/errors';
import { t } from './messages';

/** One item of the conversation. `seq` is that of the event it began with, its key in the list. */
export type Item =
	| { kind: 'user'; seq: number; text: string }
	| { kind: 'answer'; seq: number; text: string }
	| { kind: 'tool'; seq: number; tool: ToolEvent }
	| { kind: 'proposal'; seq: number; proposal: Proposal }
	/** `at`: the event its Undo takes back (a suggestion becomes a note later). */
	| { kind: 'note'; seq: number; at: number; event: NoteEvent; undone?: boolean }
	| { kind: 'sources'; seq: number; sources: Source[] }
	| { kind: 'error'; seq: number; code: string };

export interface Shown {
	items: Item[];
	/** What it does now: '' nothing. */
	state: '' | 'thinking' | 'writing' | 'calling';
	usage: UsageEvent | null;
	/** The last event taken. */
	seq: number;
}

export const EMPTY: Shown = { items: [], state: '', usage: null, seq: 0 };

/** Put a proposal's newer state where its card stands. */
function putProposal(items: Item[], proposal: Proposal, seq: number) {
	const at = items.findIndex((i) => i.kind === 'proposal' && i.proposal.id === proposal.id);
	if (at >= 0) items[at] = { kind: 'proposal', seq: items[at].seq, proposal };
	else items.push({ kind: 'proposal', seq, proposal });
}

/** A note's line changes where it stands: a suggestion that was answered, an Undo. */
function putNote(items: Item[], event: NoteEvent, seq: number) {
	const at = items.findIndex(
		(i) =>
			i.kind === 'note' &&
			(event.action === 'undone'
				? i.at === event.of
				: !!event.pending && i.event.pending === event.pending)
	);
	const before = items[at];
	if (before?.kind !== 'note') {
		if (event.action !== 'undone') items.push({ kind: 'note', seq, at: seq, event });
	} else if (event.action === 'undone') items[at] = { ...before, undone: true };
	else items[at] = { ...before, at: seq, event };
}

/**
 * Take new events. Text joins the answer before it, a tool's later event replaces its line. An
 * event seen before changes nothing, so a stream may start again anywhere.
 */
export function apply(shown: Shown, events: readonly AssistantEvent[]): Shown {
	const items = [...shown.items];
	let { state, usage, seq } = shown;
	for (const e of events) {
		if (e.seq <= seq) continue;
		seq = e.seq;
		const last = items.at(-1);
		switch (e.type) {
			case 'user':
				items.push({ kind: 'user', seq, text: e.text ?? '' });
				state = 'thinking';
				break;
			case 'text':
				if (last?.kind === 'answer')
					items[items.length - 1] = { ...last, text: last.text + (e.text ?? '') };
				else items.push({ kind: 'answer', seq, text: e.text ?? '' });
				state = 'writing';
				break;
			case 'tool': {
				const tool = e.tool!;
				const at = items.findIndex((i) => i.kind === 'tool' && i.tool.id === tool.id);
				const before = items[at];
				if (before?.kind === 'tool')
					// The end of a web search does not say again what was searched for.
					items[at] = { ...before, tool: { ...tool, desc: tool.desc || before.tool.desc } };
				else items.push({ kind: 'tool', seq, tool });
				state = 'calling';
				break;
			}
			case 'usage':
				usage = e.usage ?? usage;
				break;
			case 'proposal':
				if (e.proposal) putProposal(items, e.proposal, seq);
				break;
			case 'note':
				if (e.note) putNote(items, e.note, seq);
				break;
			case 'sources':
				if (e.sources?.length) items.push({ kind: 'sources', seq, sources: e.sources });
				break;
			case 'error':
				items.push({ kind: 'error', seq, code: e.code ?? 'unknown' });
				break;
			case 'state':
				if (e.state === 'done' || e.state === 'idle' || e.state === 'error') state = '';
				else if (e.state === 'stopped') {
					state = '';
					if (last?.kind !== 'error') items.push({ kind: 'error', seq, code: 'stopped' });
				} else if (e.state === 'calling' || e.state === 'tools') state = 'calling';
				else if (e.state === 'thinking' && state !== 'writing') state = 'thinking';
				break;
		}
	}
	return { items, state, usage, seq };
}

/** Nothing runs any more: a tool that never answered (a stop, a restart) does not spin for ever. */
export function settle(shown: Shown): Shown {
	return {
		...shown,
		state: '',
		items: shown.items.map((i) =>
			i.kind === 'tool' && !i.tool.done
				? { ...i, tool: { ...i.tool, done: true, failed: true } }
				: i
		)
	};
}

export function replaceProposal(shown: Shown, proposal: Proposal): Shown {
	const items = [...shown.items];
	putProposal(items, proposal, shown.seq + 0.5);
	return { ...shown, items };
}

export function noteLine({ action, note }: NoteEvent): string {
	const text = note.text;
	const shared = note.scope === 'shared';
	if (action === 'pending') return t(shared ? 'note.askShared' : 'note.ask', { text });
	if (action === 'declined') return t('note.declined', { text });
	if (action === 'forgot') return t('note.forgot', { text });
	return t(shared ? 'note.rememberedShared' : 'note.remembered', { text });
}

const ERRORS = [
	'auth',
	'rate',
	'model',
	'network',
	'timeout',
	'no-tools',
	'refusal',
	'max-tokens',
	'limit',
	'full',
	'stopped',
	'clock',
	'redirect',
	'config',
	'not-ready',
	'busy',
	'interrupted',
	'request',
	'provider',
	'empty',
	'budget',
	'state',
	'off',
	'invalid',
	'unknown'
] as const;

/** An error code of the assistant or its provider in words for everybody; null for any other. */
export function codeText(code: string): string | null {
	const known = ERRORS.find((c) => c === code.replaceAll('_', '-'));
	return known ? t(`error.${known}`) : null;
}

/** Words for anything that went wrong with a request. */
export function failure(e: unknown): string {
	// `network` of the client means this server, not the provider.
	if (e instanceof ApiError && e.status > 0) return codeText(e.code) ?? errorMessage(e);
	return errorMessage(e);
}

/** The line of a step, in the words the server has for the tool. */
export function toolLine(tool: ToolEvent): string {
	const what = tool.label?.[i18n.locale] || tool.name;
	if (!tool.desc) return what;
	// An address: whose page it is says enough.
	if (/^https?:\/\//i.test(tool.desc)) return `${what} ${host(tool.desc)}/…`;
	return `${what}: ${tool.desc}`;
}

/** The host of an address, as people know it. */
export function host(address: string): string {
	try {
		return new URL(address).hostname.replace(/^www\./, '');
	} catch {
		return address;
	}
}

export function kindName(kind: ProviderKind | string): string {
	if (kind === 'anthropic' || kind === 'openai' || kind === 'openrouter') return t(`kind.${kind}`);
	return t('kind.compatible');
}

/** A number of tokens, short: 950, 12.3k, 1.2M. */
export function tokens(n: number, tag: string): string {
	const f = (v: number, digits: number) => v.toLocaleString(tag, { maximumFractionDigits: digits });
	if (n < 1000) return f(n, 0);
	if (n < 999_500) return `${f(n / 1000, n < 9950 ? 1 : 0)}k`;
	return `${f(n / 1_000_000, 1)}M`;
}

export function totalTokens(u: UsageEvent | null): number {
	if (!u) return 0;
	const { input, output, cache_read, cache_write } = u.total;
	return input + output + cache_read + cache_write;
}

/** US dollars as the providers bill them; "≈" when calculated from the price list. */
export function cost(u: UsageEvent | null, tag: string): string {
	if (!u || u.cost === undefined || u.cost === null) return '';
	const digits = u.cost < 0.1 ? 3 : 2;
	const n = u.cost.toLocaleString(tag, {
		minimumFractionDigits: digits,
		maximumFractionDigits: digits
	});
	return `${u.approx ? '≈ ' : ''}$${n}`;
}

/** How full the conversation is, 0 to 1. */
export function fullness(u: UsageEvent | null): number {
	return u?.budget ? Math.min(1, u.context / u.budget) : 0;
}

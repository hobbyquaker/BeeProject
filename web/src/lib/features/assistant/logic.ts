/**
 * What the assistant's panel shows, as plain functions: the conversation as its events build it up,
 * and the words for errors, tokens and cost.
 */
import type {
	AssistantEvent,
	AssistantFile,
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
	| { kind: 'user'; seq: number; text: string; files: AssistantFile[] }
	| { kind: 'answer'; seq: number; text: string }
	| { kind: 'tool'; seq: number; tool: ToolEvent }
	| { kind: 'proposal'; seq: number; proposal: Proposal }
	/** `at`: the event its Undo takes back (a suggestion becomes a note later). */
	| { kind: 'note'; seq: number; at: number; event: NoteEvent; undone?: boolean }
	| { kind: 'sources'; seq: number; sources: Source[] }
	/** A quiet line: older details were set aside, or the conversation continues another one. */
	| { kind: 'line'; seq: number; what: 'rolled' | 'carried'; text: string }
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
				items.push({ kind: 'user', seq, text: e.text ?? '', files: e.attachments ?? [] });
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
				if (e.state === 'rolled' || e.state === 'carried')
					items.push({ kind: 'line', seq, what: e.state, text: e.text ?? '' });
				else if (e.state === 'done' || e.state === 'idle' || e.state === 'error') state = '';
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
	'file-type',
	'file-heic',
	'file-broken',
	'file-locked',
	'file-pages',
	'file-long',
	'file-pixels',
	'file-empty',
	'file-gone',
	'files-many',
	'files-long',
	'unknown'
] as const;

/** An error code of the assistant or its provider in words for everybody; null for any other. */
export function codeText(code: string): string | null {
	const known = ERRORS.find((c) => c === code.replaceAll('_', '-'));
	return known ? t(`error.${known}`) : null;
}

/** What one click can do about something that went wrong. */
export type Action = 'continue' | 'resend' | 'carry' | 'settings' | 'stop';

/**
 * The actions that resolve an error, the first one first. `admin`: the settings are theirs to
 * change. Nothing where only other words help (the model declined) or only time (the daily limit,
 * for somebody who cannot raise it).
 */
export function actionsOf(code: string, admin: boolean): Action[] {
	const settings: Action[] = admin ? ['settings'] : [];
	switch (code.replaceAll('_', '-')) {
		case 'full':
		case 'max-tokens':
		case 'stopped':
			return ['continue'];
		case 'rate':
		case 'network':
		case 'timeout':
		case 'provider':
		case 'empty':
		case 'interrupted':
		case 'unknown':
			return ['resend'];
		case 'request':
			return ['resend', 'carry', ...settings];
		case 'auth':
		case 'model':
		case 'config':
		case 'no-tools':
		case 'clock':
		case 'redirect':
			return [...settings, 'resend'];
		case 'limit':
		case 'budget':
		case 'not-ready':
		case 'off':
			return settings;
		case 'busy':
			return ['stop'];
	}
	return [];
}

export function actionLabel(a: Action): string {
	return t(`action.${a}`);
}

/** The code of a request that failed, '' when it has none of the assistant's. */
export function failureCode(e: unknown): string {
	return e instanceof ApiError && e.status > 0 && codeText(e.code) ? e.code : '';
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

/** The tokens of the last answer. */
export function turnTokens(u: UsageEvent | null): number {
	if (!u?.turn) return 0;
	const { input, output, cache_read, cache_write } = u.turn;
	return input + output + cache_read + cache_write;
}

/** What the last answer did on the web, in words; '' when nothing. */
export function turnWeb(u: UsageEvent | null): string {
	const searches = u?.turn?.web_searches ?? 0;
	const pages = u?.turn?.web_fetches ?? 0;
	return [
		searches ? t('foot.searches', { count: searches }) : '',
		pages ? t('foot.pages', { count: pages }) : ''
	]
		.filter(Boolean)
		.join(', ');
}

/** A cost in US dollars, as the footer writes it. */
export function money(amount: number | undefined | null, approx: boolean, tag: string): string {
	if (amount === undefined || amount === null) return '';
	const digits = amount < 0.1 ? 3 : 2;
	const n = amount.toLocaleString(tag, {
		minimumFractionDigits: digits,
		maximumFractionDigits: digits
	});
	return `${approx ? '≈ ' : ''}$${n}`;
}

/** US dollars as the providers bill them; "≈" when calculated from the price list. */
export function cost(u: UsageEvent | null, tag: string): string {
	return money(u?.cost, u?.approx ?? false, tag);
}

/** How near the conversation is to setting its older details aside, 0 to 1. */
export function fullness(u: UsageEvent | null): number {
	return u?.budget ? Math.min(1, u.context / u.budget) : 0;
}

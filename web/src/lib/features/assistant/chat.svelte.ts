/**
 * The conversations of the signed-in user and the one that is open. A message starts a job on the
 * server; its steps come back as numbered events, over a stream or, where that does not get through,
 * by asking again. The state lives here and not in the panel, so closing it loses nothing, and all of
 * it can be had again from the server: after a reload, on another device.
 */
import {
	api,
	assistantEventsUrl,
	isApiError,
	type AssistantEvent,
	type Conversation,
	type Proposal
} from '$lib/api';
import { goto } from '$app/navigation';
import { i18n } from '$lib/i18n/index.svelte';
import { assistant } from './assistant.svelte';
import { messageContext } from './context';
import { files } from './files.svelte';
import { addressBookChanged } from '$lib/features/contractors/changed';
import { touchesProviders } from './proposal';
import {
	apply,
	EMPTY,
	failure,
	failureCode,
	replaceProposal,
	settle,
	type Action,
	type Item,
	type Shown
} from './logic';
import { t } from './messages';

const RETRY = [500, 1000, 2000, 5000, 10_000];

let list = $state.raw<Conversation[]>([]);
let current = $state.raw<Conversation | null>(null);
let shown = $state.raw<Shown>(EMPTY);
let text = $state('');
let loading = $state(false);
let sending = $state(false);
let stopping = $state(false);
/** A request that failed, in words; the state line shows it until the next one. */
let error = $state<string | null>(null);
/** Its code, when it is one of the assistant's: what a button beside it can do depends on it. */
let errorCode = $state('');
function fail(e: unknown) {
	error = failure(e);
	errorCode = failureCode(e);
}
function clear() {
	error = null;
	errorCode = '';
}
let lost = $state(false);
/** The proposal or note that is being acted on. */
let acting = $state<number | string | null>(null);

const running = $derived(sending || shown.state !== '' || (current?.running ?? false));

let source: EventSource | null = null;
let timer: ReturnType<typeof setTimeout> | undefined;
let attempt = 0;
/** Counts up with every change of the conversation: an answer for the one before is dropped. */
let round = 0;
let starting: Promise<void> | null = null;

function deaf() {
	source?.close();
	source = null;
	clearTimeout(timer);
	attempt = 0;
	lost = false;
}

function take(events: readonly AssistantEvent[]) {
	if (events.length) shown = apply(shown, events);
}

/** Follow the running turn from the last event seen. */
function listen() {
	if (!current || source) return;
	const mine = round;
	const id = current.id;
	const es = (source = new EventSource(assistantEventsUrl(id, shown.seq)));
	const onevent = (m: MessageEvent<string>) => {
		if (mine !== round) return;
		attempt = 0;
		lost = false;
		const e = JSON.parse(m.data) as AssistantEvent;
		take([e]);
		if (e.proposal && touchesProviders(e.proposal)) addressBookChanged();
	};
	es.onmessage = onevent;
	es.addEventListener('end', () => {
		if (source === es) deaf();
		if (mine === round) void finish(id);
	});
	es.onerror = () => {
		// The browser would start again with the address it began with; we know better where we are.
		es.close();
		if (source !== es || mine !== round) return;
		source = null;
		if (attempt > 0) lost = true;
		timer = setTimeout(() => void catchUp(id), RETRY[Math.min(attempt++, RETRY.length - 1)]);
	};
}

/** After a lost stream, or a while away: how it stands, and what was missed. */
async function catchUp(id: string) {
	const mine = round;
	try {
		const now = await api.assistant.conversation(id);
		if (mine !== round) return;
		lost = false;
		current = now;
		remember(now);
		// The stream begins after the last event seen, and ends at once when nothing runs.
		if (now.running || now.seq > shown.seq) listen();
		else shown = settle(shown);
	} catch (e) {
		if (mine !== round) return;
		if (isApiError(e, 'not_found')) return fresh();
		lost = true;
		timer = setTimeout(() => void catchUp(id), RETRY[Math.min(attempt++, RETRY.length - 1)]);
	}
}

/** The turn is over: the title, the usage and whether there is room for more. */
async function finish(id: string) {
	const mine = round;
	shown = settle(shown);
	if (current) current = { ...current, running: false };
	void assistant.refresh();
	try {
		const now = await api.assistant.conversation(id);
		if (mine !== round) return;
		// Another device may have asked something in this moment.
		current = now;
		remember(now);
		if (now.running) listen();
	} catch {
		// The conversation stays readable as it is.
	}
}

function remember(c: Conversation) {
	list = [c, ...list.filter((x) => x.id !== c.id)];
}

async function open(id: string) {
	deaf();
	const mine = ++round;
	clear();
	loading = true;
	try {
		const [view, out] = await Promise.all([
			api.assistant.conversation(id),
			api.assistant.events(id, 0)
		]);
		if (mine !== round) return;
		current = { ...view, running: out.running };
		shown = apply(EMPTY, out.events);
		if (out.running) listen();
		else shown = settle(shown);
	} catch (e) {
		if (mine !== round) return;
		if (isApiError(e, 'not_found')) {
			list = list.filter((x) => x.id !== id);
			fresh();
		} else fail(e);
	} finally {
		if (mine === round) loading = false;
	}
}

/** Begin anew; the conversation itself is made with the first message. */
function fresh() {
	deaf();
	round++;
	current = null;
	shown = EMPTY;
	clear();
	loading = false;
}

async function loadList() {
	list = await api.assistant.conversations();
}

/** When the panel opens: the newest conversation, as it is on the server now. */
function start(): Promise<void> {
	return (starting ??= (async () => {
		loading = true;
		try {
			await loadList();
			if (list[0] && !current) await open(list[0].id);
		} catch (e) {
			fail(e);
			starting = null;
		} finally {
			loading = false;
		}
	})());
}

/** The device was asleep, or the panel was closed: something may have happened elsewhere. */
async function refresh() {
	if (!starting || loading || sending) return;
	if (current && !source) {
		clearTimeout(timer);
		await catchUp(current.id);
	}
	await loadList().catch(() => {});
}

/** `attached`: ids of uploaded files; with them the text may be empty. */
async function send(message = text, attached: string[] = []): Promise<void> {
	const body = message.trim();
	if ((!body && !attached.length) || running) return;
	sending = true;
	clear();
	try {
		await starting;
		const context = messageContext(assistant.status?.wiki_access ?? false);
		if (!current) {
			const made = await api.assistant.create(i18n.locale);
			round++;
			current = made;
		}
		const mine = round;
		const now = await api.assistant.send(current.id, body, context, attached);
		if (mine !== round) return;
		// Written in the meantime: that is the next question.
		if (text.trim() === body) text = '';
		files.sent(attached);
		current = { ...now, running: true };
		remember(current);
		deaf();
		listen();
	} catch (e) {
		fail(e);
		// Not lost: a question from a button waits in the input now.
		if (!text) text = message;
		// It answers on another device: follow it, so Stop is there.
		if (failureCode(e) === 'busy' && current && !source) void catchUp(current.id);
	} finally {
		sending = false;
	}
}

/** What is in the input, files included. */
const sendInput = () =>
	send(
		text,
		files.ready.map((f) => f.id)
	);

type Question = Extract<Item, { kind: 'user' }>;
const sendAgain = (q: Question) =>
	send(
		q.text,
		q.files.map((f) => f.id)
	);

/** The last message was never answered: after it come only steps and what went wrong. */
function unanswered(): Question | null {
	const at = shown.items.findLastIndex((i) => i.kind === 'user');
	const asked = shown.items[at];
	if (asked?.kind !== 'user' || shown.items.slice(at + 1).some((i) => i.kind === 'answer'))
		return null;
	return asked;
}

/**
 * Go on in a new conversation that knows this one's questions, answers and sources. A question
 * that got no answer here is asked again there.
 */
async function carry(): Promise<void> {
	if (!current || running) return;
	const from = current.id;
	const open = unanswered();
	sending = true;
	clear();
	try {
		const made = await api.assistant.create(i18n.locale, from);
		const first = await api.assistant.events(made.id, 0);
		deaf();
		round++;
		current = made;
		remember(made);
		shown = apply(EMPTY, first.events);
	} catch (e) {
		fail(e);
		return;
	} finally {
		sending = false;
	}
	if (open) await sendAgain(open);
}

/** What the button beside something that went wrong does. */
async function resolve(action: Action): Promise<void> {
	switch (action) {
		case 'continue':
			return send(t('action.continueText'));
		case 'resend':
			// What could not be sent is still in the input.
			if (!(error && (text.trim() || files.ready.length))) {
				const last = shown.items.findLast((i) => i.kind === 'user');
				if (last?.kind === 'user') return sendAgain(last);
			}
			return sendInput();
		case 'carry':
			return carry();
		case 'stop':
			clear();
			return stop();
		case 'settings':
			await goto('/admin#assistant');
	}
}

/** A question from a button on the page. */
async function ask(question: string, now: boolean): Promise<void> {
	await start();
	if (!question) return;
	if (!now || running) {
		text = question;
		return;
	}
	if (shown.items.length) fresh();
	await send(question);
}

async function stop() {
	if (!current || stopping) return;
	stopping = true;
	try {
		await api.assistant.cancel(current.id);
	} catch (e) {
		fail(e);
	} finally {
		stopping = false;
	}
}

async function act(p: Proposal, what: 'apply' | 'discard' | 'undo') {
	if (acting !== null || !current) return;
	acting = p.id;
	const mine = round;
	try {
		const now = await api.assistant.act(current.id, p.id, what);
		if (mine === round) shown = replaceProposal(shown, now);
		if (touchesProviders(now)) addressBookChanged();
	} catch (e) {
		if (mine !== round) return;
		// Nothing was written; the card says why.
		const told = isApiError(e) ? (e.body as { proposal?: Proposal } | undefined)?.proposal : null;
		if (told) shown = replaceProposal(shown, told);
		else {
			fail(e);
			// Done on another device meanwhile: take what is so now.
			if (!source) void catchUp(current?.id ?? '');
		}
	} finally {
		acting = null;
	}
}

type NoteItem = Extract<Item, { kind: 'note' }>;
/** Something about a note's line; what became of it comes back as an event like everything else. */
async function onNote(item: NoteItem, run: (id: string) => Promise<unknown>) {
	if (acting !== null || !current) return;
	acting = item.seq;
	clear();
	const mine = round;
	const id = current.id;
	try {
		await run(id);
	} catch (e) {
		if (mine === round) fail(e);
	}
	acting = null;
	if (mine === round && !source) await catchUp(id);
}
const undoNote = (item: NoteItem) => onNote(item, (id) => api.assistant.undoNote(id, item.at));
const answerNote = (item: NoteItem, keep: boolean) =>
	onNote(item, (id) => api.assistant.answerNote(id, item.event.pending ?? '', keep));

async function rename(id: string, title: string) {
	const now = await api.assistant.rename(id, title);
	list = list.map((c) => (c.id === id ? now : c));
	if (current?.id === id) current = { ...current, title: now.title };
}

async function remove(id: string) {
	await api.assistant.remove(id);
	list = list.filter((c) => c.id !== id);
	if (current?.id === id) fresh();
}

export const chat = {
	get list() {
		return list;
	},
	get current() {
		return current;
	},
	get shown() {
		return shown;
	},
	get text() {
		return text;
	},
	set text(v: string) {
		text = v;
	},
	get loading() {
		return loading;
	},
	get running() {
		return running;
	},
	get stopping() {
		return stopping;
	},
	get error() {
		return error;
	},
	get errorCode() {
		return errorCode;
	},
	/** The stream broke and does not come back at once. */
	get lost() {
		return lost;
	},
	get acting() {
		return acting;
	},
	start,
	refresh,
	open,
	fresh,
	send: sendInput,
	ask,
	stop,
	resolve,
	act,
	undoNote,
	answerNote,
	rename,
	remove,
	/** Somebody else signs in. */
	forget() {
		fresh();
		list = [];
		text = '';
		files.clear();
		starting = null;
	}
};

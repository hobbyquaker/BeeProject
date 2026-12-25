/**
 * The assistant's part of the contract (docs/api.md, *Assistant*): what is set up, conversations and
 * their events, proposals, notes and the admins' settings.
 */
import { API_BASE, http, upload, type RequestOptions } from './http';
import type { Id } from './types';

type Sig = Pick<RequestOptions, 'signal'>;

/** `off`: reads and advises only; `ask`: every change is a card to apply; `always`: applied at once. */
export type WriteAccess = 'off' | 'ask' | 'always';
export const WRITE_ACCESS: readonly WriteAccess[] = ['off', 'ask', 'always'];

/** What the instance used today, everybody together. */
export interface AssistantUsage {
	day: string;
	tokens: number;
	/** US dollars; null when unknown. */
	cost: number | null;
	web_searches: number;
	/** 0: none. */
	limit: number;
	limit_reached: boolean;
}

/** What everybody may know. Until `ready` the UI shows nothing of the assistant. */
export interface AssistantStatus {
	ready: boolean;
	provider: { label: string; kind: ProviderKind; model: string } | null;
	write_access: WriteAccess;
	wiki_access: boolean;
	shared_notes: boolean;
	/** Web research is on, and the provider in use has tools for it. */
	web_access: boolean;
	/** The files that can go with a message; none: nothing can be attached. */
	attachments: FileKind[];
	max_file_mb: number;
	/** With one message. */
	max_files: number;
	usage: AssistantUsage;
}

/** How the model gets a file: as a picture, a document, or its text. */
export type FileKind = 'image' | 'pdf' | 'text';
/** A file attached to a message. */
export interface AssistantFile {
	id: string;
	/** What the assistant calls it (att1), once its message is sent. */
	name?: string;
	kind: FileKind;
	filename: string;
	content_type: string;
	size: number;
	/** As it was uploaded. */
	url: string;
	/** A picture as the model gets it: upright, scaled down; `width` and `height` are its size. */
	view_url?: string;
	width?: number;
	height?: number;
	/** Of a PDF, where known. */
	pages?: number;
}

export type ProviderKind = 'anthropic' | 'openai' | 'openrouter' | 'openai-compatible';

export interface AssistantProvider {
	id: string;
	kind: ProviderKind;
	label: string;
	base_url: string;
	model: string;
	effort: string;
	has_key: boolean;
	/** The key goes over plain http. */
	plain: boolean;
	/** It has what its kind needs. */
	usable: boolean;
	/** It can research on the web. */
	web: boolean;
	/** Its model can look at pictures. */
	pictures: boolean;
	attachments: FileKind[];
}
/** `key` absent: the stored one stays; empty: it is removed. */
export interface AssistantProviderInput {
	id: string;
	kind: ProviderKind;
	label: string;
	base_url: string;
	model: string;
	effort: string;
	key?: string;
	/** Only where the kind asks for it (`asks_pictures`). */
	pictures?: boolean;
}

export interface ProviderKindInfo {
	kind: ProviderKind;
	base_url: string;
	/** The model of a provider that names none; empty: one has to be named. */
	model: string;
	needs_key: boolean;
	needs_base_url: boolean;
	effort: boolean;
	web: boolean;
	/** Whether its models can look at pictures differs: an admin says so; `pictures` until then. */
	asks_pictures: boolean;
	pictures: boolean;
}

export interface AssistantConfig {
	providers: AssistantProvider[];
	default: string;
	daily_limit: number;
	write_access: WriteAccess;
	wiki_access: boolean;
	shared_notes: boolean;
	shared_instructions: string;
	web: {
		access: boolean;
		/** Only these, or never these; one of the two lists at most. */
		allowed_domains: string[];
		blocked_domains: string[];
		max_searches: number;
		/** Pages read for one answer, and the length in tokens a page is cut at. */
		max_pages: number;
		page_tokens: number;
	};
	ready: boolean;
	usage: AssistantUsage;
	kinds: ProviderKindInfo[];
	efforts: string[];
	default_effort: string;
	limits: {
		providers: number;
		instructions: number;
		domains: number;
		web_searches: number;
		web_pages: number;
		min_page_tokens: number;
		max_page_tokens: number;
	};
	/** When the price table and the default models were last checked. */
	prices_date: string;
	defaults_date: string;
}
/** The providers are always named in full; anything else that is left out stays as it is. */
export type AssistantConfigInput = Partial<
	Pick<
		AssistantConfig,
		'daily_limit' | 'write_access' | 'wiki_access' | 'shared_notes' | 'shared_instructions'
	>
> & {
	providers: AssistantProviderInput[];
	default: string;
	web?: Partial<AssistantConfig['web']>;
};

export interface AssistantModel {
	id: string;
	name?: string;
	context?: number;
}
/** A connection test or a list of models: a failure is an answer, not an error. */
export interface AssistantProbe {
	ok: boolean;
	code?: string;
	message?: string;
	model?: string;
	ms?: number;
	models?: AssistantModel[];
}

export interface TokenUsage {
	input: number;
	output: number;
	cache_read: number;
	cache_write: number;
	/** Searches and pages read on the web. */
	web_searches?: number;
	web_fetches?: number;
}
export interface UsageEvent {
	total: TokenUsage;
	/** The answer under way or given last: every request since the last message. */
	turn?: TokenUsage;
	turn_cost?: number;
	/** US dollars; `approx` when it comes from the price list instead of the provider. */
	cost?: number;
	approx?: boolean;
	/**
	 * Tokens the last request carried, and from how many the conversation's older details are set
	 * aside. A conversation has no end.
	 */
	context: number;
	budget: number;
	today: number;
	limit?: number;
}

/** One step of the assistant: a tool it uses. */
export interface ToolEvent {
	id: string;
	name: string;
	/** The tool in words, from the server. */
	label: { de: string; en: string };
	/** What it was about ("Gästezimmer"). */
	desc?: string;
	done: boolean;
	failed?: boolean;
	error?: string;
}

export type NoteScope = 'personal' | 'shared';
export interface AssistantNote {
	id: Id;
	scope: NoteScope;
	text: string;
	created_at: string;
	/** Written by the assistant, or by a person. */
	by: 'assistant' | 'person';
	/** Who wrote a shared one (or in whose conversation it came up). */
	author?: string | null;
}
export interface NoteEvent {
	/**
	 * `pending`: suggested, the person decides (a conversation that has used the web); `declined`: they
	 * said no; `undone`: the line of event `of` was taken back.
	 */
	action: 'remembered' | 'forgot' | 'pending' | 'declined' | 'undone';
	note: { id?: Id; scope: NoteScope; text: string };
	/** The id of the suggestion, also on what became of it. */
	pending?: string;
	of?: number;
}

export interface Conversation {
	id: string;
	title: string;
	provider: { id: string; label: string; kind: ProviderKind; model: string };
	created: string;
	last: string;
	running: boolean;
	seq: number;
	usage: UsageEvent;
	/** It has used the web: from then on every change is asked about (D-32). */
	web: boolean;
	/** Searches the provider has run for it, billed on top of the tokens. */
	searches: number;
}

/** What the person is looking at, sent with every message. The server reads the task or page itself. */
export interface MessageContext {
	path: string;
	project?: string;
	view?: string;
	task?: string;
	wiki_page?: string;
	/** Text in an editor that is not saved yet. */
	draft?: { kind: 'task_description' | 'comment' | 'wiki_page'; text: string };
	lang: string;
}

/** A web page an answer rests on. */
export interface Source {
	url: string;
	title?: string;
}

export type ProposalState = 'proposed' | 'applied' | 'discarded' | 'undone';

export type ProposalOp =
	| 'create_task'
	| 'update_task'
	| 'add_dependency'
	| 'remove_dependency'
	| 'add_option_dependency'
	| 'remove_option_dependency'
	| 'add_decision_dependency'
	| 'remove_decision_dependency'
	| 'add_shopping_item'
	| 'add_decision'
	| 'add_booking'
	| 'add_comment'
	| 'add_attachment'
	| 'create_provider'
	| 'update_provider'
	| 'create_wiki_page'
	| 'update_wiki_page';

/** A task, a wiki page or a service provider (by its title) a proposal touches or has made. */
export interface ProposalTarget {
	kind: 'task' | 'wiki_page' | 'provider';
	ref?: string;
	path?: string;
	title?: string;
}
export interface FieldChange {
	field: string;
	/** Before a change; absent for new things. */
	from?: unknown;
	to: unknown;
	/** Where a service provider's detail comes from. */
	source?: FieldSource;
}
/** `own_site` and `web` name the page (`url`); `person`: said by the person; `app`: found in BeeProject. */
export interface FieldSource {
	kind: 'own_site' | 'web' | 'person' | 'app';
	url?: string;
	title?: string;
}
export interface TextChange {
	field: string;
	old?: string;
	new: string;
}
/** One operation of a proposal, as it will really be written. */
export interface ProposalItem {
	op: ProposalOp;
	/** The key of the project; empty for the wiki and the address book. */
	project?: string;
	/** A provider of the address book that may be the same business as the one to create. */
	similar?: string;
	/** The existing thing: the task changed or added to, a new subtask's parent, a page or its parent. */
	target?: ProposalTarget;
	/** The name of a new thing. */
	title?: string;
	fields?: FieldChange[];
	texts?: TextChange[];
	warnings?: string[];
	/** After applying or undoing; `kept`: the undo left it, `note` says why. */
	state?: 'applied' | 'undone' | 'kept' | 'failed';
	note?: string;
	/** What an applied operation made. */
	result?: ProposalTarget;
}
export interface Proposal {
	id: string;
	/** The assistant's one line about it. */
	summary: string;
	state: ProposalState;
	/** Applied without asking. */
	auto?: boolean;
	/** Why it waits although write access is `always`. */
	ask?: 'large' | 'wiki' | 'web';
	items: ProposalItem[];
	warnings?: string[];
	/** Why the last apply or undo failed, or what an undo could not take back. */
	error?: string;
}

export interface AssistantEvent {
	seq: number;
	type: 'user' | 'text' | 'state' | 'tool' | 'usage' | 'proposal' | 'note' | 'sources' | 'error';
	time: string;
	text?: string;
	state?: string;
	code?: string;
	tool?: ToolEvent;
	usage?: UsageEvent;
	proposal?: Proposal;
	note?: NoteEvent;
	sources?: Source[];
	/** What was attached to the person's message. */
	attachments?: AssistantFile[];
}

const conversation = (id: string) => `/assistant/conversations/${id}`;

export interface EventPage {
	events: AssistantEvent[];
	running: boolean;
}
export interface NoteList {
	personal: AssistantNote[];
	shared: AssistantNote[];
	personal_enabled: boolean;
	shared_enabled: boolean;
	max_notes: number;
	max_length: number;
}
export interface Instructions {
	/** The person's own. */
	instructions: string;
	/** Whether the assistant may keep personal notes. */
	notes: boolean;
	max_length: number;
	/** The household's instructions, set by admins; '' for none. Read only here. */
	shared: string;
}

export const assistant = {
	status: (o?: Sig) => http.get<AssistantStatus>('/assistant/status', o),
	config: (o?: Sig) => http.get<AssistantConfig>('/assistant/config', o),
	saveConfig: (data: AssistantConfigInput) => http.put<AssistantConfig>('/assistant/config', data),
	models: (provider: AssistantProviderInput) =>
		http.post<AssistantProbe>('/assistant/models', { provider }),
	test: (provider: AssistantProviderInput) =>
		http.post<AssistantProbe>('/assistant/test', { provider }),

	conversations: () =>
		http
			.get<{ conversations: Conversation[] }>('/assistant/conversations')
			.then((r) => r.conversations),
	/** `from`: a conversation of one's own that the new one continues, with its texts. */
	create: (lang: string, from?: string) =>
		http.post<Conversation>('/assistant/conversations', { lang, from }),
	conversation: (id: string) => http.get<Conversation>(conversation(id)),
	rename: (id: string, title: string) => http.patch<Conversation>(conversation(id), { title }),
	remove: (id: string) => http.delete(conversation(id)),
	/** `attachments`: the ids of uploaded files. With them the text may be empty. */
	send: (id: string, text: string, context: MessageContext, attachments: string[] = []) =>
		http.post<Conversation>(`${conversation(id)}/messages`, { text, context, attachments }),
	/** Upload a file for the next message. */
	attach: (file: File, onprogress: (part: number) => void, signal?: AbortSignal) => {
		const form = new FormData();
		form.append('file', file, file.name);
		return upload<AssistantFile>('/assistant/attachments', form, onprogress, signal);
	},
	/** Take one back that was not sent. */
	detach: (id: string) => http.delete(`/assistant/attachments/${id}`),
	cancel: (id: string) => http.post<unknown>(`${conversation(id)}/cancel`),
	/** The events after a number. While a turn runs and there is nothing new it waits up to 25 s. */
	events: (id: string, after: number) =>
		http.get<EventPage>(`${conversation(id)}/events`, { query: { after } }),
	act: (id: string, proposal: string, what: 'apply' | 'discard' | 'undo') =>
		http.post<Proposal>(`${conversation(id)}/proposals/${proposal}/${what}`),

	notes: () => http.get<NoteList>('/assistant/notes'),
	updateNote: (id: Id, text: string) =>
		http.patch<AssistantNote>(`/assistant/notes/${id}`, { text }),
	removeNote: (id: Id) => http.delete(`/assistant/notes/${id}`),
	/** Take back what a line in a conversation says: forget the note, or keep the forgotten one. */
	undoNote: (id: string, seq: number) =>
		http.post<void>(`${conversation(id)}/note-events/${seq}/undo`),
	answerNote: (id: string, pending: string, keep: boolean) =>
		http.post<void>(`${conversation(id)}/pending-notes/${pending}/${keep ? 'confirm' : 'decline'}`),
	clearNotes: (scope: NoteScope) => http.delete('/assistant/notes', { query: { scope } }),
	instructions: () => http.get<Instructions>('/assistant/instructions'),
	saveInstructions: (data: Partial<Pick<Instructions, 'instructions' | 'notes'>>) =>
		http.put<Instructions>('/assistant/instructions', data)
};

/** The stream of a conversation's events after a number. */
export const assistantEventsUrl = (id: string, after: number) =>
	`${API_BASE}${conversation(id)}/events?after=${after}`;

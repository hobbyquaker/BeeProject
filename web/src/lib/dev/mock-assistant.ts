/**
 * The assistant of the mock backend: set up from the start, with a few answers by keyword, so that
 * the panel can be clicked through without a provider. "Web", "slow", "error" and "remember" in a
 * question bring what they say; "change" a proposal.
 */
import type * as T from '$lib/api';

type Json = Record<string, unknown>;
interface Reply {
	status: number;
	body?: unknown;
}
type NewEvent = Omit<T.AssistantEvent, 'seq' | 'time'>;
interface Talk {
	view: T.Conversation;
	events: T.AssistantEvent[];
	timer?: ReturnType<typeof setTimeout>;
	left: NewEvent[];
}

const now = () => new Date().toISOString();
const fail = (status: number, code: string, message = code): Reply => ({
	status,
	body: { error: { code, message } }
});

export function mockAssistant(taskRef: () => string) {
	const talks = new Map<string, Talk>();
	const listeners = new Set<(id: string, event: T.AssistantEvent | null) => void>();
	let notes: T.AssistantNote[] = [];
	let mine = { instructions: '', notes: true };
	let next = 1;
	const day = {
		day: now().slice(0, 10),
		tokens: 48_200,
		cost: 0.21,
		web_searches: 0,
		limit: 0,
		limit_reached: false
	};
	const kinds: T.ProviderKindInfo[] = [
		['anthropic', 'https://api.anthropic.com', 'claude-opus-5-6', true],
		['openai', 'https://api.openai.com/v1', 'gpt-example', false],
		['openrouter', 'https://openrouter.ai/api/v1', 'anthropic/claude-opus-5.6', true],
		['openai-compatible', '', '', false]
	].map(([kind, base_url, model, web]) => ({
		kind: kind as T.ProviderKind,
		base_url: base_url as string,
		model: model as string,
		needs_key: kind !== 'openai-compatible',
		needs_base_url: kind === 'openai-compatible',
		effort: true,
		web: web as boolean,
		asks_pictures: kind === 'openrouter' || kind === 'openai-compatible',
		pictures: kind !== 'openai-compatible'
	}));
	const config: T.AssistantConfig = {
		providers: [
			{
				id: 'p1',
				kind: 'anthropic',
				label: '',
				base_url: '',
				model: '',
				effort: '',
				has_key: true,
				plain: false,
				usable: true,
				web: true,
				pictures: true,
				attachments: []
			}
		],
		default: 'p1',
		daily_limit: 0,
		write_access: 'ask',
		wiki_access: true,
		shared_notes: true,
		shared_instructions: '',
		web: {
			access: false,
			allowed_domains: [],
			blocked_domains: [],
			max_searches: 5,
			max_pages: 5,
			page_tokens: 8000
		},
		ready: true,
		usage: day,
		kinds,
		efforts: ['low', 'medium', 'high', 'xhigh', 'max'],
		default_effort: 'medium',
		limits: {
			providers: 8,
			instructions: 2000,
			domains: 50,
			web_searches: 20,
			web_pages: 20,
			min_page_tokens: 1000,
			max_page_tokens: 50000
		},
		prices_date: '2026-12-23',
		defaults_date: '2026-12-23'
	};
	const provider = () => config.providers.find((p) => p.id === config.default);

	const words = {
		list_tasks: { en: 'Reads tasks', de: 'Liest Aufgaben' },
		web_search: { en: 'Searches the web', de: 'Sucht im Web' },
		web_fetch: { en: 'Reads', de: 'Liest' }
	};
	const usage = (t: Talk): T.UsageEvent => ({
		total: { input: 9000 + t.events.length * 80, output: 900, cache_read: 2400, cache_write: 0 },
		cost: 0.031,
		approx: true,
		context: 9000 + t.events.length * 900,
		turn: { input: 1200, output: 300, cache_read: 2400, cache_write: 0 },
		turn_cost: 0.012,
		budget: 300_000,
		today: day.tokens,
		limit: config.daily_limit
	});
	const say = (text: string): NewEvent[] =>
		(text.match(/\S+\s*/g) ?? []).map((part) => ({ type: 'text', text: part }));
	const step = (name: keyof typeof words, desc: string, error?: string): NewEvent[] => {
		const tool = { id: `t${next++}`, name, label: words[name], desc };
		return [
			{ type: 'tool', tool: { ...tool, done: false } },
			{ type: 'tool', tool: { ...tool, done: true, failed: !!error, error } }
		];
	};

	function proposal(few: boolean): T.Proposal {
		const task: T.ProposalTarget = { kind: 'task', ref: taskRef(), title: 'Duschwanne einbauen' };
		const project = task.ref!.split('-')[0];
		const items: T.ProposalItem[] = [
			...['Abfluss versetzen', 'Dichtband kleben', 'Wanne ausrichten'].map((title) => ({
				op: 'create_task' as const,
				project,
				target: task,
				title
			})),
			{
				op: 'add_dependency',
				project,
				target: task,
				fields: [{ field: 'blocked_by', to: 'Wände verputzen' }]
			},
			{
				op: 'update_task',
				project,
				target: task,
				fields: [
					{ field: 'due_date', from: '2027-01-04', to: '2027-01-11' },
					{ field: 'priority', from: 'medium', to: 'high' }
				],
				texts: [
					{
						field: 'description',
						old: 'Die Wanne steht im Keller.\nMaße 90 × 90.',
						new: 'Die Wanne steht in der Garage.\nMaße 90 × 90.\nVorher Abfluss prüfen.'
					}
				]
			}
		];
		return {
			id: `p${next++}`,
			summary: 'Einbau der Duschwanne vorbereiten',
			state: 'proposed',
			items: few ? items.slice(0, 3) : items,
			warnings: few ? undefined : ['Der neue Termin liegt nach dem Zieldatum des Projekts.']
		};
	}

	function answer(question: string): NewEvent[] {
		const q = question.toLowerCase();
		if (q.includes('error')) return [{ type: 'error', code: 'rate' }];
		if (q.includes('slow')) return say('Let me think about that. '.repeat(60));
		if (q.includes('web'))
			return [
				...step('web_search', 'flexible tile adhesive price'),
				...step('web_fetch', 'https://www.example.org/tiles/adhesive'),
				...say('A 25 kg bag costs about **18 to 30 €**. For underfloor heating take class C2 S1.'),
				{
					type: 'sources',
					sources: [
						{ url: 'https://www.example.org/tiles/adhesive', title: 'Tile adhesive compared' },
						{ url: 'https://example.net/c2-s1' }
					]
				}
			];
		if (q.includes('remember')) {
			const note: T.AssistantNote = {
				id: next++,
				scope: 'personal',
				text: 'Is only at home on weekends',
				by: 'assistant',
				created_at: now()
			};
			notes.push(note);
			return [{ type: 'note', note: { action: 'remembered', note } }, ...say('I will.')];
		}
		const p =
			q.includes('change') && config.write_access !== 'off' ? proposal(q.includes('few')) : null;
		if (p) {
			if (config.write_access === 'always') Object.assign(p, { state: 'applied', auto: true });
			return [
				...step('list_tasks', 'Bathroom'),
				{ type: 'proposal', proposal: p },
				...say('Here is what I would do.')
			];
		}
		return [
			...step('list_tasks', 'this week'),
			...step('list_tasks', 'Garden', 'there is no project "Garden"'),
			...say(
				'Three things are due this week:\n\n1. **Tiles**: choose them by Thursday.\n2. **Plumber**: call back.\n3. **Paint**: buy it.\n\n| Task | Due |\n| --- | --- |\n| Tiles | Thu |\n| Paint | Sat |\n'
			)
		];
	}

	function put(t: Talk, e: NewEvent) {
		const event: T.AssistantEvent = { ...e, seq: ++t.view.seq, time: now() };
		t.events.push(event);
		t.view.last = event.time;
		for (const l of listeners) l(t.view.id, event);
	}
	function finish(t: Talk, state: 'done' | 'stopped') {
		clearTimeout(t.timer);
		t.left = [];
		put(t, { type: 'usage', usage: (t.view.usage = usage(t)) });
		put(t, { type: 'state', state });
		t.view.running = false;
		for (const l of listeners) l(t.view.id, null);
	}
	function run(t: Talk) {
		const e = t.left.shift();
		if (!e) return finish(t, 'done');
		put(t, e);
		if (e.tool?.name.startsWith('web')) t.view.web = true;
		t.timer = setTimeout(() => run(t), e.type === 'text' ? 45 : 500);
	}
	const list = () => [...talks.values()].map((t) => ({ ...t.view }));

	function handle(method: string, path: string, query: URLSearchParams, body: Json): Reply | null {
		if (!path.startsWith('/assistant/')) return null;
		const ok = (answer?: unknown): Reply =>
			answer === undefined ? { status: 204 } : { status: 200, body: structuredClone(answer) };
		const [, , what, id, part, sub, act] = path.split('/');
		if (what === 'status') {
			const p = provider();
			const status: T.AssistantStatus = {
				ready: !!p,
				provider: p ? { label: p.label, kind: p.kind, model: p.model } : null,
				write_access: config.write_access,
				wiki_access: config.wiki_access,
				shared_notes: config.shared_notes,
				web_access: config.web.access && !!p?.web,
				// Uploads need the real server.
				attachments: [],
				max_file_mb: 25,
				max_files: 10,
				usage: day
			};
			return ok(status);
		}
		if (what === 'config') {
			if (method === 'PUT') {
				const data = body as unknown as T.AssistantConfigInput;
				const { providers, web, ...rest } = data;
				config.providers = providers.map(({ key, ...p }) => {
					const before = config.providers.find((x) => x.id === p.id);
					const has_key = key === undefined ? (before?.has_key ?? false) : key !== '';
					const web = p.kind === 'anthropic' || p.kind === 'openrouter';
					return {
						...p,
						id: p.id || `p${++next}`,
						has_key,
						plain: false,
						usable: true,
						web,
						pictures: true,
						attachments: []
					};
				});
				Object.assign(config, rest);
				Object.assign(config.web, web);
				if (!provider()) config.default = config.providers[0]?.id ?? '';
				config.ready = !!provider();
				day.limit = config.daily_limit;
			}
			return ok(config);
		}
		if (what === 'models') return ok({ ok: true, models: [{ id: 'claude-opus-5-6' }] });
		if (what === 'test') return ok({ ok: true, model: 'claude-opus-5-6', ms: 812 });
		if (what === 'instructions') {
			if (method === 'PUT') mine = { ...mine, ...body };
			return ok({ ...mine, max_length: 2000 });
		}
		if (what === 'notes') {
			const note = notes.find((n) => String(n.id) === id);
			if (id && !note) return fail(404, 'not_found');
			if (method === 'DELETE') {
				notes = notes.filter((n) => (note ? n !== note : n.scope !== query.get('scope')));
				return ok();
			}
			if (note) return ok(Object.assign(note, { text: body.text, by: 'person' }));
			return ok({
				personal: notes.filter((n) => n.scope === 'personal'),
				shared: notes.filter((n) => n.scope === 'shared'),
				personal_enabled: mine.notes,
				shared_enabled: config.shared_notes,
				max_notes: 40,
				max_length: 300
			});
		}
		if (what !== 'conversations') return null;
		if (!id) {
			if (method === 'GET')
				return ok({ conversations: list().sort((a, b) => b.last.localeCompare(a.last)) });
			const p = provider();
			if (!p) return fail(409, 'not_ready');
			const talk: Talk = {
				events: [],
				left: [],
				view: {
					id: `c${next++}`,
					title: '',
					provider: { id: p.id, label: p.label, kind: p.kind, model: p.model || 'claude-opus-5-6' },
					created: now(),
					last: now(),
					running: false,
					seq: 0,
					usage: null as unknown as T.UsageEvent,
					web: false,
					searches: 0
				}
			};
			talk.view.usage = usage(talk);
			talks.set(talk.view.id, talk);
			return ok(talk.view);
		}
		const talk = talks.get(id);
		if (!talk) return fail(404, 'not_found');
		if (!part) {
			if (method === 'DELETE') return (talks.delete(id), ok());
			if (method === 'PATCH') talk.view.title = String(body.title);
			return ok(talk.view);
		}
		if (part === 'events') {
			const after = Number(query.get('after') ?? 0);
			return ok({ events: talk.events.filter((e) => e.seq > after), running: talk.view.running });
		}
		if (part === 'cancel') {
			if (talk.view.running) finish(talk, 'stopped');
			return ok();
		}
		if (part === 'messages') {
			if (talk.view.running) return fail(409, 'busy');
			const text = String(body.text);
			talk.view.title ||= text.slice(0, 60);
			talk.view.running = true;
			put(talk, { type: 'user', text });
			talk.left = answer(text);
			talk.timer = setTimeout(() => run(talk), 400);
			return { status: 202, body: structuredClone(talk.view) };
		}
		if (part === 'note-events') {
			const event = talk.events.find((e) => e.seq === Number(sub));
			if (!event?.note) return fail(404, 'not_found');
			const { note } = event.note;
			notes = notes.filter((n) => n.id !== note.id);
			put(talk, { type: 'note', note: { action: 'undone', note, of: event.seq } });
			return ok();
		}
		if (part === 'proposals') {
			const p = talk.events.find((e) => e.proposal?.id === sub)?.proposal;
			if (!p) return fail(404, 'not_found');
			p.state = act === 'apply' ? 'applied' : act === 'undo' ? 'undone' : 'discarded';
			return ok(p);
		}
		return null;
	}

	return {
		handle,
		/** The stream of one conversation; `null` is its end. Returns the way to close it. */
		stream(id: string, after: number, send: (e: T.AssistantEvent | null) => void): () => void {
			const talk = talks.get(id);
			for (const e of talk?.events ?? []) if (e.seq > after) send(e);
			if (!talk?.view.running) {
				send(null);
				return () => {};
			}
			const listener = (at: string, e: T.AssistantEvent | null) => at === id && send(e);
			listeners.add(listener);
			return () => listeners.delete(listener);
		}
	};
}

/**
 * A small in-memory stand-in for the backend, for `npm run dev:mock` and for tests.
 * It follows docs/api.md closely enough to click through the UI; it is not a second
 * implementation of the rules (the todo order, for example, is simplified).
 *
 *   const mock = createMock();            // tests: vi.stubGlobal('fetch', mock.fetch)
 *   installMock();                        // browser: patches fetch and EventSource
 */
import type * as T from '$lib/api/types';
import { mockAssistant } from './mock-assistant';
import { mockCommissions } from './mock-commissions';
import { mockDecisions } from './mock-decisions';

type Json = Record<string, unknown>;
interface Reply {
	status: number;
	body?: unknown;
}

const now = () => new Date().toISOString();
const day = (offset: number) => {
	const d = new Date();
	d.setDate(d.getDate() + offset);
	return d.toISOString().slice(0, 10);
};
const err = (status: number, code: string, message: string, fields?: Json): Reply => ({
	status,
	body: { error: { code, message, ...(fields ? { fields } : {}) } }
});

export function createMock(
	opts: {
		signedIn?: boolean;
		devAuth?: boolean;
		oidc?: boolean;
		demo?: boolean;
		sourceUrl?: string;
	} = {}
) {
	const users: T.User[] = [
		{ id: 1, name: 'Maja Honig', email: 'maja@example.org', avatar_url: null },
		{ id: 2, name: 'Willi Wachs', email: 'willi@example.org', avatar_url: null },
		{ id: 3, name: 'Flip Grashüpfer', email: 'flip@example.org', avatar_url: null },
		{ id: 4, name: 'Thekla Spinne', email: 'thekla@example.org', avatar_url: null }
	];
	let me: T.User | null = opts.signedIn === false ? null : users[0];
	let nextId = 100;
	let calendar: T.CalendarFeed | null = null;
	const listeners = new Set<(type: string, data: unknown) => void>();
	const emit = (type: string, data: Json) => {
		for (const l of listeners) l(type, { actor_id: me?.id ?? null, ...data });
	};

	const projects: T.ProjectDetail[] = [];
	const tasks: T.TaskSummary[] = [];
	const details = new Map<number, { description: string; blocked_by: number[] }>();
	const comments: T.Comment[] = [];
	const trash: {
		task: T.TaskSummary;
		gone: T.TaskSummary[];
		by: T.User | null;
		at: string;
		parent: string | null;
	}[] = [];
	const shopping: T.ShoppingItem[] = [];
	const choices = mockDecisions({
		tasks,
		user: () => me ?? users[0],
		id: () => nextId++,
		changed: (list) => {
			for (const p of projects) recount(p);
			for (const t of list) follow(t.parent_id);
			for (const t of list) {
				emit('task.detail_changed', { project_id: t.project_id, task_id: t.id });
				emit('task.updated', { project_id: t.project_id, task: { ...t } });
			}
		},
		detail: (t) => detail(t)
	});

	function addProject(key: string, name: string, target: string | null, role: T.Role = 'owner') {
		const id = nextId++;
		const names: [string, T.StatusCategory, string][] = [
			['Idea', 'backlog', '#9a8f85'],
			['To be refined', 'backlog', '#8b5cf6'],
			['Ready', 'ready', '#3b82f6'],
			['In Progress', 'active', '#f08a00'],
			['Done', 'done', '#2e9e62']
		];
		const p: T.ProjectDetail = {
			id,
			key,
			name,
			description: '',
			role,
			archived: false,
			currency: 'EUR',
			target_date: target,
			created_at: now(),
			open_task_count: 0,
			statuses: names.map(([n, category, color], i) => ({
				id: nextId++,
				project_id: id,
				name: n,
				category,
				position: i,
				color
			})),
			labels: [
				{ id: nextId++, project_id: id, name: 'Elektrik', color: '#f97316' },
				{ id: nextId++, project_id: id, name: 'Sanitär', color: '#0ea5e9' },
				{ id: nextId++, project_id: id, name: 'Deko', color: '#ec4899' }
			],
			members: users.slice(0, 3).map((user, i) => ({ user, role: i === 0 ? role : 'member' })),
			watching: false,
			multiple_assignees: true,
			shared_task_count: 0,
			color: null
		};
		projects.push(p);
		return p;
	}

	function addTask(
		p: T.ProjectDetail,
		title: string,
		statusIndex: number,
		extra: Partial<T.TaskSummary> = {}
	) {
		const number = tasks.filter((t) => t.project_id === p.id).length + 1;
		const status = p.statuses[statusIndex];
		const t: T.TaskSummary = {
			id: nextId++,
			ref: `${p.key}-${number}`,
			project_id: p.id,
			number,
			parent_id: null,
			title,
			status_id: status.id,
			status_category: status.category,
			priority: 'medium',
			assignees: [],
			label_ids: [],
			inherited_label_ids: [],
			planned_start_date: null,
			due_date: null,
			repeat: null,
			repeat_next: null,
			started_at: status.category === 'active' || status.category === 'done' ? now() : null,
			position: number * 1024,
			subtask_count: 0,
			subtask_done_count: 0,
			subtask_not_needed_count: 0,
			checklist_count: 0,
			checklist_done_count: 0,
			blocked: false,
			open_blocker_ids: [],
			waiting_decisions: [],
			not_needed: null,
			blocked_by_count: 0,
			blocks_count: 0,
			comment_count: 0,
			attachment_count: 0,
			open_decision_count: 0,
			commission_open_count: 0,
			shopping_open_count: 0,
			shopping_open_cents: 0,
			commissioned: null,
			created_at: now(),
			updated_at: now(),
			completed_at: status.category === 'done' ? now() : null,
			...extra
		};
		tasks.push(t);
		details.set(t.id, { description: '', blocked_by: [] });
		recount(p);
		return t;
	}

	const people = (ids: unknown) =>
		((ids as number[] | null) ?? []).flatMap((id) => users.find((u) => u.id === id) ?? []);
	/** The limit of a project with one person per task: nobody is added to a list of several. */
	const tooMany = (p: T.ProjectDetail, next: T.User[], before: T.User[]) =>
		!p.multiple_assignees && next.length > 1 && next.some((u) => !before.includes(u));
	const oneAssignee = () =>
		err(422, 'one_assignee', 'the project allows one person per task', {
			assignee_ids: 'the project allows one person per task'
		});

	const over = (t: T.TaskSummary) => t.status_category === 'done' || t.not_needed !== null;
	/** The subtasks a task follows: not those that are not needed, unless it is not needed itself. */
	const counted = (t: T.TaskSummary) =>
		tasks.filter((s) => s.parent_id === t.id && (!s.not_needed || t.not_needed));

	function recount(p: T.ProjectDetail) {
		choices.recount();
		p.shared_task_count = tasks.filter(
			(t) => t.project_id === p.id && t.status_category !== 'done' && t.assignees.length > 1
		).length;
		p.open_task_count = tasks.filter(
			(t) => t.project_id === p.id && t.parent_id === null && !over(t)
		).length;
		for (const t of tasks) {
			const subs = counted(t);
			t.subtask_count = subs.length;
			t.inherited_label_ids = tasks.find((x) => x.id === t.parent_id)?.label_ids ?? [];
			t.subtask_not_needed_count = tasks.filter((s) => s.parent_id === t.id).length - subs.length;
			t.subtask_done_count = subs.filter((s) => s.status_category === 'done').length;
			// Good enough for sample texts: the server also leaves out code and quoted text.
			const boxes = details.get(t.id)?.description.match(/^\s*(?:[-*+]|\d+[.)])\s+\[[ xX]\]/gm);
			t.checklist_count = boxes?.length ?? 0;
			t.checklist_done_count = boxes?.filter((b) => !b.endsWith('[ ]')).length ?? 0;
			const blockers = (details.get(t.id)?.blocked_by ?? []).map((id) =>
				tasks.find((x) => x.id === id)
			);
			t.blocked_by_count = blockers.length;
			t.open_blocker_ids = blockers.flatMap((b) => (b && !over(b) && !t.not_needed ? b.id : []));
			t.blocked = t.open_blocker_ids.length + t.waiting_decisions.length > 0;
			t.blocks_count = tasks.filter((x) => details.get(x.id)?.blocked_by.includes(t.id)).length;
			const items = shopping.filter((s) => s.task_id === t.id && s.state === 'open');
			t.shopping_open_count = items.length;
			t.shopping_open_cents = items.reduce((sum, s) => sum + (s.total_cents ?? 0), 0);
		}
	}

	// ── sample data: a renovation, a celebration, a hobby (D-18, D-20) ──
	const bad = addProject('BAD', 'Badezimmer renovieren', null);
	const wed = addProject('FEST', 'Hochzeit Anna & Ben', day(34));
	addProject('GAR', 'Garten & Hochbeet', null, 'member');
	const fliesen = addTask(bad, 'Fliesen aussuchen', 3, {
		priority: 'high',
		assignees: [users[0]],
		due_date: day(3),
		label_ids: [bad.labels[2].id]
	});
	const strom = addTask(bad, 'Steckdosen am Waschtisch verlegen lassen', 2, {
		priority: 'urgent',
		assignees: [users[1]],
		label_ids: [bad.labels[0].id],
		commission_open_count: 1
	});
	const dusche = addTask(bad, 'Duschwanne einbauen', 3, {
		assignees: [users[2]],
		due_date: day(12),
		label_ids: [bad.labels[1].id]
	});
	addTask(bad, 'Alte Fliesen abschlagen', 4, { assignees: [users[0]] });
	const spiegel = addTask(bad, 'Spiegelschrank: mit oder ohne Licht?', 1, { priority: 'low' });
	choices.add(spiegel, {
		question: 'Mit oder ohne Licht?',
		options: [{ title: 'Mit Licht', price_cents: 24900 }, { title: 'Ohne Licht' }],
		task_waits: true
	});
	addTask(bad, 'Handtuchheizkörper', 0, { priority: 'low' });
	addTask(bad, 'Wände verputzen', 2, {
		priority: 'high',
		assignees: [users[1]],
		due_date: day(-2)
	});
	addTask(bad, 'Silikonfugen ziehen', 2, { parent_id: dusche.id });
	addTask(bad, 'Abfluss anschließen', 4, { parent_id: dusche.id });
	details.get(dusche.id)!.blocked_by.push(fliesen.id);
	details.get(dusche.id)!.description = 'Die **Duschwanne** (90×120) liegt schon im Keller.';
	const location = addTask(wed, 'Location besichtigen', 3, {
		priority: 'high',
		assignees: [users[0]],
		due_date: day(5),
		commission_open_count: 1
	});
	const essen = addTask(wed, 'Caterer anfragen', 2, {
		assignees: [users[1]],
		commission_open_count: 2
	});
	addTask(wed, 'Einladungen verschicken', 2, { priority: 'urgent', due_date: day(8) });
	const musik = choices.add(addTask(wed, 'Musik aussuchen', 1), {
		question: 'Band oder DJ?',
		options: [
			{ title: 'Band', price_cents: 180000 },
			{ title: 'DJ', price_cents: 95000 }
		]
	});
	choices.link(addTask(wed, 'Bühne für die Band aufbauen', 2), musik, 0);
	choices.link(addTask(wed, 'Musikwünsche für den DJ sammeln', 2), musik, 1);
	function addItem(t: T.TaskSummary, data: Partial<T.ShoppingItem> & { name: string }) {
		const item: T.ShoppingItem = {
			id: nextId++,
			task_id: t.id,
			name: data.name,
			url: null,
			vendor: null,
			quantity: 1,
			unit_price_cents: null,
			total_cents: null,
			state: 'open',
			note: null,
			position: Math.max(0, ...shopping.map((s) => s.position)) + 1024,
			created_by: me ?? users[0],
			created_at: now(),
			updated_at: now(),
			bought_at: null
		};
		shopping.push(item);
		changeItem(item, data);
		return item;
	}
	function changeItem(item: T.ShoppingItem, data: Partial<T.ShoppingItem>) {
		const host = (url: string | null) => (url ? new URL(url).hostname.replace(/^www\./, '') : null);
		const derived = item.vendor === host(item.url);
		Object.assign(item, data, { updated_at: now() });
		if (data.vendor === null || (data.vendor === undefined && derived))
			item.vendor = host(item.url);
		item.total_cents =
			item.unit_price_cents === null ? null : item.quantity * item.unit_price_cents;
		item.bought_at = item.state === 'bought' ? (item.bought_at ?? now()) : null;
	}
	const itemsOf = (t: T.TaskSummary) =>
		shopping.filter((s) => s.task_id === t.id).sort((a, b) => a.position - b.position);
	addItem(fliesen, {
		name: 'Wandfliese Metro weiß, 1 m²',
		url: 'https://www.hornbach.de/p/wandfliese-metro/5877421/',
		quantity: 9,
		unit_price_cents: 2495
	});
	addItem(fliesen, { name: 'Fliesenkleber, 25 kg', vendor: 'Baumarkt', quantity: 3 });
	addItem(strom, {
		name: 'Feuchtraum-Steckdose, 2-fach',
		url: 'https://www.example.org/steckdose',
		quantity: 2,
		unit_price_cents: 1299
	});
	addItem(dusche, {
		name: 'Brausearmatur, chrom',
		url: 'https://www.example.org/armatur',
		unit_price_cents: 14900,
		state: 'ordered'
	});

	const helper = mockAssistant(() => tasks[2]?.ref ?? 'BAD-3');
	const booking = mockCommissions({
		tasks,
		projects,
		user: () => me ?? users[0],
		id: () => nextId++,
		changed: (t) => {
			emit('task.detail_changed', { project_id: t.project_id, task_id: t.id });
			touch(t);
		}
	});
	const provider = (name: string, trade: string, phone: string) =>
		booking.addContractor({ name, trade, phone }).id;
	booking.add(strom, {
		title: 'Steckdosen verlegen',
		contractor_id: provider('Elektro Brandt', 'Elektriker', '0456 5550123'),
		state: 'done',
		quote_cents: 38000
	});
	booking.add(essen, {
		title: 'Buffet für 80 Gäste',
		contractor_id: provider('Feldküche Sonnenschein', 'Caterer', '0176 5550160'),
		state: 'quoted',
		quote_cents: 416000
	});
	booking.add(essen, {
		title: 'Buffet für 80 Gäste',
		contractor_id: provider('Tafelfreuden', 'Caterer', '0456 5550177'),
		state: 'quoted',
		quote_cents: 389000
	});
	const barn = booking.add(location, {
		title: 'Scheune mieten',
		contractor_id: provider('Weingut Rebental', 'Location', '04568 555010'),
		state: 'commissioned',
		quote_cents: 190000,
		appointment_start: booking.day(33),
		appointment_end: booking.day(35)
	});
	booking.pay(barn, { amount_cents: 50000, date: booking.day(-20), note: 'Anzahlung' });

	for (const p of projects) recount(p);

	const project = (id: number) => projects.find((p) => p.id === id);
	const summary = (p: T.ProjectDetail): T.Project => {
		const { statuses: _s, labels: _l, ...rest } = p;
		return rest;
	};
	function detail(t: T.TaskSummary): T.Task {
		const d = details.get(t.id)!;
		return {
			...t,
			description: d.description,
			created_by: users[0],
			parent: tasks.find((x) => x.id === t.parent_id) ?? null,
			subtasks: tasks.filter((x) => x.parent_id === t.id).sort((a, b) => a.position - b.position),
			blocked_by: d.blocked_by.map((id) => tasks.find((x) => x.id === id)!).filter(Boolean),
			blocks: tasks.filter((x) => details.get(x.id)?.blocked_by.includes(t.id)),
			depends_on_options: choices.dependencies(t),
			depends_on_decisions: choices.waitsFor(t),
			attachments: [],
			...watchState(t)
		};
	}
	/** Who chose to watch a task (true) or not to (false); without an entry involvement decides. */
	const watches = new Map<string, boolean>();
	const chosen = (t: T.TaskSummary, u: T.User) => watches.get(`${t.id}/${u.id}`);
	function reason(t: T.TaskSummary, u: T.User): T.WatchReason | null {
		const own = chosen(t, u);
		if (own === false) return null;
		if (own) return 'manual';
		if (t.assignees.some((a) => a.id === u.id)) return 'assigned';
		if (comments.some((c) => c.task_id === t.id && c.author.id === u.id)) return 'commented';
		return u.id === me?.id && project(t.project_id)?.watching ? 'project' : null;
	}
	function watchState(t: T.TaskSummary) {
		const mine = me ? reason(t, me) : null;
		return {
			watching: mine !== null,
			watch_reason: mine,
			watchers: users.filter((u) => reason(t, u) !== null)
		};
	}
	function touch(t: T.TaskSummary) {
		t.updated_at = now();
		const p = project(t.project_id)!;
		recount(p);
		emit('task.updated', { project_id: p.id, task: { ...t } });
	}
	function setStatus(t: T.TaskSummary, statusId: number) {
		const s = project(t.project_id)!.statuses.find((x) => x.id === statusId);
		if (!s) return;
		t.status_id = s.id;
		t.status_category = s.category;
		t.completed_at = s.category === 'done' ? (t.completed_at ?? now()) : null;
		t.started_at =
			s.category === 'active' || s.category === 'done' ? (t.started_at ?? now()) : null;
	}
	/**
	 * After a change of status: a done task that repeats is followed by the next one, and opening it
	 * takes that back. Simplified: without subtasks and shopping items, and it always goes back.
	 */
	function repeatTask(t: T.TaskSummary) {
		const done = t.status_category === 'done';
		const p = project(t.project_id)!;
		if (done && t.repeat) {
			const d = new Date(`${t.due_date ?? day(0)}T12:00:00`);
			const months = { month: 1, '3_months': 3, '6_months': 6, year: 12 }[t.repeat as string];
			do {
				if (months) d.setMonth(d.getMonth() + months);
				else d.setDate(d.getDate() + (t.repeat === 'week' ? 7 : 14));
			} while (d.toISOString().slice(0, 10) <= day(0));
			const { title, priority, assignees, label_ids, repeat } = t;
			const next = addTask(p, title, 0, {
				...{ priority, assignees, label_ids, repeat },
				due_date: d.toISOString().slice(0, 10)
			});
			const { id, ref, planned_start_date, due_date } = next;
			t.repeat = null;
			t.repeat_next = { id, ref, planned_start_date, due_date };
			emit('task.created', { project_id: p.id, task: { ...next } });
		} else if (!done && t.repeat_next) {
			const at = tasks.findIndex((x) => x.id === t.repeat_next!.id);
			const [next] = at >= 0 ? tasks.splice(at, 1) : [];
			t.repeat = next?.repeat ?? null;
			t.repeat_next = null;
			if (next) emit('task.deleted', { project_id: p.id, task_id: next.id, parent_id: null });
		}
	}
	/** A task with subtasks takes its status from them (docs/api.md, Tasks). */
	function follow(id: number | null) {
		const t = tasks.find((x) => x.id === id);
		const subs = t ? counted(t) : [];
		if (!t || subs.length === 0) return;
		const { statuses } = project(t.project_id)!;
		const first = (c: T.StatusCategory) => statuses.find((s) => s.category === c);
		const least = statuses.find(
			(s) => s.category !== 'done' && subs.some((x) => x.status_id === s.id)
		);
		const begun = subs.some((x) => ['active', 'done'].includes(x.status_category));
		const to = !least ? first('done') : ((begun ? first('active') : undefined) ?? least);
		if (!to || to.id === t.status_id) return;
		setStatus(t, to.id);
		t.position = Math.max(0, ...tasks.map((x) => x.position)) + 1024;
		repeatTask(t);
		touch(t);
	}
	const followAll = (p: T.ProjectDetail) =>
		[...tasks].filter((t) => t.project_id === p.id).forEach((t) => follow(t.id));
	/** Somebody wants another status for a task whose subtasks say what it is. */
	const notFree = (t: T.TaskSummary, statusId: unknown) =>
		statusId !== undefined && statusId !== t.status_id && counted(t).length > 0;
	const statusFollows = () =>
		err(422, 'status_from_subtasks', 'follows from the subtasks of the task', {
			status_id: 'follows from the subtasks of the task'
		});
	/** Where a new subtask starts if nobody says: first column, the first one where its task stands. */
	function subtaskStatus(p: T.ProjectDetail, parentId: number): number {
		const parent = tasks.find((x) => x.id === parentId)!;
		if (tasks.some((x) => x.parent_id === parentId)) return p.statuses[0].id;
		if (parent.status_category !== 'done') return parent.status_id;
		return (p.statuses.find((s) => s.category === 'active') ?? p.statuses[0]).id;
	}
	const prioRank: Record<T.Priority, number> = { urgent: 3, high: 2, medium: 1, low: 0 };
	function todo(p: T.ProjectDetail): T.Todo {
		const open = tasks.filter((t) => t.project_id === p.id && !over(t));
		const hasOpenSubs = (t: T.TaskSummary) => open.some((s) => s.parent_id === t.id);
		const parent = (t: T.TaskSummary) => tasks.find((x) => x.id === t.parent_id) ?? null;
		const cand = open.filter((t) => !hasOpenSubs(t));
		// Simplified: a booking does not move its task to `waiting_for_provider` (rule 9).
		const next = cand
			.filter(
				(t) => !t.blocked && (t.status_category === 'ready' || t.status_category === 'active')
			)
			.sort((a, b) => prioRank[b.priority] - prioRank[a.priority] || a.id - b.id)
			.map((t) => ({
				task: t,
				effective_priority: t.priority,
				boosted_by: null,
				unblocks_count: t.blocks_count,
				parent: parent(t),
				commission_action: null
			}));
		const blocked = cand
			.filter((t) => t.blocked)
			.map((t) => ({
				task: t,
				effective_priority: t.priority,
				waiting_for: detail(t).blocked_by.filter((b) => 'status_category' in b && !over(b)),
				waiting_decisions: t.waiting_decisions,
				parent: parent(t)
			}));
		return { decisions: choices.todo(blocked), next, waiting_for_provider: [], blocked };
	}

	function graph(projectIds: number[], edges: T.DependencyEdge[], query: URLSearchParams): Reply {
		const decisions = choices.graph(projectIds, query.get('include_done') === 'true');
		const ids = new Set([
			...edges.flatMap((e) => [e.from, e.to]),
			...decisions.flatMap((d) => [...d.task_ids, ...d.options.flatMap((o) => o.task_ids)])
		]);
		return { status: 200, body: { nodes: tasks.filter((t) => ids.has(t.id)), edges, decisions } };
	}

	const settings: T.UserSettings = {
		locale: 'de',
		timezone: 'Europe/Berlin',
		initialized: false,
		email: me?.email ?? '',
		email_enabled: true,
		email_kinds: {
			assigned: true,
			mentioned: true,
			commented: true,
			unblocked: true,
			changed: true
		},
		email_delay_minutes: 15,
		digest: 'off',
		digest_time: '07:00',
		digest_weekday: 1,
		push_kinds: {
			assigned: true,
			mentioned: true,
			commented: true,
			unblocked: true,
			changed: true
		},
		mail_available: true
	};
	/** Devices with notifications, with the address that tells them apart. */
	const devices: (T.PushDevice & { endpoint: string })[] = [];

	/** Newest first; empty unless a test (or the console) fills it. */
	const notifications: T.Notification[] = [];

	function handle(method: string, path: string, query: URLSearchParams, body: Json): Reply {
		const m = (re: RegExp) => re.exec(path);
		let r: RegExpExecArray | null;

		if (path === '/auth/config')
			return {
				status: 200,
				body: {
					dev_auth: opts.devAuth ?? true,
					oidc: opts.oidc ?? false,
					...(opts.sourceUrl ? { source_url: opts.sourceUrl } : {}),
					...(opts.demo ? { demo_users: users.map(({ name, email }) => ({ name, email })) } : {})
				}
			};
		if (path === '/auth/dev-login' && method === 'POST') {
			const email = String(body.email ?? '');
			me = users.find((u) => u.email === email) ?? null;
			if (!me) {
				me = { id: nextId++, name: String(body.name || email), email, avatar_url: null };
				users.push(me);
			}
			return { status: 204 };
		}
		if (path === '/auth/logout' || path === '/auth/logout-all') {
			me = null;
			return { status: 204 };
		}
		if (!path.startsWith('/api/v1')) return err(404, 'not_found', 'no such route');
		path = path.slice('/api/v1'.length);
		if (!me) return err(401, 'unauthorized', 'sign in first');

		if (path === '/me') return { status: 200, body: { ...me, admin: me.id === 1 } };
		const helped = helper.handle(method, path, query, body);
		if (helped) return helped;
		if (path === '/me/avatar' && (method === 'PUT' || method === 'DELETE')) {
			// The mock shows the upload as it came (mockFetch turns the file into an address).
			if (method === 'PUT' && !body.file_url) return err(422, 'validation', 'file: is required');
			me.avatar_url = method === 'PUT' ? String(body.file_url) : null;
			emit('user.updated', { user: { ...me } });
			return { status: 200, body: { ...me } };
		}
		if (path === '/me/calendar') {
			if (method === 'DELETE') {
				calendar = null;
				return { status: 204 };
			}
			if (method === 'POST') {
				const chosen = calendar ?? { all_tasks: false, appointments: true, target_dates: true };
				calendar = { ...chosen, created_at: now(), last_used_at: null };
				const url = `https://bee.example.org/calendar/${'x'.repeat(40)}${nextId++}.ics`;
				return { status: 201, body: { feed: { ...calendar }, url } };
			}
			if (method === 'PATCH') {
				if (!calendar) return err(404, 'not_found', 'not found');
				Object.assign(calendar, body);
			}
			return { status: 200, body: { feed: calendar && { ...calendar } } };
		}
		if (path === '/me/settings/test-mail' && method === 'POST')
			return settings.mail_available
				? { status: 204 }
				: err(409, 'conflict', 'the server has no SMTP configured');
		if (path === '/me/settings/summary-preview')
			return {
				status: 200,
				body: {
					empty: false,
					subject: 'Deine Woche',
					text: 'Fliesen aussuchen',
					html: '<h1 style="font:600 20px sans-serif">Deine Woche</h1><p>Fliesen aussuchen</p>'
				}
			};
		if (path === '/me/settings') {
			if (method === 'PATCH') {
				const { email_kinds, push_kinds, ...rest } = body as T.UserSettingsUpdate;
				Object.assign(settings, rest);
				if (rest.locale && rest.timezone) settings.initialized = true;
				Object.assign(settings.email_kinds, email_kinds ?? {});
				Object.assign(settings.push_kinds, push_kinds ?? {});
			}
			return {
				status: 200,
				body: {
					...settings,
					email: me.email,
					email_kinds: { ...settings.email_kinds },
					push_kinds: { ...settings.push_kinds }
				}
			};
		}
		if (path.startsWith('/me/push')) {
			const shown = ({ id, name, created_at, seen_at }: T.PushDevice) => ({
				id,
				name,
				created_at,
				seen_at
			});
			const at = devices.findIndex(
				(d) => d.endpoint === body.endpoint || path.startsWith(`/me/push/devices/${d.id}`)
			);
			if (path === '/me/push')
				return {
					status: 200,
					body: { public_key: 'BGtleQ', devices: devices.map(shown) } satisfies T.PushInfo
				};
			if (path === '/me/push/devices' && at < 0) {
				const now = new Date().toISOString();
				const device = { id: nextId++, name: String(body.name), created_at: now, seen_at: now };
				devices.unshift({ ...device, endpoint: String(body.endpoint) });
				return { status: 200, body: device };
			}
			if (at < 0) return err(404, 'not_found', 'not found');
			if (method === 'DELETE') devices.splice(at, 1);
			if (method === 'DELETE' || path.endsWith('/test')) return { status: 204 };
			return { status: 200, body: shown(devices[at]) };
		}
		if ((r = m(/^\/projects\/(\d+)\/watch$/))) {
			const p = project(Number(r[1]));
			if (!p) return err(404, 'not_found', 'no such project');
			p.watching = method === 'PUT';
			return { status: 200, body: { watching: p.watching } };
		}
		if ((r = m(/^\/projects\/(\d+)\/trash$/)))
			return {
				status: 200,
				body: trash
					.filter((x) => x.task.project_id === Number(r![1]))
					.map((x) => ({
						task_id: x.task.id,
						project_id: x.task.project_id,
						ref: x.task.ref,
						title: x.task.title,
						parent_title: x.parent,
						subtask_count: x.gone.length - 1,
						deleted_by: x.by,
						deleted_at: x.at,
						expires_at: new Date(Date.parse(x.at) + 30 * 86_400_000).toISOString()
					}))
			};
		if ((r = m(/^\/trash\/(\d+)(\/restore)?$/))) {
			const i = trash.findIndex((x) => x.task.id === Number(r![1]));
			if (i < 0) return err(404, 'not_found', 'not found');
			const [{ task: t, gone }] = trash.splice(i, 1);
			if (r[2]) {
				if (!tasks.some((x) => x.id === t.parent_id)) t.parent_id = null;
				tasks.push(...gone);
				recount(project(t.project_id)!);
				for (const x of gone) emit('task.created', { project_id: t.project_id, task: { ...x } });
				follow(t.parent_id);
			}
			emit('trash.changed', { project_id: t.project_id });
			return r[2] ? { status: 200, body: detail(t) } : { status: 204 };
		}
		if ((r = m(/^\/tasks\/(\d+)\/watch$/))) {
			const t = tasks.find((x) => x.id === Number(r![1]));
			if (!t) return err(404, 'not_found', 'no such task');
			watches.set(`${t.id}/${me.id}`, method === 'PUT');
			const now = watchState(t);
			return { status: 200, body: { watching: now.watching, reason: now.watch_reason } };
		}
		const chosen = choices.handle(method, path, body, query);
		if (chosen) return chosen;
		const booked = booking.handle(method, path, body, query);
		if (booked) return booked;
		if (path === '/instance')
			return me.id === 1
				? {
						status: 200,
						body: {
							version: 'v1.2.0',
							base_url: 'https://bee.example.org',
							sign_in: 'id.example.org',
							dev_auth: false,
							admins: [me.email],
							users: users.length,
							projects: projects.length,
							max_upload_mb: 25,
							default_locale: 'de',
							default_timezone: 'Europe/Berlin',
							wiki_mirror: false,
							mail: {
								available: settings.mail_available,
								server: settings.mail_available ? 'mail.example.org:587' : '',
								from: settings.mail_available ? 'bee@example.org' : '',
								waiting: 0,
								failed: 0,
								last_sent_at: null,
								last_error: null
							}
						} satisfies T.Instance
					}
				: err(403, 'forbidden', 'only an admin of this BeeProject can do this');
		if (path === '/users') return { status: 200, body: users };
		if (path === '/projects' && method === 'GET') {
			const archived = query.get('archived') === 'true';
			const list = projects.filter((p) => p.archived === archived);
			return { status: 200, body: query.get('details') === 'true' ? list : list.map(summary) };
		}
		if (path === '/projects' && method === 'POST') {
			const key = String(body.key ?? '');
			if (!/^[A-Z][A-Z0-9]{1,5}$/.test(key))
				return err(422, 'validation', 'invalid key', { key: 'invalid key' });
			if (projects.some((p) => p.key === key)) return err(409, 'conflict', 'key in use');
			const p = addProject(key, String(body.name ?? key), (body.target_date as string) ?? null);
			p.description = String(body.description ?? '');
			if (body.locale === 'de')
				['Idee', 'Zu klären', 'Bereit', 'In Arbeit', 'Erledigt'].forEach(
					(n, i) => (p.statuses[i].name = n)
				);
			return { status: 201, body: summary(p) };
		}
		// The shell of a copy only: columns and settings, no tasks.
		if ((r = m(/^\/projects\/(\d+)\/duplicate$/)) && method === 'POST') {
			const from = project(Number(r[1]));
			if (!from) return err(404, 'not_found', 'no such project');
			const key = String(body.key ?? '');
			if (projects.some((p) => p.key === key)) return err(409, 'conflict', 'key in use');
			const p = addProject(key, String(body.name), (body.target_date as string) ?? null);
			Object.assign(p, { description: from.description, color: from.color });
			return { status: 201, body: summary(p) };
		}
		if ((r = m(/^\/projects\/(\d+)$/))) {
			const p = project(Number(r[1]));
			if (!p) return err(404, 'not_found', 'no such project');
			if (method === 'GET') return { status: 200, body: p };
			if (method === 'PATCH') {
				Object.assign(p, body);
				emit('project.updated', { project_id: p.id });
				return { status: 200, body: summary(p) };
			}
			if (method === 'DELETE') {
				projects.splice(projects.indexOf(p), 1);
				emit('project.deleted', { project_id: p.id });
				return { status: 204 };
			}
		}
		if (method === 'GET' && (r = m(/^\/(tasks|todo|graph|timeline)$/))) {
			const active = projects.filter((p) => !p.archived);
			const mine = tasks.filter((t) => active.some((p) => p.id === t.project_id));
			const edges = mine.flatMap((t) =>
				(details.get(t.id)?.blocked_by ?? []).map((from) => ({ from, to: t.id }))
			);
			if (r[1] === 'tasks') {
				const subs = query.get('include_subtasks') === 'true';
				return { status: 200, body: mine.filter((t) => subs || t.parent_id === null) };
			}
			if (r[1] === 'todo') {
				const lists = active.map(todo);
				return {
					status: 200,
					body: {
						decisions: lists.flatMap((l) => l.decisions),
						next: lists.flatMap((l) => l.next),
						waiting_for_provider: lists.flatMap((l) => l.waiting_for_provider),
						blocked: lists.flatMap((l) => l.blocked)
					}
				};
			}
			if (r[1] === 'timeline') return { status: 200, body: { tasks: mine, edges } };
			return graph(
				active.map((p) => p.id),
				edges,
				query
			);
		}
		if (
			(r = m(/^\/projects\/(\d+)\/(tasks|todo|graph|timeline|shopping|costs|labels|statuses)$/))
		) {
			const p = project(Number(r[1]));
			if (!p) return err(404, 'not_found', 'no such project');
			const mine = tasks.filter((t) => t.project_id === p.id);
			const edges = mine.flatMap((t) =>
				(details.get(t.id)?.blocked_by ?? []).map((from) => ({ from, to: t.id }))
			);
			switch (r[2]) {
				case 'tasks': {
					if (method === 'POST') {
						if (!String(body.title ?? '').trim())
							return err(422, 'validation', 'title is required', { title: 'required' });
						if (tooMany(p, people(body.assignee_ids), [])) return oneAssignee();
						const statusId =
							(body.status_id as number) ??
							(body.parent_id ? subtaskStatus(p, body.parent_id as number) : p.statuses[0].id);
						const t = addTask(
							p,
							String(body.title),
							p.statuses.findIndex((s) => s.id === statusId),
							{
								priority: (body.priority as T.Priority) ?? 'medium',
								assignees: people(body.assignee_ids),
								due_date: (body.due_date as string) ?? null,
								repeat: (body.repeat as T.Repeat) ?? null,
								planned_start_date: (body.planned_start_date as string) ?? null,
								label_ids: (body.label_ids as number[]) ?? [],
								parent_id: (body.parent_id as number) ?? null
							}
						);
						details.get(t.id)!.description = String(body.description ?? '');
						const list = tasks
							.filter(
								(x) =>
									x.id !== t.id &&
									x.parent_id === t.parent_id &&
									x.project_id === p.id &&
									(t.parent_id !== null || x.status_id === t.status_id)
							)
							.sort((a, b) => a.position - b.position);
						const at = list.findIndex((x) => x.id === body.before_task_id);
						if (at >= 0)
							t.position = at
								? (list[at - 1].position + list[at].position) / 2
								: list[at].position - 1024;
						emit('task.created', { project_id: p.id, task: { ...t } });
						follow(t.parent_id);
						return { status: 201, body: detail(t) };
					}
					const subs = query.get('include_subtasks') === 'true';
					const done = query.get('include_done') !== 'false';
					return {
						status: 200,
						body: mine.filter(
							(t) => (subs || t.parent_id === null) && (done || t.status_category !== 'done')
						)
					};
				}
				case 'todo':
					return { status: 200, body: todo(p) };
				case 'graph': {
					return graph([p.id], edges, query);
				}
				case 'timeline':
					return { status: 200, body: { tasks: mine, edges } };
				case 'shopping': {
					const groups = mine
						.map((t) => ({ t, items: itemsOf(t) }))
						.filter((g) => g.items.length > 0)
						.map((g) => ({
							task: g.t,
							parent: null,
							effective_priority: g.t.priority,
							next:
								!g.t.blocked && g.t.status_category !== 'backlog' && g.t.status_category !== 'done',
							items: g.items,
							open_cents: g.t.shopping_open_cents
						}));
					const sum = (state: T.ShoppingState) =>
						groups
							.flatMap((g) => g.items)
							.filter((i) => i.state === state)
							.reduce((s, i) => s + (i.total_cents ?? 0), 0);
					return {
						status: 200,
						body: {
							currency: p.currency,
							totals: {
								open_cents: sum('open'),
								ordered_cents: sum('ordered'),
								bought_cents: sum('bought'),
								open_unpriced_count: groups
									.flatMap((g) => g.items)
									.filter((i) => i.state === 'open' && i.total_cents === null).length,
								next_cents: groups.filter((g) => g.next).reduce((s, g) => s + g.open_cents, 0)
							},
							groups
						}
					};
				}
				case 'costs': {
					const cents = (state: T.ShoppingState) =>
						mine
							.flatMap(itemsOf)
							.filter((i) => i.state === state)
							.reduce((sum, i) => sum + (i.total_cents ?? 0), 0);
					const materials = {
						open_cents: cents('open'),
						ordered_cents: cents('ordered'),
						bought_cents: cents('bought')
					};
					const contractors = booking.overview(p).totals;
					const costs: T.ProjectCosts = {
						currency: p.currency,
						materials,
						contractors,
						spent_cents: materials.bought_cents + contractors.paid_cents,
						committed_cents:
							materials.ordered_cents +
							contractors.commissioned_cents +
							contractors.done_unpaid_cents,
						planned_cents: materials.open_cents + contractors.quoted_cents
					};
					return { status: 200, body: costs };
				}
				case 'labels':
					if (method === 'POST') {
						const l = {
							id: nextId++,
							project_id: p.id,
							name: String(body.name),
							color: String(body.color)
						};
						p.labels.push(l);
						emit('project.updated', { project_id: p.id });
						return { status: 201, body: l };
					}
					break;
				case 'statuses':
					if (method === 'POST') {
						const s: T.Status = {
							id: nextId++,
							project_id: p.id,
							name: String(body.name),
							category: body.category as T.StatusCategory,
							position: p.statuses.length,
							color: String(body.color ?? '#9a8f85')
						};
						p.statuses.push(s);
						emit('project.updated', { project_id: p.id });
						return { status: 201, body: s };
					}
					break;
			}
		}
		// Settings (task 10): members, statuses, labels
		if ((r = m(/^\/projects\/(\d+)\/members\/(\d+)$/))) {
			const p = project(Number(r[1]));
			const user = users.find((u) => u.id === Number(r![2]));
			if (!p || !user) return err(404, 'not_found', 'not found');
			const old = p.members.find((x) => x.user.id === user.id);
			const lastOwner =
				old?.role === 'owner' && p.members.filter((x) => x.role === 'owner').length === 1;
			if (lastOwner && (method === 'DELETE' || body.role !== 'owner'))
				return err(409, 'conflict', 'the project needs at least one owner');
			p.members = p.members.filter((x) => x !== old);
			const member: T.Member = { user, role: body.role as T.Role };
			if (method === 'PUT') p.members.push(member);
			emit('project.updated', { project_id: p.id });
			return method === 'PUT' ? { status: 200, body: member } : { status: 204 };
		}
		if ((r = m(/^\/projects\/(\d+)\/statuses\/order$/)) && method === 'PUT') {
			const p = project(Number(r[1]));
			if (!p) return err(404, 'not_found', 'no such project');
			const ids = body.ids as number[];
			p.statuses.sort((a, b) => ids.indexOf(a.id) - ids.indexOf(b.id));
			p.statuses.forEach((s, i) => (s.position = i));
			followAll(p);
			emit('project.updated', { project_id: p.id });
			return { status: 200, body: p.statuses };
		}
		if ((r = m(/^\/(statuses|labels)\/(\d+)$/))) {
			const id = Number(r[2]);
			const kind = r[1] as 'statuses' | 'labels';
			const p = projects.find((x) => x[kind].some((y) => y.id === id));
			if (!p) return err(404, 'not_found', 'not found');
			if (method === 'PATCH') {
				const item = p[kind].find((x) => x.id === id)!;
				Object.assign(item, body);
				for (const t of tasks)
					if (kind === 'statuses' && t.status_id === id) {
						setStatus(t, id);
						touch(t);
					}
				if (kind === 'statuses') followAll(p);
				emit('project.updated', { project_id: p.id });
				return { status: 200, body: item };
			}
			if (method === 'DELETE') {
				if (kind === 'statuses') {
					const inside = tasks.filter((t) => t.status_id === id);
					const to = Number(query.get('move_to'));
					if (inside.length > 0 && !p.statuses.some((s) => s.id === to && s.id !== id))
						return err(422, 'validation', 'move_to is required', { move_to: 'is required' });
					for (const t of inside) {
						setStatus(t, to);
						touch(t);
					}
					p.statuses = p.statuses.filter((s) => s.id !== id);
					followAll(p);
				} else {
					for (const t of tasks) t.label_ids = t.label_ids.filter((x) => x !== id);
					p.labels = p.labels.filter((l) => l.id !== id);
				}
				emit('project.updated', { project_id: p.id });
				return { status: 204 };
			}
		}
		if ((r = m(/^\/tasks\/by-ref\/(.+)$/))) {
			const t = tasks.find((x) => x.ref === decodeURIComponent(r![1]));
			return t ? { status: 200, body: detail(t) } : err(404, 'not_found', 'no such task');
		}
		if ((r = m(/^\/tasks\/(\d+)(?:\/(move|comments|activity|shopping-items|dependencies))?$/))) {
			const t = tasks.find((x) => x.id === Number(r![1]));
			if (!t) return err(404, 'not_found', 'no such task');
			const sub = r[2];
			if (!sub && method === 'GET') return { status: 200, body: detail(t) };
			if (!sub && method === 'PATCH') {
				const { status_id, assignee_ids, description, ...rest } = body as Json & {
					status_id?: number;
					assignee_ids?: number[] | null;
					description?: string;
				};
				if (notFree(t, status_id)) return statusFollows();
				const parentBefore = t.parent_id;
				if (assignee_ids !== undefined) {
					const next = people(assignee_ids);
					if (tooMany(project(t.project_id)!, next, t.assignees)) return oneAssignee();
					t.assignees = next;
				}
				Object.assign(t, rest);
				if (status_id !== undefined) setStatus(t, status_id);
				if (description !== undefined) details.get(t.id)!.description = description;
				if (t.parent_id !== null) t.repeat = null;
				repeatTask(t);
				touch(t);
				for (const id of new Set([parentBefore, t.parent_id])) follow(id);
				return { status: 200, body: detail(t) };
			}
			if (!sub && method === 'DELETE') {
				const gone = tasks.filter((x) => x.id === t.id || x.parent_id === t.id);
				trash.unshift({
					task: t,
					gone,
					by: me,
					at: now(),
					parent: tasks.find((x) => x.id === t.parent_id)?.title ?? null
				});
				for (const x of gone) tasks.splice(tasks.indexOf(x), 1);
				recount(project(t.project_id)!);
				emit('trash.changed', { project_id: t.project_id });
				emit('task.deleted', { project_id: t.project_id, task_id: t.id, parent_id: t.parent_id });
				follow(t.parent_id);
				return { status: 204 };
			}
			if (sub === 'move' && method === 'POST') {
				if (notFree(t, body.status_id)) return statusFollows();
				if (body.status_id !== undefined) setStatus(t, body.status_id as number);
				repeatTask(t);
				const column = tasks
					.filter(
						(x) => x.status_id === t.status_id && x.parent_id === t.parent_id && x.id !== t.id
					)
					.sort((a, b) => a.position - b.position);
				const before = column.findIndex((x) => x.id === body.before_task_id);
				const prev = before < 0 ? column[column.length - 1] : column[before - 1];
				const next = before < 0 ? undefined : column[before];
				t.position = next
					? ((prev?.position ?? 0) + next.position) / 2
					: (prev?.position ?? 0) + 1024;
				touch(t);
				follow(t.parent_id);
				return { status: 200, body: t };
			}
			if (sub === 'comments') {
				if (method === 'POST') {
					const c: T.Comment = {
						id: nextId++,
						task_id: t.id,
						author: me,
						body: String(body.body ?? ''),
						created_at: now(),
						updated_at: now(),
						edited: false
					};
					comments.push(c);
					t.comment_count++;
					touch(t);
					emit('task.detail_changed', { project_id: t.project_id, task_id: t.id });
					return { status: 201, body: c };
				}
				return { status: 200, body: comments.filter((c) => c.task_id === t.id) };
			}
			if (sub === 'shopping-items') {
				if (method !== 'POST') return { status: 200, body: itemsOf(t).map((i) => ({ ...i })) };
				if (!String(body.name ?? '').trim())
					return err(422, 'validation', 'name is required', { name: 'is required' });
				const item = addItem(t, body as { name: string });
				emit('task.detail_changed', { project_id: t.project_id, task_id: t.id });
				touch(t);
				return { status: 201, body: { ...item } };
			}
			if (sub === 'dependencies' && method === 'POST') {
				const by = Number(body.blocked_by_id);
				if (by === t.id || details.get(by)?.blocked_by.includes(t.id))
					return err(409, 'dependency_cycle', 'that would be a cycle');
				details.get(t.id)!.blocked_by.push(by);
				touch(t);
				return { status: 200, body: detail(t) };
			}
			if (method === 'GET') return { status: 200, body: [] };
		}
		if ((r = m(/^\/shopping-items\/(\d+)(\/move)?$/))) {
			const item = shopping.find((x) => x.id === Number(r![1]));
			const t = tasks.find((x) => x.id === item?.task_id);
			if (!item || !t) return err(404, 'not_found', 'shopping item not found');
			if (method === 'DELETE') shopping.splice(shopping.indexOf(item), 1);
			else if (r[2]) {
				const rest = itemsOf(t).filter((x) => x.id !== item.id);
				const at = rest.findIndex((x) => x.id === body.before_id);
				rest.splice(at < 0 ? rest.length : at, 0, item);
				rest.forEach((x, i) => (x.position = (i + 1) * 1024));
			} else changeItem(item, body);
			emit('task.detail_changed', { project_id: t.project_id, task_id: t.id });
			touch(t);
			return method === 'DELETE' ? { status: 204 } : { status: 200, body: { ...item } };
		}
		if (path === '/search') {
			// Every word must match; a subtask is also found by its parent's title (item 47).
			const words = (query.get('q') ?? '').toLowerCase().split(/\s+/).filter(Boolean);
			const found = tasks.filter((t) => {
				const parent = tasks.find((p) => p.id === t.parent_id)?.title ?? '';
				const text = `${t.ref} ${parent} ${t.title}`.toLowerCase();
				return words.every((w) => text.includes(w));
			});
			return { status: 200, body: found.slice(0, Number(query.get('limit') ?? 20)) };
		}
		// The wiki is empty here; its pages need the real backend.
		if (method === 'GET' && ['/wiki/search', '/wiki/tree', '/wiki/history'].includes(path))
			return { status: 200, body: [] };
		if (path === '/notifications')
			return {
				status: 200,
				body: {
					items: notifications.map((n) => ({ ...n })),
					unread_count: notifications.filter((n) => !n.read).length
				}
			};
		if (path === '/notifications/read-all') {
			for (const n of notifications) n.read = true;
			return { status: 204 };
		}
		if ((r = m(/^\/notifications\/(\d+)\/read$/))) {
			for (const n of notifications) if (n.id === Number(r[1])) n.read = true;
			return { status: 204 };
		}
		return err(404, 'not_found', `the mock has no ${method} ${path}`);
	}

	const mockFetch: typeof fetch = async (input, init) => {
		const req = typeof input === 'string' || input instanceof URL ? null : input;
		const url = new URL(req ? req.url : String(input), 'http://localhost');
		const method = (init?.method ?? req?.method ?? 'GET').toUpperCase();
		let body: Json = {};
		if (typeof init?.body === 'string' && init.body) body = JSON.parse(init.body) as Json;
		const file = init?.body instanceof FormData ? init.body.get('file') : null;
		if (file instanceof Blob && url.pathname === '/api/v1/me/avatar') {
			let address = 'blob:mock-avatar'; // where there is no object URL (unit tests)
			try {
				address = URL.createObjectURL(file);
			} catch {
				// keep the stand-in
			}
			body = { file_url: address };
		}
		const reply = handle(method, url.pathname, url.searchParams, body);
		return new Response(reply.body === undefined ? null : JSON.stringify(reply.body), {
			status: reply.status,
			headers: { 'Content-Type': 'application/json' }
		});
	};

	return {
		fetch: mockFetch,
		handle,
		/** Listen to what the SSE stream would send. */
		subscribe(fn: (type: string, data: unknown) => void) {
			listeners.add(fn);
			return () => listeners.delete(fn);
		},
		emit,
		assistant: helper,
		data: {
			users,
			projects,
			tasks,
			shopping,
			notifications,
			settings,
			devices,
			contractors: booking.contractors,
			commissions: booking.commissions
		}
	};
}

export type Mock = ReturnType<typeof createMock>;

/** Patch `fetch` and `EventSource` of this browser tab with the mock. */
export function installMock(): Mock {
	const w = window as unknown as { __beeMock?: Mock };
	if (w.__beeMock) return w.__beeMock;
	// Stay signed in across reloads unless signed out on purpose.
	const mock = createMock({ signedIn: sessionStorage.getItem('bee.mock.out') !== '1' });
	const real = window.fetch.bind(window);
	window.fetch = (input, init) => {
		const url = new URL(
			typeof input === 'string' || input instanceof URL ? String(input) : input.url,
			location.origin
		);
		if (url.origin !== location.origin || !/^\/(api|auth)\//.test(url.pathname))
			return real(input, init);
		if (url.pathname.startsWith('/auth/logout')) sessionStorage.setItem('bee.mock.out', '1');
		if (url.pathname === '/auth/dev-login') sessionStorage.removeItem('bee.mock.out');
		return new Promise((resolve) => setTimeout(() => resolve(mock.fetch(input, init)), 120));
	};

	class MockEventSource extends EventTarget {
		onopen: ((e: Event) => void) | null = null;
		onerror: ((e: Event) => void) | null = null;
		set onmessage(run: (e: MessageEvent) => void) {
			this.addEventListener('message', (e) => run(e as MessageEvent));
		}
		readyState = 1;
		private off: () => void;
		constructor(readonly url: string) {
			super();
			const talk = /\/assistant\/conversations\/([^/]+)\/events/.exec(url);
			if (talk) {
				const after = Number(new URL(url, location.origin).searchParams.get('after'));
				this.off = () => {};
				setTimeout(() => {
					this.off = mock.assistant.stream(talk[1], after, (e) =>
						this.dispatchEvent(new MessageEvent(e ? 'message' : 'end', { data: JSON.stringify(e) }))
					);
				}, 0);
				return;
			}
			this.off = mock.subscribe((type, data) =>
				this.dispatchEvent(new MessageEvent(type, { data: JSON.stringify(data) }))
			);
			setTimeout(() => this.onopen?.(new Event('open')), 0);
		}
		close() {
			this.off();
			this.readyState = 2;
		}
	}
	(window as unknown as { EventSource: unknown }).EventSource = MockEventSource;
	w.__beeMock = mock;
	console.info('[bee] mock API active (npm run dev:mock)');
	return mock;
}

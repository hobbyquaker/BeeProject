/**
 * Service providers and bookings without any UI: which bookings are alternatives to each other,
 * what has to be done next, sums, filters, and what a form changes. Pure functions over the
 * API's types, shared by the task's section, the project overview and the phone layout (task 23).
 */
import type {
	Commission,
	CommissionAction,
	CommissionCreate,
	CommissionOverview,
	CommissionState,
	CommissionUpdate,
	Contractor,
	ContractorCreate,
	Id,
	Payment,
	Priority,
	ProjectCosts,
	Status,
	StatusCategory,
	TaskCreate,
	TaskSummary
} from '$lib/api';
import { daysFromToday } from '$lib/i18n/index.svelte';
import { completeUrl, webUrl } from '$lib/features/shopping/logic';

/* ── money ─────────────────────────────────────────────────────────────────────────────── */

/** What a booking costs as far as one knows: the invoice, else the quote. */
export function amount(c: Commission): number | null {
	return c.final_cents ?? c.quote_cents;
}

export interface Sums {
	/** The cheapest open quote of every job nobody is booked for, `null` without any. */
	quoted: number | null;
	/** What is still open of the booked ones. */
	booked: number;
	/** What is still open of the finished ones. */
	unpaid: number;
	/** All payments. */
	paid: number;
}

/** The sums of one task's bookings, by the rules of the API's `totals`. */
export function sums(commissions: readonly Commission[]): Sums {
	const out: Sums = { quoted: null, booked: 0, unpaid: 0, paid: 0 };
	for (const lot of lots(commissions)) {
		for (const c of lot) {
			out.paid += c.paid_cents;
			if (c.state === 'commissioned') out.booked += c.open_cents ?? 0;
			else if (c.state === 'done') out.unpaid += c.open_cents ?? 0;
		}
		const best = compare(lot.filter(isOffer))[0]?.commission;
		if (best && best.quote_cents !== null && !lot.some(isBooked))
			out.quoted = (out.quoted ?? 0) + Math.max(0, best.quote_cents - best.paid_cents);
	}
	return out;
}

/** A part is paid, and something is still open. */
export function partlyPaid(c: Commission): boolean {
	return c.paid_cents > 0 && isBooked(c) && !c.paid;
}

/** The payments that "not paid after all" takes back: the ones entered last, until something is open. */
export function lastPayments(c: Commission): Payment[] {
	const rest = [...c.payments].sort((a, b) => a.id - b.id);
	const out: Payment[] = [];
	const price = amount(c);
	const settled = () =>
		price === null
			? rest.some((p) => p.amount_cents === 0)
			: rest.length > 0 && rest.reduce((sum, p) => sum + p.amount_cents, 0) >= price;
	while (settled()) out.push(rest.pop()!);
	return out;
}

export function totalCosts(c: ProjectCosts): number {
	return c.spent_cents + c.committed_cents + c.planned_cents;
}

/* ── alternatives ──────────────────────────────────────────────────────────────────────── */

/** Asked or answered, and not decided yet. */
export function isOffer(c: Commission): boolean {
	return c.state === 'requested' || c.state === 'quoted';
}
export function isBooked(c: Commission): boolean {
	return c.state === 'commissioned' || c.state === 'done';
}

const jobOf = (c: Commission) => c.title.trim().toLowerCase();

/**
 * A task's bookings by job, in their order. Bookings are alternatives when they have the same
 * title, or none: "ask somebody else" keeps it. The same kind of service is no sign, one electrician may
 * wire the room and another one hang the lamp.
 */
export function lots(commissions: readonly Commission[]): Commission[][] {
	const out = new Map<string, Commission[]>();
	for (const c of commissions) out.set(jobOf(c), [...(out.get(jobOf(c)) ?? []), c]);
	return [...out.values()];
}

/** The booking with all others for the same job, in their order. */
export function sameJob(c: Commission, commissions: readonly Commission[]): Commission[] {
	const job = commissions.filter((x) => jobOf(x) === jobOf(c));
	return job.length > 0 ? job : [c];
}

/** The other open offers for the same job, which one turns down after booking `c`. */
export function rivals(c: Commission, commissions: readonly Commission[]): Commission[] {
	return commissions.filter((x) => x.id !== c.id && jobOf(x) === jobOf(c) && isOffer(x));
}

export interface Offer {
	commission: Commission;
	/** The lowest price of at least two. */
	cheapest: boolean;
	/** How much more than the cheapest, in cents; `null` without a comparison. */
	more: number | null;
}

/** Offers side by side: priced ones first, from cheap to dear, then those one still waits for. */
export function compare(offers: readonly Commission[]): Offer[] {
	const prices = offers.map((c) => c.quote_cents).filter((p) => p !== null);
	const min = prices.length >= 2 ? Math.min(...prices) : null;
	return [...offers]
		.sort((a, b) => (a.quote_cents ?? Infinity) - (b.quote_cents ?? Infinity) || a.id - b.id)
		.map((commission) => {
			const p = commission.quote_cents;
			const known = min !== null && p !== null;
			return { commission, cheapest: known && p === min, more: known ? p - min : null };
		});
}

export interface Arranged {
	/** Jobs with several open offers and nobody booked yet. */
	comparisons: Commission[][];
	single: Commission[];
	rejected: Commission[];
}

/** How a task's bookings are shown. */
export function arrange(commissions: readonly Commission[]): Arranged {
	const out: Arranged = {
		comparisons: [],
		single: [],
		rejected: commissions.filter((c) => c.state === 'rejected')
	};
	for (const lot of lots(commissions.filter((c) => c.state !== 'rejected'))) {
		const offers = lot.filter(isOffer);
		if (offers.length >= 2 && !lot.some(isBooked)) {
			out.comparisons.push(offers);
			out.single.push(...lot.filter((c) => !isOffer(c)));
		} else out.single.push(...lot);
	}
	return out;
}

/* ── what to do next ───────────────────────────────────────────────────────────────────── */

export type StepKind =
	/** Nobody found yet. */
	| 'find'
	/** Somebody in mind, not asked yet. */
	| 'ask'
	| 'wait_quote'
	/** Waited long enough: ask again. */
	| 'chase'
	| 'decide'
	| 'compare'
	/** Somebody else got the job, or the task is done: these still think they might. */
	| 'turn_down'
	/** Only planned, and the task is done without it. */
	| 'drop'
	| 'make_appointment'
	| 'appointment'
	| 'running'
	| 'confirm_done'
	| 'pay';

/** Days since the quote was requested. */
export function quietDays(c: Commission): number {
	return Math.max(0, -daysFromToday(c.state_since));
}

function actionOf(c: Commission): CommissionAction | null {
	switch (c.state) {
		case 'planned':
			return 'find';
		case 'requested':
			return 'wait_for_quote';
		case 'quoted':
			return 'decide';
		case 'commissioned': {
			const last = c.appointment_end ?? c.appointment_start;
			return last && daysFromToday(last) < 0 ? 'confirm_done' : 'wait_for_appointment';
		}
		case 'done':
			return c.paid ? null : 'pay';
		default:
			return null;
	}
}

/** The next step of one booking; `action` is the API's word for it where there is one. */
export function stepOf(
	c: Commission,
	action: CommissionAction | null = actionOf(c)
): StepKind | null {
	switch (action) {
		case 'find':
			return c.contractor ? 'ask' : 'find';
		case 'wait_for_quote':
			return c.quote_overdue ? 'chase' : 'wait_quote';
		case 'wait_for_appointment':
			if (!c.appointment_start) return 'make_appointment';
			return daysFromToday(c.appointment_start) <= 0 ? 'running' : 'appointment';
		default:
			return action;
	}
}

export interface Step {
	key: string;
	kind: StepKind;
	task: TaskSummary;
	priority: Priority;
	/** Usually one; several when they are alternatives for the same job. */
	commissions: Commission[];
	/** Offers of the same job that have not arrived yet (for `decide` and `compare`). */
	waiting: number;
}

/** Steps where the others have to move, not you. */
const WAITING: readonly StepKind[] = ['wait_quote', 'running'];

/**
 * The to-dos of a project in the todo order: `next_actions` of the API with the offers for one
 * job folded into one step, cut into what is yours to do and what only needs patience. A date
 * that is still ahead is no step: it is in `appointments`, the agenda beside the list.
 */
export function nextSteps(o: Pick<CommissionOverview, 'groups' | 'next_actions'>): {
	yours: Step[];
	waiting: Step[];
} {
	const actions = new Map(o.next_actions.map((a) => [a.commission.id, a]));
	const steps: Step[] = [];
	for (const g of o.groups) {
		const add = (kind: StepKind | null, commissions: Commission[], waiting = 0) => {
			if (!kind || kind === 'appointment') return;
			const priority = actions.get(commissions[0].id)?.effective_priority ?? g.task.priority;
			const key = `${kind}-${commissions[0].id}`;
			steps.push({ key, kind, task: g.task, priority, commissions, waiting });
		};
		// Nobody is hired for work that is finished, whoever ticked it off, or that is not needed.
		const finished = g.task.status_category === 'done' || !!g.task.not_needed;
		for (const lot of lots(g.commissions.filter((c) => c.state !== 'rejected'))) {
			const offers = lot.filter(isOffer);
			if (offers.length > 0 && (finished || lot.some(isBooked))) add('turn_down', offers);
			else if (offers.length === 1) add(stepOf(offers[0]), offers);
			else if (offers.length > 1) {
				const quoted = offers.filter((c) => c.state === 'quoted');
				const open = offers.length - quoted.length;
				if (quoted.length > 1) add('compare', offers, open);
				else if (quoted.length === 1)
					add('decide', [...quoted, ...offers.filter((c) => c !== quoted[0])], open);
				else add(offers.some((c) => stepOf(c) === 'chase') ? 'chase' : 'wait_quote', offers);
			}
			for (const c of lot) {
				if (isOffer(c)) continue;
				const unneeded = finished && c.state === 'planned';
				add(unneeded ? 'drop' : stepOf(c, actions.get(c.id)?.action), [c]);
			}
		}
	}
	return {
		yours: steps.filter((s) => !WAITING.includes(s.kind)),
		waiting: steps.filter((s) => WAITING.includes(s.kind))
	};
}

/* ── the booking and its task ──────────────────────────────────────────────────────────── */

/** The days of an appointment as those of a task. */
export function taskDates(
	c: Pick<Commission, 'appointment_start' | 'appointment_end'>
): Pick<TaskSummary, 'planned_start_date' | 'due_date'> | null {
	const { appointment_start: start, appointment_end: end } = c;
	return start ? { planned_start_date: start, due_date: end ?? start } : null;
}

/**
 * The subtask for a job that gets one of its own. Booked work is under way, or ready while its
 * day is ahead, and is planned for that day. Without anybody booked it starts where any new subtask does.
 */
export function subtaskFor(
	title: string,
	job: readonly Pick<Commission, 'state' | 'appointment_start' | 'appointment_end'>[],
	parent: TaskSummary,
	statuses: readonly Status[]
): TaskCreate {
	const booked = job.find((c) => c.state === 'commissioned') ?? job.find((c) => c.state === 'done');
	let category: StatusCategory | undefined;
	if (booked?.state === 'done') category = 'done';
	else if (booked) {
		const start = booked.appointment_start;
		category = start && daysFromToday(start) > 0 ? 'ready' : 'active';
	}
	const status = category && statuses.find((s) => s.category === category);
	return {
		title,
		parent_id: parent.id,
		...(status ? { status_id: status.id } : {}),
		...(booked ? taskDates(booked) : {})
	};
}

export type Suggestion =
	/** The last work is done: is the task? */
	| { kind: 'finish' }
	/** The appointment as the task's planned start and due date. */
	| { kind: 'dates'; start: string; end: string | null };

function datesDiffer(c: Commission, task: TaskSummary): boolean {
	const d = taskDates(c);
	return (
		d !== null && (d.planned_start_date !== task.planned_start_date || d.due_date !== task.due_date)
	);
}

/** What suggests itself for the task after this change of one of its bookings. */
export function suggestionFor(
	before: Commission | null,
	after: Commission,
	siblings: readonly Commission[],
	task: TaskSummary
): Suggestion | null {
	if (task.status_category === 'done') return null;
	const others = siblings.filter((c) => c.id !== after.id);
	if (after.state === 'done') {
		const last = others.every((c) => c.state === 'done' || c.state === 'rejected');
		// With subtasks the task is done when they are.
		return before?.state !== 'done' && last && task.subtask_count === 0 ? { kind: 'finish' } : null;
	}
	if (after.state === 'commissioned' && after.appointment_start) {
		const news =
			before?.state !== 'commissioned' ||
			before.appointment_start !== after.appointment_start ||
			before.appointment_end !== after.appointment_end;
		// With subtasks or a second appointment it is only a part of the task's time.
		const whole =
			task.subtask_count === 0 && !others.some((c) => isBooked(c) && c.appointment_start);
		if (news && whole && datesDiffer(after, task))
			return { kind: 'dates', start: after.appointment_start, end: after.appointment_end };
	}
	return null;
}

/** Whether the question still makes sense: somebody may have changed something meanwhile. */
export function fitsStill(s: Suggestion, c: Commission, task: TaskSummary): boolean {
	if (task.status_category === 'done') return false;
	if (s.kind === 'finish') return c.state === 'done' && task.subtask_count === 0;
	return (
		c.state === 'commissioned' &&
		c.appointment_start === s.start &&
		c.appointment_end === s.end &&
		datesDiffer(c, task)
	);
}

/** The same key is the same question. A new appointment is a new one. */
export function suggestionKey(s: Suggestion, c: Commission): string {
	return s.kind === 'finish' ? `finish:${c.id}` : `dates:${c.id}:${s.start}:${s.end ?? ''}`;
}

/* ── filters ───────────────────────────────────────────────────────────────────────────── */

export type StageFilter = 'all' | 'open' | 'booked' | 'done' | 'rejected';
export const STAGE_FILTERS: readonly StageFilter[] = ['all', 'open', 'booked', 'done', 'rejected'];

const STAGE: Record<CommissionState, StageFilter> = {
	planned: 'open',
	requested: 'open',
	quoted: 'open',
	commissioned: 'booked',
	done: 'done',
	rejected: 'rejected'
};

export type Group = CommissionOverview['groups'][number];

export function filterGroups(
	groups: readonly Group[],
	stage: StageFilter,
	who: Id | null
): Group[] {
	return groups
		.map((g) => ({
			...g,
			commissions: g.commissions.filter(
				(c) =>
					(stage === 'all' || STAGE[c.state] === stage) &&
					(who === null || c.contractor?.id === who)
			)
		}))
		.filter((g) => g.commissions.length > 0);
}

/** Everybody with a booking in the project, by name. */
export function providersIn(groups: readonly Group[]): Contractor[] {
	const all = new Map<Id, Contractor>();
	for (const c of groups.flatMap((g) => g.commissions))
		if (c.contractor) all.set(c.contractor.id, c.contractor);
	return [...all.values()].sort((a, b) => a.name.localeCompare(b.name));
}

/* ── the booking form ──────────────────────────────────────────────────────────────────── */

export interface Draft {
	title: string;
	contractor_id: Id | null;
	state: CommissionState;
	quote_cents: number | null;
	final_cents: number | null;
	/** Asked for only while there is no payment; the booking's card has the payments. */
	paid: boolean;
	appointment_start: string;
	appointment_end: string;
	appointment_start_time: string;
	appointment_end_time: string;
	note: string;
}

export function emptyDraft(): Draft {
	return {
		title: '',
		contractor_id: null,
		state: 'planned',
		quote_cents: null,
		final_cents: null,
		paid: false,
		appointment_start: '',
		appointment_end: '',
		appointment_start_time: '',
		appointment_end_time: '',
		note: ''
	};
}

export function draftOf(c: Commission): Draft {
	return {
		title: c.title,
		contractor_id: c.contractor?.id ?? null,
		state: c.state,
		quote_cents: c.quote_cents,
		final_cents: c.final_cents,
		paid: c.paid,
		appointment_start: c.appointment_start ?? '',
		appointment_end: c.appointment_end ?? '',
		appointment_start_time: c.appointment_start_time ?? '',
		appointment_end_time: c.appointment_end_time ?? '',
		note: c.note ?? ''
	};
}

/** Another offer for the same job starts with what is already known about it. */
export function draftForAnother(c: Commission): Draft {
	return { ...emptyDraft(), title: c.title, state: 'requested' };
}

/** Payment only exists from the booking on (the API's rule). */
export function canBePaid(state: CommissionState): boolean {
	return state === 'commissioned' || state === 'done';
}

export type DraftAppointment = Pick<
	Draft,
	'appointment_start' | 'appointment_end' | 'appointment_start_time' | 'appointment_end_time'
>;

/** What goes to the API: no end without a start, no time without a day. */
export function appointmentData(d: DraftAppointment) {
	const start = d.appointment_start || null;
	const time = (start && d.appointment_start_time) || null;
	return {
		appointment_start: start,
		appointment_end: (start && d.appointment_end) || null,
		appointment_start_time: time,
		appointment_end_time: (time && d.appointment_end_time) || null
	};
}

export function createData(d: Draft): CommissionCreate & CommissionUpdate & { title: string } {
	return {
		title: d.title.trim(),
		contractor_id: d.contractor_id,
		state: d.state,
		quote_cents: d.quote_cents,
		final_cents: canBePaid(d.state) ? d.final_cents : null,
		paid: canBePaid(d.state) && d.paid,
		...appointmentData(d),
		note: d.note.trim() || null
	};
}

/** Only what differs from the saved booking, so two people can change different things. */
export function changes(c: Commission, d: Draft): CommissionUpdate {
	const next = createData(d);
	// An invoice amount entered before stays when the state goes back.
	if (!canBePaid(d.state)) next.final_cents = d.final_cents;
	// Going back in the states is no reason to take a payment back.
	if (!canBePaid(d.state)) delete next.paid;
	const old = createData(draftOf(c));
	if (!canBePaid(c.state)) old.final_cents = c.final_cents;
	return Object.fromEntries(
		Object.entries(next).filter(([k, v]) => v !== old[k as keyof typeof old])
	) as CommissionUpdate;
}

export type DraftError = keyof DraftAppointment;
export function checkDraft(d: DraftAppointment): DraftError[] {
	const out: DraftError[] = [];
	const { appointment_start: start, appointment_end: end } = d;
	const { appointment_start_time: from, appointment_end_time: to } = d;
	if (!start && (end || from || to)) out.push('appointment_start');
	if (start && end && end < start) out.push('appointment_end');
	if (to && !from) out.push('appointment_start_time');
	if (from && to && to <= from && (!end || end === start)) out.push('appointment_end_time');
	return out;
}

/* ── the address book ──────────────────────────────────────────────────────────────────── */

export const CONTRACTOR_FIELDS = [
	'name',
	'trade',
	'contact_person',
	'phone',
	'email',
	'website',
	'address',
	'note'
] as const;
export type ContractorDraft = Record<(typeof CONTRACTOR_FIELDS)[number], string>;

export function contractorDraft(c?: Partial<Contractor> | null): ContractorDraft {
	return Object.fromEntries(
		CONTRACTOR_FIELDS.map((f) => [f, c?.[f] ?? ''])
	) as unknown as ContractorDraft;
}

/** What to send: trimmed, empty as `null`, the website with its scheme. */
export function contractorData(d: ContractorDraft): ContractorCreate {
	const text = (s: string) => s.trim() || null;
	return {
		name: d.name.trim(),
		trade: text(d.trade),
		contact_person: text(d.contact_person),
		phone: text(d.phone),
		email: text(d.email),
		website: completeUrl(d.website) || null,
		address: text(d.address),
		note: text(d.note)
	};
}

export function checkContractor(d: ContractorDraft): ('name' | 'website')[] {
	const out: ('name' | 'website')[] = [];
	if (!d.name.trim()) out.push('name');
	const site = completeUrl(d.website);
	if (site && !webUrl(site)) out.push('website');
	return out;
}

/** `tel:` for a number as people write it: "+49 (0)711 / 55 50-123". */
export function telHref(phone: string): string | null {
	const s = phone.replace(/\(0\)/g, '').trim();
	const digits = s.replace(/[^\d*#]/g, '');
	return digits.length >= 3 ? `tel:${s.startsWith('+') ? '+' : ''}${digits}` : null;
}

/** An address to write to, or `null` when the field holds something else. */
export function mailHref(email: string): string | null {
	const s = email.trim();
	return /^[^\s@?&]+@[^\s@?&]+$/.test(s) ? `mailto:${s}` : null;
}

/** The website as one says it: without scheme, `www.` and trailing slash. */
export function siteName(url: string): string {
	return url
		.replace(/^https?:\/\//i, '')
		.replace(/^www\./i, '')
		.replace(/\/$/, '');
}

/** Every word somewhere in the entry, in any case (like `GET /contractors?q=`). */
export function matches(c: Contractor, q: string): boolean {
	const text = CONTRACTOR_FIELDS.map((f) => c[f] ?? '')
		.join(' ')
		.toLocaleLowerCase();
	return q
		.toLocaleLowerCase()
		.split(/\s+/)
		.every((w) => text.includes(w));
}

/** Kinds of service to suggest: those in use first, then the common ones. */
export function tradeSuggestions(book: readonly Contractor[], common: readonly string[]): string[] {
	const out = new Map<string, string>();
	const used = book.map((c) => c.trade?.trim() ?? '').sort((a, b) => a.localeCompare(b));
	for (const s of [...used, ...common]) {
		const key = s.toLocaleLowerCase();
		if (s && !out.has(key)) out.set(key, s);
	}
	return [...out.values()];
}
